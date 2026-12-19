package usecase

import (
	"reflect"
	"testing"

	agentsv1alpha1 "hermeum/hermes-agent-operator/api/v1alpha1"

	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	"k8s.io/apimachinery/pkg/util/intstr"
)

func networkPolicyIngressPorts(t *testing.T, ha *agentsv1alpha1.HermesAgent) []networkingv1.NetworkPolicyPort {
	t.Helper()
	rules := buildNetworkPolicyIngress(ha, &agentsv1alpha1.NetworkPolicy{Enabled: ptrBool(true)})
	if len(rules) == 0 {
		return nil
	}
	return rules[0].Ports
}

func assertIngressPort(t *testing.T, ports []networkingv1.NetworkPolicyPort, want corev1.Protocol, port int32) {
	t.Helper()
	for _, p := range ports {
		if p.Port == nil || p.Port.Type != intstr.Int || p.Port.IntVal != port {
			continue
		}
		proto := corev1.ProtocolTCP
		if p.Protocol != nil {
			proto = *p.Protocol
		}
		if proto != want {
			t.Errorf("port %d has protocol %s, want %s", port, proto, want)
			return
		}
		return
	}
	t.Errorf("port %d not found in ingress ports %v", port, ports)
}

func TestBuildNetworkPolicyIngress_Ports(t *testing.T) {
	t.Run("nil when nothing enabled", func(t *testing.T) {
		ha := minimalHA()
		if got := networkPolicyIngressPorts(t, ha); got != nil {
			t.Errorf("expected nil ingress, got %v", got)
		}
	})

	t.Run("only api server when only api server enabled", func(t *testing.T) {
		ha := minimalHA()
		ha.Spec.Hermes = &agentsv1alpha1.Hermes{
			Config: &agentsv1alpha1.HermesConfig{
				APIServer: &agentsv1alpha1.HermesAPIServer{Enabled: true},
			},
		}
		ports := networkPolicyIngressPorts(t, ha)
		if len(ports) != 1 {
			t.Fatalf("expected 1 port, got %d", len(ports))
		}
		assertIngressPort(t, ports, corev1.ProtocolTCP, agentsv1alpha1.DefaultAPIServerPort)
	})

	t.Run("api server and webhook when both enabled", func(t *testing.T) {
		ha := minimalHA()
		ha.Spec.Hermes = &agentsv1alpha1.Hermes{
			Config: &agentsv1alpha1.HermesConfig{
				APIServer: &agentsv1alpha1.HermesAPIServer{Enabled: true},
				Webhook:   &agentsv1alpha1.HermesWebhook{Enabled: true},
			},
		}
		ports := networkPolicyIngressPorts(t, ha)
		if len(ports) != 2 {
			t.Fatalf("expected 2 ports, got %d", len(ports))
		}
		assertIngressPort(t, ports, corev1.ProtocolTCP, agentsv1alpha1.DefaultAPIServerPort)
		assertIngressPort(t, ports, corev1.ProtocolTCP, agentsv1alpha1.DefaultWebhookPort)
	})

	t.Run("includes additional hermes.ports with default TCP", func(t *testing.T) {
		ha := minimalHA()
		ha.Spec.Hermes = &agentsv1alpha1.Hermes{
			Config: &agentsv1alpha1.HermesConfig{
				APIServer: &agentsv1alpha1.HermesAPIServer{Enabled: true},
			},
			Ports: []corev1.ContainerPort{
				{Name: "metrics", ContainerPort: 9090},
			},
		}
		ports := networkPolicyIngressPorts(t, ha)
		if len(ports) != 2 {
			t.Fatalf("expected 2 ports, got %d (%v)", len(ports), ports)
		}
		assertIngressPort(t, ports, corev1.ProtocolTCP, agentsv1alpha1.DefaultAPIServerPort)
		assertIngressPort(t, ports, corev1.ProtocolTCP, 9090)
	})

	t.Run("respects explicit protocol on additional ports", func(t *testing.T) {
		ha := minimalHA()
		ha.Spec.Hermes = &agentsv1alpha1.Hermes{
			Config: &agentsv1alpha1.HermesConfig{
				APIServer: &agentsv1alpha1.HermesAPIServer{Enabled: true},
			},
			Ports: []corev1.ContainerPort{
				{Name: "syslog", ContainerPort: 5140, Protocol: corev1.ProtocolUDP},
			},
		}
		ports := networkPolicyIngressPorts(t, ha)
		if len(ports) != 2 {
			t.Fatalf("expected 2 ports, got %d (%v)", len(ports), ports)
		}
		assertIngressPort(t, ports, corev1.ProtocolTCP, agentsv1alpha1.DefaultAPIServerPort)
		assertIngressPort(t, ports, corev1.ProtocolUDP, 5140)
	})

	t.Run("additional ports alone are allowed", func(t *testing.T) {
		ha := minimalHA()
		ha.Spec.Hermes = &agentsv1alpha1.Hermes{
			Ports: []corev1.ContainerPort{
				{Name: "metrics", ContainerPort: 9090},
			},
		}
		ports := networkPolicyIngressPorts(t, ha)
		if len(ports) != 1 {
			t.Fatalf("expected 1 port, got %d (%v)", len(ports), ports)
		}
		assertIngressPort(t, ports, corev1.ProtocolTCP, 9090)
	})
}

