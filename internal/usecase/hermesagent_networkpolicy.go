package usecase

import (
	"context"
	"time"

	agentsv1alpha1 "hermeum/hermes-agent-operator/api/v1alpha1"

	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	"k8s.io/apimachinery/pkg/api/equality"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/intstr"
	ctrl "sigs.k8s.io/controller-runtime"
)

const namespaceNameLabel = "kubernetes.io/metadata.name"

func (u *HermesAgentUseCase) reconcileNetworkPolicy(ctx context.Context, ha *agentsv1alpha1.HermesAgent) (result ctrl.Result, err error) {
	defer func() {
		if err != nil {
			err = u.markReconcileFailed(ctx, ha, condReasonNetworkPolicyFailed, err)
		}
	}()

	nsName := types.NamespacedName{Namespace: ha.Namespace, Name: ha.Name}

	existing, err := u.kube.GetNetworkPolicy(ctx, GetNetworkPolicyParam{NamespacedName: nsName})
	if err != nil {
		return ctrl.Result{RequeueAfter: 30 * time.Second}, err
	}

	np := ha.GetSecurity().GetNetworkPolicy()
	if !np.IsEnabled() {
		if existing != nil {
			err := u.kube.DeleteNetworkPolicy(ctx, DeleteNetworkPolicyParam{NamespacedName: nsName})
			if err != nil {
				return ctrl.Result{RequeueAfter: 30 * time.Second}, err
			}
			u.tel.Debug(ctx, "NetworkPolicy deleted")
		}
		ha.Status.ManagedResources.NetworkPolicy = ""
		if err := u.kube.UpdateHermesAgentStatus(ctx, UpdateHermesAgentStatusParam{HermesAgent: ha}); err != nil {
			return ctrl.Result{RequeueAfter: 30 * time.Second}, err
		}
		return ctrl.Result{}, nil
	}

	desired := buildNetworkPolicy(ha, np)
	if existing != nil {
		if networkPolicyEqual(desired, existing) {
			return ctrl.Result{}, nil
		}
		desired.ResourceVersion = existing.ResourceVersion
		err := u.kube.UpdateNetworkPolicyOwnedByHermesAgent(ctx, UpdateNetworkPolicyParam{HermesAgent: ha, NetworkPolicy: desired})
		if err != nil {
			return ctrl.Result{RequeueAfter: 30 * time.Second}, err
		}
		u.tel.Debug(ctx, "NetworkPolicy updated")
		return ctrl.Result{}, nil
	}

	err = u.kube.CreateNetworkPolicyOwnedByHermesAgent(ctx, CreateNetworkPolicyOfHermesAgentParam{HermesAgent: ha, NetworkPolicy: desired})
	if err != nil {
		return ctrl.Result{RequeueAfter: 30 * time.Second}, err
	}
	u.tel.Debug(ctx, "NetworkPolicy created")
	ha.Status.ManagedResources.NetworkPolicy = ha.Name
	if err := u.kube.UpdateHermesAgentStatus(ctx, UpdateHermesAgentStatusParam{HermesAgent: ha}); err != nil {
		return ctrl.Result{RequeueAfter: 30 * time.Second}, err
	}
	return ctrl.Result{}, nil
}

func networkPolicyEqual(a, b *networkingv1.NetworkPolicy) bool {
	return equality.Semantic.DeepEqual(a.Spec, b.Spec)
}

func buildNetworkPolicy(ha *agentsv1alpha1.HermesAgent, np *agentsv1alpha1.NetworkPolicy) *networkingv1.NetworkPolicy {
	return &networkingv1.NetworkPolicy{
		ObjectMeta: metav1.ObjectMeta{
			Name:      ha.Name,
			Namespace: ha.Namespace,
			Labels:    ha.ResourceLabels(),
		},
		Spec: networkingv1.NetworkPolicySpec{
			PodSelector: metav1.LabelSelector{
				MatchLabels: ha.SelectorLabels(),
			},
			PolicyTypes: []networkingv1.PolicyType{
				networkingv1.PolicyTypeIngress,
				networkingv1.PolicyTypeEgress,
			},
			Ingress: buildNetworkPolicyIngress(ha, np),
			Egress:  buildNetworkPolicyEgress(np),
		},
	}
}

