package controller

import (
	"fmt"
	"strings"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/intstr"
	"k8s.io/client-go/tools/clientcmd"
	clientcmdapi "k8s.io/client-go/tools/clientcmd/api"
)

const (
	// Pinned images for reproducible, minimal lab sessions.
	VClusterImage       = "ghcr.io/loft-sh/vcluster-pro:0.31.0"
	K8sDistroImage      = "ghcr.io/loft-sh/kubernetes:v1.34.0"
	LabShellImage       = "alpine/kubectl:1.37.4"
	VClusterName        = "vcluster"
	ControlPlaneService = "kubernetes-api"
	ShellPodName        = "lab-shell"
	KubeconfigSecret    = "vc-vcluster"
	LabKubeconfigSecret = "lab-kubeconfig"
	VClusterConfigName  = "vc-config-vcluster"
)

func boolPtr(v bool) *bool    { return &v }
func int32Ptr(v int32) *int32 { return &v }
func int64Ptr(v int64) *int64 { return &v }

const defaultComputeClassLabel = "cloud.google.com/default-compute-class"

func labNamespace(ns, sessionName, user, scenario string) *corev1.Namespace {
	labels := map[string]string{
		"app.kubernetes.io/managed-by":       "glab-operator",
		"lab.glab.io/session":                sessionName,
		"lab.glab.io/scenario":               scenario,
		"pod-security.kubernetes.io/enforce": "baseline",
		"pod-security.kubernetes.io/warn":    "restricted",
		"pod-security.kubernetes.io/audit":   "restricted",
	}
	// Namespace default ComputeClass: GKE applies it to every Pod created in
	// the namespace that does not select a class itself, including Pods that
	// vCluster syncs from the virtual cluster to the host.
	if activeConfig.LabComputeClass != "" {
		labels[defaultComputeClassLabel] = activeConfig.LabComputeClass
	}
	return &corev1.Namespace{
		ObjectMeta: metav1.ObjectMeta{
			Name:   ns,
			Labels: labels,
			Annotations: map[string]string{
				"lab.glab.io/user": user,
			},
		},
	}
}

func labResourceQuota(ns string) *corev1.ResourceQuota {
	return &corev1.ResourceQuota{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "lab-quota",
			Namespace: ns,
		},
		Spec: corev1.ResourceQuotaSpec{
			Hard: corev1.ResourceList{
				corev1.ResourceRequestsCPU:            resource.MustParse("600m"),
				corev1.ResourceRequestsMemory:         resource.MustParse("1Gi"),
				corev1.ResourceLimitsCPU:              resource.MustParse("2"),
				corev1.ResourceLimitsMemory:           resource.MustParse("3Gi"),
				corev1.ResourcePods:                   resource.MustParse("12"),
				corev1.ResourcePersistentVolumeClaims: resource.MustParse("0"),
			},
		},
	}
}

func labLimitRange(ns string) *corev1.LimitRange {
	return &corev1.LimitRange{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "lab-limits",
			Namespace: ns,
		},
		Spec: corev1.LimitRangeSpec{
			Limits: []corev1.LimitRangeItem{
				{
					Type: corev1.LimitTypeContainer,
					DefaultRequest: corev1.ResourceList{
						corev1.ResourceCPU:    resource.MustParse("25m"),
						corev1.ResourceMemory: resource.MustParse("32Mi"),
					},
					Default: corev1.ResourceList{
						corev1.ResourceCPU:    resource.MustParse("150m"),
						corev1.ResourceMemory: resource.MustParse("192Mi"),
					},
				},
			},
		},
	}
}