func egressHasPort(rules []networkingv1.NetworkPolicyEgressRule, proto corev1.Protocol, port int32) bool {
	for _, r := range rules {
		for _, p := range r.Ports {
			if p.Port != nil && p.Port.IntVal == port && p.Protocol != nil && *p.Protocol == proto {
				return true
			}
		}
	}
	return false
}

func egressPeersForPort(rules []networkingv1.NetworkPolicyEgressRule, port int32) []networkingv1.NetworkPolicyPeer {
	for _, r := range rules {
		for _, p := range r.Ports {
			if p.Port != nil && p.Port.IntVal == port {
				return r.To
			}
		}
	}
	return nil
}

func TestBuildNetworkPolicyEgress_HTTPS(t *testing.T) {
	t.Run("allows 443 by default", func(t *testing.T) {
		rules := buildNetworkPolicyEgress(&agentsv1alpha1.NetworkPolicy{})
		if !egressHasPort(rules, corev1.ProtocolTCP, 443) {
			t.Errorf("expected TCP 443 egress, got %v", rules)
		}
		if peers := egressPeersForPort(rules, 443); len(peers) != 0 {
			t.Errorf("expected 443 open to any destination, got peers %v", peers)
		}
	})

	t.Run("limits 443 to allowedEgressCIDRs", func(t *testing.T) {
		rules := buildNetworkPolicyEgress(&agentsv1alpha1.NetworkPolicy{AllowedEgressCIDRs: []string{"10.0.0.0/8", "192.0.2.0/24"}})
		want := []networkingv1.NetworkPolicyPeer{
			{IPBlock: &networkingv1.IPBlock{CIDR: "10.0.0.0/8"}},
			{IPBlock: &networkingv1.IPBlock{CIDR: "192.0.2.0/24"}},
		}
		if got := egressPeersForPort(rules, 443); !reflect.DeepEqual(got, want) {
			t.Errorf("443 peers = %v, want %v", got, want)
		}
	})

	t.Run("allows 443 when explicitly true", func(t *testing.T) {
		rules := buildNetworkPolicyEgress(&agentsv1alpha1.NetworkPolicy{AllowHTTPS: ptrBool(true)})
		if !egressHasPort(rules, corev1.ProtocolTCP, 443) {
			t.Errorf("expected TCP 443 egress, got %v", rules)
		}
	})

	t.Run("omits 443 when disabled but keeps DNS and additional egress", func(t *testing.T) {
		pg := intstr.FromInt32(5432)
		tcp := corev1.ProtocolTCP
		rules := buildNetworkPolicyEgress(&agentsv1alpha1.NetworkPolicy{
			AllowHTTPS: ptrBool(false),
			AdditionalEgress: []networkingv1.NetworkPolicyEgressRule{
				{Ports: []networkingv1.NetworkPolicyPort{{Protocol: &tcp, Port: &pg}}},
			},
		})
		if egressHasPort(rules, corev1.ProtocolTCP, 443) {
			t.Errorf("unexpected TCP 443 egress: %v", rules)
		}
		if !egressHasPort(rules, corev1.ProtocolUDP, 53) || !egressHasPort(rules, corev1.ProtocolTCP, 5432) {
			t.Errorf("expected DNS and additional egress, got %v", rules)
		}
		if len(rules) != 2 {
			t.Errorf("expected 2 rules, got %d", len(rules))
		}
	})

	t.Run("disabled HTTPS and DNS yields no egress rules", func(t *testing.T) {
		rules := buildNetworkPolicyEgress(&agentsv1alpha1.NetworkPolicy{AllowHTTPS: ptrBool(false), AllowDNS: ptrBool(false)})
		if len(rules) != 0 {
			t.Errorf("expected no rules, got %v", rules)
		}
	})
}