func buildNetworkPolicyIngress(ha *agentsv1alpha1.HermesAgent, np *agentsv1alpha1.NetworkPolicy) []networkingv1.NetworkPolicyIngressRule {
	tcp := corev1.ProtocolTCP
	var ports []networkingv1.NetworkPolicyPort
	if ha.GetHermes().GetAPIServer().IsEnabled() {
		p := intstr.FromInt32(ha.GetHermes().GetAPIServer().GetPort())
		ports = append(ports, networkingv1.NetworkPolicyPort{Protocol: &tcp, Port: &p})
	}
	if ha.GetHermes().GetWebhook().IsEnabled() {
		p := intstr.FromInt32(ha.GetHermes().GetWebhook().GetPort())
		ports = append(ports, networkingv1.NetworkPolicyPort{Protocol: &tcp, Port: &p})
	}
	// Additional container ports declared in hermes.ports are exposed by the
	// StatefulSet and must also be allowed through the NetworkPolicy ingress,
	// otherwise the default-deny policy blocks traffic the user intended to
	// expose. The API server port (and the webhook port, per the documented
	// contract) should not be repeated in hermes.ports.
	for _, cp := range ha.GetHermes().GetPorts() {
		proto := cp.Protocol
		if proto == "" {
			proto = corev1.ProtocolTCP
		}
		p := intstr.FromInt32(cp.ContainerPort)
		ports = append(ports, networkingv1.NetworkPolicyPort{Protocol: &proto, Port: &p})
	}
	if len(ports) == 0 {
		return nil
	}

	peers := make([]networkingv1.NetworkPolicyPeer, 0, len(np.AllowedIngressCIDRs)+len(np.AllowedIngressNamespaces))
	for _, cidr := range np.AllowedIngressCIDRs {
		peers = append(peers, networkingv1.NetworkPolicyPeer{
			IPBlock: &networkingv1.IPBlock{CIDR: cidr},
		})
	}
	for _, ns := range np.AllowedIngressNamespaces {
		peers = append(peers, networkingv1.NetworkPolicyPeer{
			NamespaceSelector: &metav1.LabelSelector{
				MatchLabels: map[string]string{namespaceNameLabel: ns},
			},
		})
	}

	return []networkingv1.NetworkPolicyIngressRule{{From: peers, Ports: ports}}
}

func buildNetworkPolicyEgress(np *agentsv1alpha1.NetworkPolicy) []networkingv1.NetworkPolicyEgressRule {
	udp := corev1.ProtocolUDP
	tcp := corev1.ProtocolTCP

	rules := make([]networkingv1.NetworkPolicyEgressRule, 0, len(np.AdditionalEgress)+2)

	if np.ShouldAllowDNS() {
		dnsPort := intstr.FromInt32(53)
		rules = append(rules, networkingv1.NetworkPolicyEgressRule{
			Ports: []networkingv1.NetworkPolicyPort{
				{Protocol: &udp, Port: &dnsPort},
				{Protocol: &tcp, Port: &dnsPort},
			},
		})
	}

	if np.ShouldAllowHTTPS() {
		httpsPort := intstr.FromInt32(443)
		httpsPeers := make([]networkingv1.NetworkPolicyPeer, 0, len(np.AllowedEgressCIDRs))
		for _, cidr := range np.AllowedEgressCIDRs {
			httpsPeers = append(httpsPeers, networkingv1.NetworkPolicyPeer{
				IPBlock: &networkingv1.IPBlock{CIDR: cidr},
			})
		}
		rules = append(rules, networkingv1.NetworkPolicyEgressRule{
			To:    httpsPeers,
			Ports: []networkingv1.NetworkPolicyPort{{Protocol: &tcp, Port: &httpsPort}},
		})
	}

	rules = append(rules, np.AdditionalEgress...)
	return rules
}