// dnsEgressRule allows DNS (port 53). With no configured resolver IPs it allows
// DNS to any destination; otherwise only to the configured resolver IPs.
func dnsEgressRule(udp, tcp corev1.Protocol, port53 intstr.IntOrString) networkingv1.NetworkPolicyEgressRule {
	rule := networkingv1.NetworkPolicyEgressRule{
		Ports: []networkingv1.NetworkPolicyPort{
			{Protocol: &udp, Port: &port53},
			{Protocol: &tcp, Port: &port53},
		},
	}
	for _, ip := range activeConfig.DNSServerIPs {
		cidr := ip + "/32"
		if strings.Contains(ip, ":") {
			cidr = ip + "/128"
		}
		rule.To = append(rule.To, networkingv1.NetworkPolicyPeer{IPBlock: &networkingv1.IPBlock{CIDR: cidr}})
	}
	return rule
}

func labNetworkPolicy(ns string) *networkingv1.NetworkPolicy {
	tcp := corev1.ProtocolTCP
	udp := corev1.ProtocolUDP
	port53 := intstr.FromInt(53)
	port443 := intstr.FromInt(443)
	port8443 := intstr.FromInt(8443)

	return &networkingv1.NetworkPolicy{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "lab-isolation",
			Namespace: ns,
		},
		Spec: networkingv1.NetworkPolicySpec{
			PodSelector: metav1.LabelSelector{},
			PolicyTypes: []networkingv1.PolicyType{
				networkingv1.PolicyTypeIngress,
				networkingv1.PolicyTypeEgress,
			},
			Ingress: []networkingv1.NetworkPolicyIngressRule{
				{
					From: []networkingv1.NetworkPolicyPeer{
						{PodSelector: &metav1.LabelSelector{}},
					},
				},
				{
					From: []networkingv1.NetworkPolicyPeer{
						{
							NamespaceSelector: &metav1.LabelSelector{
								MatchLabels: map[string]string{
									"kubernetes.io/metadata.name": activeConfig.PlatformNamespace,
								},
							},
						},
					},
					Ports: []networkingv1.NetworkPolicyPort{
						{Protocol: &tcp, Port: &port8443},
					},
				},
			},
			Egress: []networkingv1.NetworkPolicyEgressRule{
				{
					To: []networkingv1.NetworkPolicyPeer{
						{PodSelector: &metav1.LabelSelector{}},
					},
				},
				dnsEgressRule(udp, tcp, port53),
				{
					To: []networkingv1.NetworkPolicyPeer{
						{
							IPBlock: &networkingv1.IPBlock{
								CIDR:   "0.0.0.0/0",
								Except: append([]string(nil), activeConfig.DeniedEgressCIDRs...),
							},
						},
					},
					Ports: []networkingv1.NetworkPolicyPort{
						{Protocol: &tcp, Port: &port443},
					},
				},
			},
		},
	}
}

func vclusterServiceAccount(ns string) *corev1.ServiceAccount {
	return &corev1.ServiceAccount{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "vc-" + VClusterName,
			Namespace: ns,
		},
	}
}

func vclusterWorkloadServiceAccount(ns string) *corev1.ServiceAccount {
	return &corev1.ServiceAccount{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "vc-workload-" + VClusterName,
			Namespace: ns,
		},
	}
}

func vclusterRole(ns string) *rbacv1.Role {
	return &rbacv1.Role{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "vc-" + VClusterName,
			Namespace: ns,
		},
		Rules: []rbacv1.PolicyRule{
			{
				APIGroups: []string{""},
				Resources: []string{"configmaps", "secrets", "services", "pods", "pods/attach", "pods/portforward", "pods/exec", "persistentvolumeclaims"},
				Verbs:     []string{"create", "delete", "patch", "update", "get", "list", "watch"},
			},
			{
				APIGroups: []string{""},
				Resources: []string{"pods/status", "pods/ephemeralcontainers"},
				Verbs:     []string{"patch", "update"},
			},
			{
				APIGroups: []string{"apps"},
				Resources: []string{"statefulsets", "replicasets", "deployments"},
				Verbs:     []string{"get", "list", "watch"},
			},
			{
				APIGroups: []string{""},
				Resources: []string{"endpoints", "pods/log"},
				Verbs:     []string{"get", "list", "watch"},
			},
			{
				APIGroups: []string{""},
				Resources: []string{"endpoints"},
				Verbs:     []string{"create", "delete", "patch", "update"},
			},
			{
				APIGroups: []string{""},
				Resources: []string{"events"},
				Verbs:     []string{"create", "get", "list", "watch"},
			},
			{
				APIGroups: []string{"discovery.k8s.io"},
				Resources: []string{"endpointslices"},
				Verbs:     []string{"create", "delete", "patch", "update", "get", "list", "watch"},
			},
			{
				APIGroups: []string{"coordination.k8s.io"},
				Resources: []string{"leases"},
				Verbs:     []string{"create", "delete", "patch", "update", "get", "list", "watch"},
			},
			{
				APIGroups: []string{"networking.k8s.io"},
				Resources: []string{"networkpolicies"},
				Verbs:     []string{"create", "delete", "patch", "update", "get", "list", "watch"},
			},
		},
	}
}

