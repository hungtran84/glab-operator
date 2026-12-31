package controller

import (
	"context"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// ClusterConfigName is the ConfigMap (in the operator namespace) that holds
// cluster-specific settings. Every key is optional; a missing ConfigMap or key
// falls back to the built-in default, which matches the original GKE setup.
const ClusterConfigName = "cluster-config"

// Keys understood in the cluster-config ConfigMap. Each key can also be set as
// an environment variable of the same name, which takes precedence.
const (
	KeyPlatformNamespace = "PLATFORM_NAMESPACE"
	KeyDNSServerIPs      = "DNS_SERVER_IPS"
	KeyDeniedEgressCIDRs = "DENIED_EGRESS_CIDRS"
	KeyStorageClass      = "STORAGE_CLASS"
	KeyNodeSelector      = "NODE_SELECTOR"
	KeyRuntimeClass      = "RUNTIME_CLASS"
	KeyVClusterImage     = "VCLUSTER_IMAGE"
	KeyK8sDistroImage    = "K8S_DISTRO_IMAGE"
	KeyLabShellImage     = "LAB_SHELL_IMAGE"
	KeyImageRegistry     = "IMAGE_REGISTRY"
	KeyNetworkPolicy     = "NETWORK_POLICY_ENABLED"

	KeyLinuxContainerEnabled      = "LINUX_CONTAINER_ENABLED"
	KeyLinuxContainerImage        = "LINUX_CONTAINER_IMAGE"
	KeyLinuxContainerRuntimeClass = "LINUX_CONTAINER_RUNTIME_CLASS"
	KeyDatabaseEnabled            = "DATABASE_ENABLED"
	KeyDatabaseImage              = "DATABASE_IMAGE"
	KeyLinuxVMEnabled             = "LINUX_VM_ENABLED"

	// KeyLabComputeClass names the GKE ComputeClass for lab workloads.
	// When set, every lab namespace is labeled
	// cloud.google.com/default-compute-class=<value>, and the Pods the
	// operator creates in that namespace select the same class.
	// Empty (default) leaves placement to the cluster default.
	KeyLabComputeClass = "LAB_COMPUTE_CLASS"
)

// ClusterConfig holds cluster-specific settings for lab provisioning.
// No provider names appear here: every difference between clusters is a value.
type ClusterConfig struct {
	// PlatformNamespace is the namespace running the platform (API, web, operator).
	PlatformNamespace string
	// DNSServerIPs, when set, restricts DNS egress (port 53) to these resolver IPs.
	// Empty keeps the default: DNS egress allowed to any destination.
	DNSServerIPs []string
	// DeniedEgressCIDRs are excluded from the HTTPS (443) egress allow rule.
	DeniedEgressCIDRs []string
	// StorageClass is reserved for labs that need persistent volumes. Lab
	// control planes use emptyDir today, so it is recorded but not applied.
	StorageClass string
	// NodeSelector pins lab control-plane and shell pods to matching nodes.
	NodeSelector map[string]string
	// RuntimeClass, when set, is applied to lab control-plane and shell pods.
	RuntimeClass string
	// Images used by lab sessions.
	VClusterImage  string
	K8sDistroImage string
	LabShellImage  string
	// ImageRegistry, when set, replaces the registry host of scenario workload
	// images pulled from docker.io (for example a pull-through mirror).
	ImageRegistry string
	// NetworkPolicyEnabled controls whether lab namespaces get the lab
	// isolation NetworkPolicy. Disable it on clusters whose CNI does not
	// enforce NetworkPolicy only if the policy causes problems; an
	// unenforced policy is otherwise harmless.
	NetworkPolicyEnabled bool

	// Environment types.
	LinuxContainerEnabled      bool
	LinuxContainerImage        string
	LinuxContainerRuntimeClass string
	DatabaseEnabled            bool
	DatabaseImage              string
	LinuxVMEnabled             bool

	// LabComputeClass, when set, places lab workloads on this ComputeClass.
	LabComputeClass string
}

// DefaultClusterConfig returns the settings used when nothing is configured.
func DefaultClusterConfig() ClusterConfig {
	return ClusterConfig{
		PlatformNamespace:    "glab-platform",
		DeniedEgressCIDRs:    []string{"10.10.0.0/20", "10.20.0.0/16", "169.254.169.254/32"},
		VClusterImage:        VClusterImage,
		K8sDistroImage:       K8sDistroImage,
		LabShellImage:        LabShellImage,
		NetworkPolicyEnabled: true,

		LinuxContainerEnabled: true,
		LinuxContainerImage:   "ghcr.io/hungtran84/kubelab-linux:v0.2.0",
		DatabaseEnabled:       true,
		DatabaseImage:         "postgres:16",
		LinuxVMEnabled:        false,
	}
}

func splitList(v string) []string {
	var out []string
	for _, p := range strings.Split(v, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func parseNodeSelector(v string) (map[string]string, error) {
	out := map[string]string{}
	for _, p := range splitList(v) {
		k, val, ok := strings.Cut(p, "=")
		k = strings.TrimSpace(k)
		if !ok || k == "" {
			return nil, fmt.Errorf("%s: %q is not key=value", KeyNodeSelector, p)
		}
		out[k] = strings.TrimSpace(val)
	}
	return out, nil
}

// Apply overlays the given key/value settings on c.
func (c *ClusterConfig) Apply(values map[string]string) error {
	get := func(k string) (string, bool) {
		v, ok := values[k]
		v = strings.TrimSpace(v)
		return v, ok && v != ""
	}
	if v, ok := get(KeyPlatformNamespace); ok {
		c.PlatformNamespace = v
	}
	if v, ok := get(KeyDNSServerIPs); ok {
		ips := splitList(v)
		for _, ip := range ips {
			if net.ParseIP(ip) == nil {
				return fmt.Errorf("%s: %q is not an IP address", KeyDNSServerIPs, ip)
			}
		}
		c.DNSServerIPs = ips
	}
	if v, ok := values[KeyDeniedEgressCIDRs]; ok {
		cidrs := splitList(v)
		for _, cidr := range cidrs {
			if _, _, err := net.ParseCIDR(cidr); err != nil {
				return fmt.Errorf("%s: %q is not a CIDR", KeyDeniedEgressCIDRs, cidr)
			}
		}
		// An explicitly empty value means "deny nothing extra".
		c.DeniedEgressCIDRs = cidrs
	}
	if v, ok := get(KeyStorageClass); ok {
		c.StorageClass = v
	}
	if v, ok := get(KeyNodeSelector); ok {
		sel, err := parseNodeSelector(v)
		if err != nil {
			return err
		}
		c.NodeSelector = sel
	}
	if v, ok := get(KeyRuntimeClass); ok {
		c.RuntimeClass = v
	}
	if v, ok := get(KeyVClusterImage); ok {
		c.VClusterImage = v
	}
	if v, ok := get(KeyK8sDistroImage); ok {
		c.K8sDistroImage = v
	}
	if v, ok := get(KeyLabShellImage); ok {
		c.LabShellImage = v
	}
	if v, ok := get(KeyImageRegistry); ok {
		c.ImageRegistry = strings.TrimSuffix(v, "/")
	}
	for key, dst := range map[string]*bool{
		KeyLinuxContainerEnabled: &c.LinuxContainerEnabled,
		KeyDatabaseEnabled:       &c.DatabaseEnabled,
		KeyLinuxVMEnabled:        &c.LinuxVMEnabled,
	} {
		if v, ok := values[key]; ok && strings.TrimSpace(v) != "" {
			b, err := strconv.ParseBool(strings.TrimSpace(v))
			if err != nil {
				return fmt.Errorf("%s: %q is not a boolean", key, v)
			}
			*dst = b
		}
	}
	if v, ok := get(KeyLinuxContainerImage); ok {
		c.LinuxContainerImage = v
	}
	if v, ok := values[KeyLinuxContainerRuntimeClass]; ok {
		c.LinuxContainerRuntimeClass = strings.TrimSpace(v)
	}
	if v, ok := get(KeyDatabaseImage); ok {
		c.DatabaseImage = v
	}
	if v, ok := get(KeyLabComputeClass); ok {
		c.LabComputeClass = v
	}
	if v, ok := values[KeyNetworkPolicy]; ok && strings.TrimSpace(v) != "" {
		b, err := strconv.ParseBool(strings.TrimSpace(v))
		if err != nil {
			return fmt.Errorf("%s: %q is not a boolean", KeyNetworkPolicy, v)
		}
		c.NetworkPolicyEnabled = b
	}
	return nil
}

func configKeys() []string {
	return []string{
		KeyPlatformNamespace, KeyDNSServerIPs, KeyDeniedEgressCIDRs, KeyStorageClass,
		KeyNodeSelector, KeyRuntimeClass, KeyVClusterImage, KeyK8sDistroImage,
		KeyLabShellImage, KeyImageRegistry, KeyNetworkPolicy,
		KeyLinuxContainerEnabled, KeyLinuxContainerImage, KeyLinuxContainerRuntimeClass,
		KeyDatabaseEnabled, KeyDatabaseImage, KeyLinuxVMEnabled, KeyLabComputeClass,
	}
}

// LoadClusterConfig reads the cluster-config ConfigMap from namespace (if it
// exists) and then applies environment variables with the same key names.
func LoadClusterConfig(ctx context.Context, c client.Reader, namespace string) (ClusterConfig, bool, error) {
	cfg := DefaultClusterConfig()
	found := false
	if namespace != "" {
		var cm corev1.ConfigMap
		err := c.Get(ctx, types.NamespacedName{Namespace: namespace, Name: ClusterConfigName}, &cm)
		switch {
		case err == nil:
			found = true
			if err := cfg.Apply(cm.Data); err != nil {
				return cfg, found, fmt.Errorf("configmap %s/%s: %w", namespace, ClusterConfigName, err)
			}
		case client.IgnoreNotFound(err) != nil:
			return cfg, found, err
		}
	}
	env := map[string]string{}
	for _, k := range configKeys() {
		if v, ok := os.LookupEnv(k); ok {
			env[k] = v
		}
	}
	if err := cfg.Apply(env); err != nil {
		return cfg, found, fmt.Errorf("environment: %w", err)
	}
	return cfg, found, nil
}

// OperatorNamespace returns the namespace the operator runs in.
func OperatorNamespace() string {
	if v := os.Getenv("POD_NAMESPACE"); v != "" {
		return v
	}
	if b, err := os.ReadFile("/var/run/secrets/kubernetes.io/serviceaccount/namespace"); err == nil {
		return strings.TrimSpace(string(b))
	}
	return "glab-platform"
}

// activeConfig is the process-wide cluster configuration. It defaults to the
// built-in values until SetClusterConfig is called from main.
var activeConfig = DefaultClusterConfig()

// SetClusterConfig installs the cluster configuration used for new lab objects.
func SetClusterConfig(c ClusterConfig) { activeConfig = c }

// RewriteScenarioImage points docker.io images at the configured registry mirror.
func RewriteScenarioImage(image string) string {
	reg := activeConfig.ImageRegistry
	if reg == "" || image == "" {
		return image
	}
	first, rest, hasSlash := strings.Cut(image, "/")
	if !hasSlash {
		return reg + "/library/" + image
	}
	if strings.ContainsAny(first, ".:") || first == "localhost" {
		if first == "docker.io" || first == "index.docker.io" {
			return reg + "/" + rest
		}
		return image
	}
	return reg + "/" + image
}

const computeClassSelector = "cloud.google.com/compute-class"

func applyPodPlacement(spec *corev1.PodSpec) {
	if activeConfig.LabComputeClass != "" {
		if spec.NodeSelector == nil {
			spec.NodeSelector = map[string]string{}
		}
		spec.NodeSelector[computeClassSelector] = activeConfig.LabComputeClass
	}
	if len(activeConfig.NodeSelector) > 0 {
		if spec.NodeSelector == nil {
			spec.NodeSelector = map[string]string{}
		}
		for k, v := range activeConfig.NodeSelector {
			spec.NodeSelector[k] = v
		}
	}
	if activeConfig.RuntimeClass != "" {
		rc := activeConfig.RuntimeClass
		spec.RuntimeClassName = &rc
	}
}

// rewriteScenarioImages walks a decoded setup object and points every
// container image pulled from docker.io at the configured registry mirror.
func rewriteScenarioImages(v any) {
	if activeConfig.ImageRegistry == "" {
		return
	}
	switch t := v.(type) {
	case map[string]any:
		for k, val := range t {
			if k == "image" {
				if img, ok := val.(string); ok {
					t[k] = RewriteScenarioImage(img)
					continue
				}
			}
			rewriteScenarioImages(val)
		}
	case []any:
		for _, item := range t {
			rewriteScenarioImages(item)
		}
	}
}
