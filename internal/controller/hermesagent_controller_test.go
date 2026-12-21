/*
Copyright 2026.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package controller

import (
	"context"
	"fmt"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	agentsv1alpha1 "hermeum/hermes-agent-operator/api/v1alpha1"
	"hermeum/hermes-agent-operator/internal/infras"
)

var _ = Describe("HermesAgent Controller", func() {
	Context("When reconciling a resource", func() {
		const resourceName = "test-resource"

		ctx := context.Background()

		typeNamespacedName := types.NamespacedName{
			Name:      resourceName,
			Namespace: "default", // TODO(user):Modify as needed
		}
		hermesagent := &agentsv1alpha1.HermesAgent{}

		BeforeEach(func() {
			By("creating the custom resource for the Kind HermesAgent")
			err := k8sClient.Get(ctx, typeNamespacedName, hermesagent)
			if err != nil && errors.IsNotFound(err) {
				resource := &agentsv1alpha1.HermesAgent{
					ObjectMeta: metav1.ObjectMeta{
						Name:      resourceName,
						Namespace: "default",
					},
					// TODO(user): Specify other spec details if needed.
				}
				Expect(k8sClient.Create(ctx, resource)).To(Succeed())
			}
		})

		AfterEach(func() {
			// TODO(user): Cleanup logic after each test, like removing the resource instance.
			resource := &agentsv1alpha1.HermesAgent{}
			err := k8sClient.Get(ctx, typeNamespacedName, resource)
			Expect(err).NotTo(HaveOccurred())

			By("Cleanup the specific resource instance HermesAgent")
			Expect(k8sClient.Delete(ctx, resource)).To(Succeed())
		})
		It("should successfully reconcile the resource", func() {
			By("Reconciling the created resource")
			controllerReconciler := &HermesAgentReconciler{
				Client:    k8sClient,
				Scheme:    k8sClient.Scheme(),
				Telemetry: infras.NewPrometheusTelemetry(),
			}

			_, err := controllerReconciler.Reconcile(ctx, reconcile.Request{
				NamespacedName: typeNamespacedName,
			})
			Expect(err).NotTo(HaveOccurred())
			// TODO(user): Add more specific assertions depending on your controller's reconciliation logic.
			// Example: If you expect a certain status condition after reconciliation, verify it here.
		})
	})
})

var _ = Describe("Validating a profile distribution", func() {
	ctx := context.Background()

	// create applies an agent with one `distribution` profile and returns the
	// API server's verdict.
	create := func(name string, profile agentsv1alpha1.HermesProfile) error {
		resource := &agentsv1alpha1.HermesAgent{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default"},
			Spec: agentsv1alpha1.HermesAgentSpec{Hermes: &agentsv1alpha1.Hermes{
				Profiles: map[string]agentsv1alpha1.HermesProfile{"researcher": profile},
			}},
		}
		err := k8sClient.Create(ctx, resource)
		if err == nil {
			DeferCleanup(func() {
				Expect(k8sClient.Delete(ctx, resource)).To(Succeed())
			})
		}
		return err
	}

	It("accepts a pinned git source", func() {
		Expect(create("dist-pinned", agentsv1alpha1.HermesProfile{
			Distribution: &agentsv1alpha1.HermesProfileDistribution{
				Source: "github.com/you/research-bot", Ref: "v1.2.0",
			},
		})).To(Succeed())
	})

	It("rejects clone combined with a distribution", func() {
		err := create("dist-clone", agentsv1alpha1.HermesProfile{
			Clone: true,
			Distribution: &agentsv1alpha1.HermesProfileDistribution{
				Source: "github.com/you/research-bot",
			},
		})
		Expect(err).To(MatchError(ContainSubstring("clone cannot be combined with distribution")))
	})

	It("rejects a ref on a local path source", func() {
		err := create("dist-path-ref", agentsv1alpha1.HermesProfile{
			Distribution: &agentsv1alpha1.HermesProfileDistribution{
				Source: "/srv/profiles/research-bot", Ref: "v1.2.0",
			},
		})
		Expect(err).To(MatchError(ContainSubstring("ref is only supported for a git URL source")))
	})

	It("accepts a pinned scp-style git source", func() {
		Expect(create("dist-pinned-scp", agentsv1alpha1.HermesProfile{
			Distribution: &agentsv1alpha1.HermesProfileDistribution{
				Source: "git@github.com:you/research-bot.git", Ref: "v1.2.0",
			},
		})).To(Succeed())
	})

	It("rejects a ref on a bare owner/repo source", func() {
		// The Hermes CLI reads "owner/repo" as a local path, and so would git.
		err := create("dist-bare-ref", agentsv1alpha1.HermesProfile{
			Distribution: &agentsv1alpha1.HermesProfileDistribution{
				Source: "you/research-bot", Ref: "v1.2.0",
			},
		})
		Expect(err).To(MatchError(ContainSubstring("ref is only supported for a git URL source")))
	})

	It("rejects a source that could break out of the init script's quoting", func() {
		err := create("dist-injection", agentsv1alpha1.HermesProfile{
			Distribution: &agentsv1alpha1.HermesProfileDistribution{
				Source: `github.com/you/bot";rm -rf /opt/data;"`,
			},
		})
		Expect(err).To(MatchError(ContainSubstring("should match")))
	})

	It("rejects a ref that could break out of the init script's quoting", func() {
		err := create("dist-ref-injection", agentsv1alpha1.HermesProfile{
			Distribution: &agentsv1alpha1.HermesProfileDistribution{
				Source: "github.com/you/research-bot", Ref: `v1.0.0";id;"`,
			},
		})
		Expect(err).To(MatchError(ContainSubstring("should match")))
	})

	It("rejects a source git would read as an option", func() {
		err := create("dist-dash-source", agentsv1alpha1.HermesProfile{
			Distribution: &agentsv1alpha1.HermesProfileDistribution{Source: "--upload-pack"},
		})
		Expect(err).To(MatchError(ContainSubstring("should match")))
	})

	It("rejects a ref git would read as an option", func() {
		err := create("dist-dash-ref", agentsv1alpha1.HermesProfile{
			Distribution: &agentsv1alpha1.HermesProfileDistribution{
				Source: "https://github.com/you/research-bot", Ref: "-x",
			},
		})
		Expect(err).To(MatchError(ContainSubstring("should match")))
	})

	It("rejects git credentials with no Secret name", func() {
		err := create("dist-empty-secret", agentsv1alpha1.HermesProfile{
			Distribution: &agentsv1alpha1.HermesProfileDistribution{
				Source:         "https://git.example.com/team/bot.git",
				GitCredentials: &agentsv1alpha1.HermesGitCredentials{},
			},
		})
		Expect(err).To(MatchError(ContainSubstring("secretRef.name is required")))
	})

	It("requires a source", func() {
		err := create("dist-no-source", agentsv1alpha1.HermesProfile{
			Distribution: &agentsv1alpha1.HermesProfileDistribution{},
		})
		Expect(err).To(HaveOccurred())
	})
})

var _ = Describe("Mapping a ConfigMap to the agents that read a config from it", func() {
	const namespace = "default"

	ctx := context.Background()
	reconciler := &HermesAgentReconciler{}

	// agent creates a HermesAgent whose default profile and named profile read
	// their config from defaultRef and profileRef, either of which may be "".
	agent := func(name, defaultRef, profileRef string) {
		hermes := &agentsv1alpha1.Hermes{}
		if defaultRef != "" {
			hermes.Config = &agentsv1alpha1.HermesConfig{
				ConfigMapRef: &agentsv1alpha1.HermesConfigMapKeyRef{Name: defaultRef},
			}
		}
		if profileRef != "" {
			hermes.Profiles = map[string]agentsv1alpha1.HermesProfile{
				"coder": {Config: &agentsv1alpha1.HermesProfileConfig{
					ConfigMapRef: &agentsv1alpha1.HermesConfigMapKeyRef{Name: profileRef},
				}},
			}
		}
		resource := &agentsv1alpha1.HermesAgent{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: namespace},
			Spec:       agentsv1alpha1.HermesAgentSpec{Hermes: hermes},
		}
		Expect(k8sClient.Create(ctx, resource)).To(Succeed())
		DeferCleanup(func() {
			Expect(k8sClient.Delete(ctx, resource)).To(Succeed())
		})
	}

	configMap := func(name, ns string) *corev1.ConfigMap {
		return &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: ns}}
	}

	names := func(requests []reconcile.Request) []string {
		out := make([]string, 0, len(requests))
		for _, r := range requests {
			out = append(out, r.Name)
		}
		return out
	}

	BeforeEach(func() {
		reconciler.Client = k8sClient
		reconciler.Scheme = k8sClient.Scheme()
	})

	It("enqueues every agent that references it, from the default or a named profile", func() {
		agent("maps-default", "shared-config", "")
		agent("maps-profile", "", "shared-config")
		agent("maps-neither", "other-config", "other-config")

		Expect(names(reconciler.agentsReferencingConfigMap(ctx, configMap("shared-config", namespace)))).
			To(ConsistOf("maps-default", "maps-profile"))
	})

	It("enqueues nothing for a ConfigMap no agent references", func() {
		agent("maps-unrelated", "some-config", "")

		Expect(reconciler.agentsReferencingConfigMap(ctx, configMap("nobody-reads-this", namespace))).To(BeEmpty())
	})

	It("enqueues nothing for a ConfigMap in another namespace", func() {
		agent("maps-elsewhere", "shared-config", "")

		Expect(reconciler.agentsReferencingConfigMap(ctx, configMap("shared-config", "kube-system"))).To(BeEmpty())
	})
})

var _ = Describe("Validating a networkPolicy", func() {
	ctx := context.Background()

	create := func(name string, np *agentsv1alpha1.NetworkPolicy) error {
		resource := &agentsv1alpha1.HermesAgent{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default"},
			Spec:       agentsv1alpha1.HermesAgentSpec{Security: &agentsv1alpha1.HermesSecurity{NetworkPolicy: np}},
		}
		err := k8sClient.Create(ctx, resource)
		if err == nil {
			DeferCleanup(func() {
				Expect(k8sClient.Delete(ctx, resource)).To(Succeed())
			})
		}
		return err
	}

	allow := false

	It("rejects allowedEgressCIDRs when allowHTTPS is false", func() {
		err := create("np-cidrs-no-https", &agentsv1alpha1.NetworkPolicy{
			AllowHTTPS:         &allow,
			AllowedEgressCIDRs: []string{"10.0.0.0/8"},
		})
		Expect(err).To(MatchError(ContainSubstring("allowedEgressCIDRs requires allowHTTPS to be true")))
	})

	It("accepts allowHTTPS false without allowedEgressCIDRs", func() {
		Expect(create("np-no-https", &agentsv1alpha1.NetworkPolicy{AllowHTTPS: &allow})).To(Succeed())
	})

	It("accepts allowedEgressCIDRs with the default allowHTTPS", func() {
		Expect(create("np-cidrs", &agentsv1alpha1.NetworkPolicy{AllowedEgressCIDRs: []string{"10.0.0.0/8"}})).To(Succeed())
	})
})

var _ = Describe("Validating extraInitVolumeMounts", func() {
	ctx := context.Background()

	create := func(name string, mounts ...string) error {
		vm := make([]corev1.VolumeMount, 0, len(mounts))
		for _, p := range mounts {
			vm = append(vm, corev1.VolumeMount{Name: "ca", MountPath: p})
		}
		resource := &agentsv1alpha1.HermesAgent{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default"},
			Spec:       agentsv1alpha1.HermesAgentSpec{ExtraInitVolumeMounts: vm},
		}
		err := k8sClient.Create(ctx, resource)
		if err == nil {
			DeferCleanup(func() {
				Expect(k8sClient.Delete(ctx, resource)).To(Succeed())
			})
		}
		return err
	}

	It("rejects the operator's exact mount paths", func() {
		for i, p := range []string{"/opt/data", "/bootstrap", "/tmp"} {
			err := create(fmt.Sprintf("init-mount-exact-%d", i), p)
			Expect(err).To(MatchError(ContainSubstring("mountPath must not be")), p)
		}
	})

	It("rejects trailing-slash variants of the exact paths", func() {
		for i, p := range []string{"/tmp/", "/opt/data/", "/bootstrap/"} {
			err := create(fmt.Sprintf("init-mount-variant-%d", i), p)
			Expect(err).To(MatchError(ContainSubstring("mountPath must not be")), p)
		}
	})

	It("rejects one bad path among good ones", func() {
		err := create("init-mount-mixed", "/proxy-ca", "/tmp", "/other")
		Expect(err).To(MatchError(ContainSubstring("mountPath must not be")))
	})

	It("rejects two entries with the same mountPath", func() {
		err := create("init-mount-duplicate", "/proxy-ca", "/proxy-ca")
		Expect(err).To(MatchError(ContainSubstring("Duplicate value")))
	})

	It("rejects the /hermes- prefix", func() {
		err := create("init-mount-prefix", "/hermes-dotenv-secret")
		Expect(err).To(MatchError(ContainSubstring("mountPath must not be")))
	})

	It("accepts a path nested under a reserved one and an ordinary path", func() {
		Expect(create("init-mount-ok", "/proxy-ca", "/opt/data/ca")).To(Succeed())
	})
})