func vclusterNodeReaderBindingName(ns string) string {
	return "vc-nodes-" + ns
}

func vclusterNodeReaderBinding(ns string) *rbacv1.ClusterRoleBinding {
	return &rbacv1.ClusterRoleBinding{
		ObjectMeta: metav1.ObjectMeta{
			Name: vclusterNodeReaderBindingName(ns),
			Labels: map[string]string{
				"app.kubernetes.io/managed-by": "glab-operator",
				"lab.glab.io/namespace":        ns,
			},
		},
		Subjects: []rbacv1.Subject{
			{
				Kind:      "ServiceAccount",
				Name:      "vc-" + VClusterName,
				Namespace: ns,
			},
		},
		RoleRef: rbacv1.RoleRef{
			APIGroup: "rbac.authorization.k8s.io",
			Kind:     "ClusterRole",
			Name:     "glab-vcluster-node-reader",
		},
	}
}

func vclusterRoleBinding(ns string) *rbacv1.RoleBinding {
	return &rbacv1.RoleBinding{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "vc-" + VClusterName,
			Namespace: ns,
		},
		Subjects: []rbacv1.Subject{
			{
				Kind:      "ServiceAccount",
				Name:      "vc-" + VClusterName,
				Namespace: ns,
			},
		},
		RoleRef: rbacv1.RoleRef{
			APIGroup: "rbac.authorization.k8s.io",
			Kind:     "Role",
			Name:     "vc-" + VClusterName,
		},
	}
}

func vclusterConfigSecret(ns string, multiNode bool) *corev1.Secret {
	var cfg string
	if multiNode {
		cfg = fmt.Sprintf(`controlPlane:
  distro:
    k8s:
      enabled: true
      apiServer:
        enabled: true
      controllerManager:
        enabled: true
      scheduler:
        enabled: true
  backingStore:
    database:
      embedded:
        enabled: true
  coredns:
    enabled: false
  proxy:
    bindAddress: "0.0.0.0"
    port: 8443
    extraSANs:
      - %[4]s
      - kubernetes-api
      - vcluster.%[2]s.svc
      - vcluster.%[2]s.svc.cluster.local
  statefulSet:
    persistence:
      volumeClaim:
        enabled: false
networking:
  advanced:
    clusterDomain: cluster.local
sync:
  fromHost:
    nodes:
      enabled: true
      selector:
        all: false
        labels:
          lab.internal/sync-host-nodes: "never"
  toHost:
    pods:
      enabled: false
    services:
      enabled: false
    endpoints:
      enabled: false
    endpointSlices:
      enabled: false
    configMaps:
      enabled: false
    secrets:
      enabled: false
    persistentVolumeClaims:
      enabled: false
exportKubeConfig:
  server: https://%[1]s.%[2]s.svc:443
  secret:
    name: %[3]s
`, VClusterName, ns, KubeconfigSecret, ControlPlaneService)
	} else {
		cfg = fmt.Sprintf(`controlPlane:
  distro:
    k8s:
      enabled: true
      apiServer:
        enabled: true
      controllerManager:
        enabled: true
  backingStore:
    database:
      embedded:
        enabled: true
  coredns:
    enabled: true
    service:
      spec:
        type: ClusterIP
    deployment:
      replicas: 1
      resources:
        requests:
          cpu: 50m
          memory: 64Mi
          ephemeral-storage: 32Mi
        limits:
          cpu: 100m
          memory: 128Mi
          ephemeral-storage: 64Mi
  proxy:
    bindAddress: "0.0.0.0"
    port: 8443
    extraSANs:
      - %[4]s
      - kubernetes-api
      - vcluster.%[2]s.svc
      - vcluster.%[2]s.svc.cluster.local
  statefulSet:
    persistence:
      volumeClaim:
        enabled: false
networking:
  advanced:
    clusterDomain: cluster.local
sync:
  fromHost:
    nodes:
      enabled: false
  toHost:
    pods:
      enabled: true
    services:
      enabled: true
    endpoints:
      enabled: true
    endpointSlices:
      enabled: true
    configMaps:
      enabled: true
    secrets:
      enabled: true
    networkPolicies:
      enabled: true
    persistentVolumeClaims:
      enabled: false
exportKubeConfig:
  server: https://%[1]s.%[2]s.svc:443
  secret:
    name: %[3]s
`, VClusterName, ns, KubeconfigSecret, ControlPlaneService)
	}

	return &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{
			Name:      VClusterConfigName,
			Namespace: ns,
			Labels: map[string]string{
				"app":     "vcluster",
				"release": VClusterName,
			},
		},
		Type: corev1.SecretTypeOpaque,
		StringData: map[string]string{
			"config.yaml": cfg,
		},
	}
}

