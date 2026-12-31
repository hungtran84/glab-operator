package controller

import (
	"testing"

	corev1 "k8s.io/api/core/v1"
)

func TestDefaultClusterConfigKeepsOriginalPolicy(t *testing.T) {
	SetClusterConfig(DefaultClusterConfig())
	np := labNetworkPolicy("lab-x")
	dns := np.Spec.Egress[1]
	if len(dns.To) != 0 {
		t.Fatalf("default DNS egress should not restrict destinations, got %v", dns.To)
	}
	ex := np.Spec.Egress[2].To[0].IPBlock.Except
	want := []string{"10.10.0.0/20", "10.20.0.0/16", "169.254.169.254/32"}
	if len(ex) != len(want) {
		t.Fatalf("except = %v", ex)
	}
	for i := range want {
		if ex[i] != want[i] {
			t.Fatalf("except = %v", ex)
		}
	}
	from := np.Spec.Ingress[1].From[0].NamespaceSelector.MatchLabels["kubernetes.io/metadata.name"]
	if from != "glab-platform" {
		t.Fatalf("platform namespace = %s", from)
	}
	sts := vclusterStatefulSet("lab-x")
	if sts.Spec.Template.Spec.NodeSelector != nil || sts.Spec.Template.Spec.RuntimeClassName != nil {
		t.Fatalf("default placement should be empty")
	}
	if sts.Spec.Template.Spec.Containers[0].Image != VClusterImage {
		t.Fatalf("image changed")
	}
}

func TestClusterConfigOverrides(t *testing.T) {
	cfg := DefaultClusterConfig()
	err := cfg.Apply(map[string]string{
		"DNS_SERVER_IPS":      "10.43.0.10",
		"DENIED_EGRESS_CIDRS": "10.42.0.0/16, 10.43.0.0/16, 169.254.169.254/32",
		"NODE_SELECTOR":       "workload=labs",
		"RUNTIME_CLASS":       "kata",
		"PLATFORM_NAMESPACE":  "platform",
		"IMAGE_REGISTRY":      "mirror.example.com/dockerhub",
	})
	if err != nil {
		t.Fatal(err)
	}
	SetClusterConfig(cfg)
	defer SetClusterConfig(DefaultClusterConfig())
	np := labNetworkPolicy("lab-x")
	if got := np.Spec.Egress[1].To[0].IPBlock.CIDR; got != "10.43.0.10/32" {
		t.Fatalf("dns cidr = %s", got)
	}
	if got := np.Spec.Egress[2].To[0].IPBlock.Except[0]; got != "10.42.0.0/16" {
		t.Fatalf("denied = %s", got)
	}
	pod := labShellPod("lab-x")
	if pod.Spec.NodeSelector["workload"] != "labs" || pod.Spec.RuntimeClassName == nil || *pod.Spec.RuntimeClassName != "kata" {
		t.Fatalf("placement not applied: %+v", pod.Spec.NodeSelector)
	}
	cases := map[string]string{
		"busybox:1.36":            "mirror.example.com/dockerhub/library/busybox:1.36",
		"library/busybox":         "mirror.example.com/dockerhub/library/busybox",
		"docker.io/library/nginx": "mirror.example.com/dockerhub/library/nginx",
		"ghcr.io/loft-sh/x:1":     "ghcr.io/loft-sh/x:1",
	}
	for in, want := range cases {
		if got := RewriteScenarioImage(in); got != want {
			t.Errorf("%s -> %s, want %s", in, got, want)
		}
	}
	_ = corev1.Pod{}
}

func TestClusterConfigRejectsBadValues(t *testing.T) {
	cfg := DefaultClusterConfig()
	if err := cfg.Apply(map[string]string{"DNS_SERVER_IPS": "not-an-ip"}); err == nil {
		t.Fatal("expected error")
	}
	if err := cfg.Apply(map[string]string{"DENIED_EGRESS_CIDRS": "10.0.0.0"}); err == nil {
		t.Fatal("expected error")
	}
}