func vclusterService(ns string) *corev1.Service {
	return &corev1.Service{
		ObjectMeta: metav1.ObjectMeta{
			Name:      VClusterName,
			Namespace: ns,
			Labels: map[string]string{
				"app":                      "vcluster",
				"release":                  VClusterName,
				"vcluster.loft.sh/service": "true",
			},
		},
		Spec: corev1.ServiceSpec{
			Type: corev1.ServiceTypeClusterIP,
			Selector: map[string]string{
				"app":     "vcluster",
				"release": VClusterName,
			},
			Ports: []corev1.ServicePort{
				{
					Name:       "https",
					Port:       443,
					TargetPort: intstr.FromInt(8443),
					Protocol:   corev1.ProtocolTCP,
				},
			},
		},
	}
}

// controlPlaneService exposes the virtual API server under a neutral DNS name
// ("controlplane:6443") for the student shell kubeconfig.
func controlPlaneService(ns string) *corev1.Service {
	return &corev1.Service{
		ObjectMeta: metav1.ObjectMeta{
			Name:      ControlPlaneService,
			Namespace: ns,
		},
		Spec: corev1.ServiceSpec{
			Type: corev1.ServiceTypeClusterIP,
			Selector: map[string]string{
				"app":     "vcluster",
				"release": VClusterName,
			},
			Ports: []corev1.ServicePort{
				{
					Name:       "https",
					Port:       6443,
					TargetPort: intstr.FromInt(8443),
					Protocol:   corev1.ProtocolTCP,
				},
			},
		},
	}
}

func vclusterHeadlessService(ns string) *corev1.Service {
	return &corev1.Service{
		ObjectMeta: metav1.ObjectMeta{
			Name:      VClusterName + "-headless",
			Namespace: ns,
			Labels: map[string]string{
				"app":     "vcluster",
				"release": VClusterName,
			},
		},
		Spec: corev1.ServiceSpec{
			ClusterIP: corev1.ClusterIPNone,
			Selector: map[string]string{
				"app":     "vcluster",
				"release": VClusterName,
			},
			Ports: []corev1.ServicePort{
				{
					Name:       "https",
					Port:       443,
					TargetPort: intstr.FromInt(8443),
					Protocol:   corev1.ProtocolTCP,
				},
			},
		},
	}
}

func vclusterStatefulSet(ns string) *appsv1.StatefulSet {
	labels := map[string]string{
		"app":     "vcluster",
		"release": VClusterName,
	}

	sts := &appsv1.StatefulSet{
		ObjectMeta: metav1.ObjectMeta{
			Name:      VClusterName,
			Namespace: ns,
			Labels:    labels,
		},
		Spec: appsv1.StatefulSetSpec{
			Replicas:            int32Ptr(1),
			ServiceName:         VClusterName + "-headless",
			PodManagementPolicy: appsv1.ParallelPodManagement,
			Selector: &metav1.LabelSelector{
				MatchLabels: labels,
			},
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{
					Labels: labels,
				},
				Spec: corev1.PodSpec{
					ServiceAccountName:            "vc-" + VClusterName,
					TerminationGracePeriodSeconds: int64Ptr(15),
					SecurityContext: &corev1.PodSecurityContext{
						SeccompProfile: &corev1.SeccompProfile{
							Type: corev1.SeccompProfileTypeRuntimeDefault,
						},
					},
					Volumes: []corev1.Volume{
						{Name: "data", VolumeSource: corev1.VolumeSource{EmptyDir: &corev1.EmptyDirVolumeSource{}}},
						{Name: "binaries", VolumeSource: corev1.VolumeSource{EmptyDir: &corev1.EmptyDirVolumeSource{}}},
						{Name: "certs", VolumeSource: corev1.VolumeSource{EmptyDir: &corev1.EmptyDirVolumeSource{}}},
						{Name: "helm-cache", VolumeSource: corev1.VolumeSource{EmptyDir: &corev1.EmptyDirVolumeSource{}}},
						{Name: "tmp", VolumeSource: corev1.VolumeSource{EmptyDir: &corev1.EmptyDirVolumeSource{}}},
						{
							Name: "vcluster-config",
							VolumeSource: corev1.VolumeSource{
								Secret: &corev1.SecretVolumeSource{
									SecretName: VClusterConfigName,
								},
							},
						},
					},
					InitContainers: []corev1.Container{
						{
							Name:    "kubernetes",
							Image:   activeConfig.K8sDistroImage,
							Command: []string{"cp"},
							Args:    []string{"-r", "/kubernetes/.", "/binaries/"},
							VolumeMounts: []corev1.VolumeMount{
								{Name: "binaries", MountPath: "/binaries"},
							},
							Resources: corev1.ResourceRequirements{
								Requests: corev1.ResourceList{
									corev1.ResourceCPU:    resource.MustParse("50m"),
									corev1.ResourceMemory: resource.MustParse("64Mi"),
								},
								Limits: corev1.ResourceList{
									corev1.ResourceCPU:    resource.MustParse("200m"),
									corev1.ResourceMemory: resource.MustParse("256Mi"),
								},
							},
							SecurityContext: &corev1.SecurityContext{
								AllowPrivilegeEscalation: boolPtr(false),
								Capabilities:             &corev1.Capabilities{Drop: []corev1.Capability{"ALL"}},
							},
						},
					},
					Containers: []corev1.Container{
						{
							Name:  "syncer",
							Image: activeConfig.VClusterImage,
							Env: []corev1.EnvVar{
								{Name: "VCLUSTER_NAME", Value: VClusterName},
								{Name: "LOFT_LOG_ENCODING", Value: "console"},
								{
									Name: "POD_NAME",
									ValueFrom: &corev1.EnvVarSource{
										FieldRef: &corev1.ObjectFieldSelector{FieldPath: "metadata.name"},
									},
								},
								{
									Name: "POD_IP",
									ValueFrom: &corev1.EnvVarSource{
										FieldRef: &corev1.ObjectFieldSelector{FieldPath: "status.podIP"},
									},
								},
								{
									Name: "NODE_NAME",
									ValueFrom: &corev1.EnvVarSource{
										FieldRef: &corev1.ObjectFieldSelector{FieldPath: "spec.nodeName"},
									},
								},
								{
									Name: "NODE_IP",
									ValueFrom: &corev1.EnvVarSource{
										FieldRef: &corev1.ObjectFieldSelector{FieldPath: "status.hostIP"},
									},
								},
							},
							VolumeMounts: []corev1.VolumeMount{
								{Name: "data", MountPath: "/data"},
								{Name: "binaries", MountPath: "/binaries"},
								{Name: "certs", MountPath: "/pki"},
								{Name: "helm-cache", MountPath: "/.cache/helm"},
								{Name: "vcluster-config", MountPath: "/var/lib/vcluster"},
								{Name: "tmp", MountPath: "/tmp"},
							},
							Resources: corev1.ResourceRequirements{
								Requests: corev1.ResourceList{
									corev1.ResourceCPU:    resource.MustParse("100m"),
									corev1.ResourceMemory: resource.MustParse("256Mi"),
								},
								Limits: corev1.ResourceList{
									corev1.ResourceCPU:    resource.MustParse("1"),
									corev1.ResourceMemory: resource.MustParse("1Gi"),
								},
							},
							SecurityContext: &corev1.SecurityContext{
								AllowPrivilegeEscalation: boolPtr(false),
								RunAsUser:                int64Ptr(0),
								RunAsGroup:               int64Ptr(0),
								Capabilities:             &corev1.Capabilities{Drop: []corev1.Capability{"ALL"}},
							},
							StartupProbe: &corev1.Probe{
								ProbeHandler: corev1.ProbeHandler{
									HTTPGet: &corev1.HTTPGetAction{
										Path:   "/readyz",
										Port:   intstr.FromInt(8443),
										Scheme: corev1.URISchemeHTTPS,
									},
								},
								PeriodSeconds:    5,
								TimeoutSeconds:   3,
								FailureThreshold: 36,
							},
							ReadinessProbe: &corev1.Probe{
								ProbeHandler: corev1.ProbeHandler{
									HTTPGet: &corev1.HTTPGetAction{
										Path:   "/readyz",
										Port:   intstr.FromInt(8443),
										Scheme: corev1.URISchemeHTTPS,
									},
								},
								PeriodSeconds:    5,
								TimeoutSeconds:   3,
								FailureThreshold: 6,
							},
							LivenessProbe: &corev1.Probe{
								ProbeHandler: corev1.ProbeHandler{
									HTTPGet: &corev1.HTTPGetAction{
										Path:   "/healthz",
										Port:   intstr.FromInt(8443),
										Scheme: corev1.URISchemeHTTPS,
									},
								},
								InitialDelaySeconds: 30,
								PeriodSeconds:       10,
								TimeoutSeconds:      3,
								FailureThreshold:    6,
							},
						},
					},
				},
			},
		},
	}
	applyPodPlacement(&sts.Spec.Template.Spec)
	return sts
}

// sanitizedKubeconfigSecret creates a neutral student kubeconfig Secret that hides
// internal service names, cluster names, and namespaces.
func sanitizedKubeconfigSecret(ns string, rawKubeconfig []byte) (*corev1.Secret, error) {
	orig, err := clientcmd.Load(rawKubeconfig)
	if err != nil {
		return nil, fmt.Errorf("load kubeconfig: %w", err)
	}

	cluster := clientcmdapi.NewCluster()
	cluster.Server = fmt.Sprintf("https://%s:6443", ControlPlaneService)
	for _, c := range orig.Clusters {
		cluster.CertificateAuthorityData = c.CertificateAuthorityData
		cluster.InsecureSkipTLSVerify = c.InsecureSkipTLSVerify
		break
	}

	authInfo := clientcmdapi.NewAuthInfo()
	for _, a := range orig.AuthInfos {
		authInfo.ClientCertificateData = a.ClientCertificateData
		authInfo.ClientKeyData = a.ClientKeyData
		authInfo.Token = a.Token
		break
	}

	clean := clientcmdapi.NewConfig()
	clean.Clusters["kubernetes"] = cluster
	clean.AuthInfos["kubernetes-admin"] = authInfo
	clean.Contexts["kubernetes-admin@kubernetes"] = &clientcmdapi.Context{
		Cluster:  "kubernetes",
		AuthInfo: "kubernetes-admin",
	}
	clean.CurrentContext = "kubernetes-admin@kubernetes"

	encoded, err := clientcmd.Write(*clean)
	if err != nil {
		return nil, fmt.Errorf("encode clean kubeconfig: %w", err)
	}

	return &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{
			Name:      LabKubeconfigSecret,
			Namespace: ns,
		},
		Type: corev1.SecretTypeOpaque,
		Data: map[string][]byte{
			"config": encoded,
		},
	}, nil
}

func labShellPod(ns string) *corev1.Pod {
	mode := int32(0444)
	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name:      ShellPodName,
			Namespace: ns,
			Labels: map[string]string{
				"app":                   "lab-shell",
				"lab.glab.io/component": "shell",
			},
		},
		Spec: corev1.PodSpec{
			Hostname:                      "controlplane",
			AutomountServiceAccountToken:  boolPtr(false),
			RestartPolicy:                 corev1.RestartPolicyAlways,
			TerminationGracePeriodSeconds: int64Ptr(3),
			SecurityContext: &corev1.PodSecurityContext{
				RunAsNonRoot: boolPtr(true),
				RunAsUser:    int64Ptr(1000),
				RunAsGroup:   int64Ptr(1000),
				SeccompProfile: &corev1.SeccompProfile{
					Type: corev1.SeccompProfileTypeRuntimeDefault,
				},
			},
			Volumes: []corev1.Volume{
				{
					Name: "kubeconfig",
					VolumeSource: corev1.VolumeSource{
						Secret: &corev1.SecretVolumeSource{
							SecretName:  LabKubeconfigSecret,
							DefaultMode: &mode,
							Items: []corev1.KeyToPath{
								{Key: "config", Path: "config"},
							},
						},
					},
				},
				{
					Name: "tmp",
					VolumeSource: corev1.VolumeSource{
						EmptyDir: &corev1.EmptyDirVolumeSource{},
					},
				},
			},
			Containers: []corev1.Container{
				{
					Name:    "shell",
					Image:   activeConfig.LabShellImage,
					Command: []string{"/bin/sh", "-c", "exec sleep infinity"},
					Env: []corev1.EnvVar{
						{Name: "KUBECONFIG", Value: "/etc/kube/config"},
						{Name: "HOME", Value: "/tmp"},
						{Name: "USER", Value: "student"},
						{Name: "LOGNAME", Value: "student"},
						{Name: "HOSTNAME", Value: "controlplane"},
						{Name: "TERM", Value: "xterm-256color"},
						{Name: "PS1", Value: "student@controlplane:~$ "},
					},
					VolumeMounts: []corev1.VolumeMount{
						{Name: "kubeconfig", MountPath: "/etc/kube", ReadOnly: true},
						{Name: "tmp", MountPath: "/tmp"},
					},
					Resources: corev1.ResourceRequirements{
						Requests: corev1.ResourceList{
							corev1.ResourceCPU:              resource.MustParse("50m"),
							corev1.ResourceMemory:           resource.MustParse("64Mi"),
							corev1.ResourceEphemeralStorage: resource.MustParse("32Mi"),
						},
						Limits: corev1.ResourceList{
							corev1.ResourceCPU:              resource.MustParse("200m"),
							corev1.ResourceMemory:           resource.MustParse("256Mi"),
							corev1.ResourceEphemeralStorage: resource.MustParse("64Mi"),
						},
					},
					SecurityContext: &corev1.SecurityContext{
						AllowPrivilegeEscalation: boolPtr(false),
						ReadOnlyRootFilesystem:   boolPtr(true),
						Capabilities:             &corev1.Capabilities{Drop: []corev1.Capability{"ALL"}},
					},
				},
			},
		},
	}
	applyPodPlacement(&pod.Spec)
	return pod
}
