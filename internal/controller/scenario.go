package controller

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"path"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	yamlutil "k8s.io/apimachinery/pkg/util/yaml"
	"k8s.io/client-go/discovery/cached/memory"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/restmapper"
	"k8s.io/client-go/tools/clientcmd"
	"sigs.k8s.io/yaml"

	"github.com/hungtran84/glab-operator/scenarios"
)

type scenarioMeta struct {
	ID          string       `yaml:"id"`
	Nodes       int          `yaml:"nodes"`
	NodeConfigs []nodeConfig `yaml:"nodeConfigs"`
}

type nodeConfig struct {
	Name   string            `yaml:"name"`
	Role   string            `yaml:"role"`
	Labels map[string]string `yaml:"labels"`
	Taints []nodeTaint       `yaml:"taints"`
}

type nodeTaint struct {
	Key    string `yaml:"key"`
	Value  string `yaml:"value"`
	Effect string `yaml:"effect"`
}

// IsMultiNodeScenario reports whether the scenario requests 2 or more virtual nodes.
func IsMultiNodeScenario(scenarioID string) bool {
	metaRaw, err := scenarios.FS.ReadFile(path.Join(scenarioID, "scenario.yaml"))
	if err != nil {
		return false
	}
	var sm scenarioMeta
	if err := yaml.Unmarshal(metaRaw, &sm); err != nil {
		return false
	}
	return sm.Nodes >= 2 || len(sm.NodeConfigs) >= 2
}

// SeedScenario initializes virtual nodes (for multi-node labs) and applies setup.yaml inside the session cluster.
func SeedScenario(ctx context.Context, kubeconfigBytes []byte, scenarioID string) error {
	metaPath := path.Join(scenarioID, "scenario.yaml")
	metaRaw, err := scenarios.FS.ReadFile(metaPath)
	if err != nil {
		return fmt.Errorf("unknown scenario %q: %w", scenarioID, err)
	}
	var sm scenarioMeta
	if err := yaml.Unmarshal(metaRaw, &sm); err != nil {
		return fmt.Errorf("parse scenario.yaml for %q: %w", scenarioID, err)
	}

	setupPath := path.Join(scenarioID, "setup.yaml")
	setupRaw, err := scenarios.FS.ReadFile(setupPath)
	if err != nil {
		return fmt.Errorf("read setup.yaml for %q: %w", scenarioID, err)
	}

	restCfg, err := clientcmd.RESTConfigFromKubeConfig(kubeconfigBytes)
	if err != nil {
		return fmt.Errorf("build rest config: %w", err)
	}

	clientset, err := kubernetes.NewForConfig(restCfg)
	if err != nil {
		return fmt.Errorf("build clientset: %w", err)
	}

	// 1. For multi-node scenarios, seed virtual nodes before workloads so virtual kube-scheduler can place pods.
	if sm.Nodes >= 2 || len(sm.NodeConfigs) >= 2 {
		if err := seedVirtualNodes(ctx, clientset, sm.NodeConfigs); err != nil {
			return err
		}
	}

	// 2. Apply all YAML documents in setup.yaml via dynamic client.
	dynClient, err := dynamic.NewForConfig(restCfg)
	if err != nil {
		return fmt.Errorf("build dynamic client: %w", err)
	}
	mapper := restmapper.NewDeferredDiscoveryRESTMapper(memory.NewMemCacheClient(clientset.Discovery()))

	decoder := yamlutil.NewYAMLOrJSONDecoder(bytes.NewReader(setupRaw), 4096)
	for {
		var rawObj map[string]any
		if err := decoder.Decode(&rawObj); err != nil {
			if err == io.EOF {
				break
			}
			return fmt.Errorf("decode setup.yaml for %q: %w", scenarioID, err)
		}
		if len(rawObj) == 0 {
			continue
		}
		obj := &unstructured.Unstructured{Object: rawObj}
		rewriteScenarioImages(rawObj)
		gvk := obj.GroupVersionKind()
		mapping, err := mapper.RESTMapping(gvk.GroupKind(), gvk.Version)
		if err != nil {
			return fmt.Errorf("map GVK %s: %w", gvk.String(), err)
		}

		var res dynamic.ResourceInterface
		if mapping.Scope.Name() == meta.RESTScopeNameNamespace {
			ns := obj.GetNamespace()
			if ns == "" {
				ns = "default"
				obj.SetNamespace(ns)
			}
			res = dynClient.Resource(mapping.Resource).Namespace(ns)
		} else {
			res = dynClient.Resource(mapping.Resource)
		}

		if _, err := res.Create(ctx, obj, metav1.CreateOptions{}); err != nil && !apierrors.IsAlreadyExists(err) {
			return fmt.Errorf("create %s %s/%s: %w", gvk.Kind, obj.GetNamespace(), obj.GetName(), err)
		}
	}

	return nil
}

func seedVirtualNodes(ctx context.Context, clientset *kubernetes.Clientset, configs []nodeConfig) error {
	now := metav1.NewTime(time.Now().UTC())
	for idx, nc := range configs {
		labels := map[string]string{
			"kubernetes.io/hostname": nc.Name,
			"kubernetes.io/os":       "linux",
			"kubernetes.io/arch":     "amd64",
		}
		for k, v := range nc.Labels {
			labels[k] = v
		}

		taints := make([]corev1.Taint, 0, len(nc.Taints))
		for _, t := range nc.Taints {
			taints = append(taints, corev1.Taint{
				Key:    t.Key,
				Value:  t.Value,
				Effect: corev1.TaintEffect(t.Effect),
			})
		}

		node := &corev1.Node{
			ObjectMeta: metav1.ObjectMeta{
				Name:   nc.Name,
				Labels: labels,
			},
			Spec: corev1.NodeSpec{
				Taints: taints,
			},
		}

		created, err := clientset.CoreV1().Nodes().Create(ctx, node, metav1.CreateOptions{})
		if err != nil {
			if apierrors.IsAlreadyExists(err) {
				created, err = clientset.CoreV1().Nodes().Get(ctx, nc.Name, metav1.GetOptions{})
				if err != nil {
					return fmt.Errorf("get existing virtual node %s: %w", nc.Name, err)
				}
			} else {
				return fmt.Errorf("create virtual node %s: %w", nc.Name, err)
			}
		}

		created.Status = corev1.NodeStatus{
			Phase: corev1.NodeRunning,
			Capacity: corev1.ResourceList{
				corev1.ResourceCPU:              resource.MustParse("2"),
				corev1.ResourceMemory:           resource.MustParse("4Gi"),
				corev1.ResourcePods:             resource.MustParse("110"),
				corev1.ResourceEphemeralStorage: resource.MustParse("20Gi"),
			},
			Allocatable: corev1.ResourceList{
				corev1.ResourceCPU:              resource.MustParse("2"),
				corev1.ResourceMemory:           resource.MustParse("4Gi"),
				corev1.ResourcePods:             resource.MustParse("110"),
				corev1.ResourceEphemeralStorage: resource.MustParse("20Gi"),
			},
			Conditions: []corev1.NodeCondition{
				{
					Type:               corev1.NodeReady,
					Status:             corev1.ConditionTrue,
					LastHeartbeatTime:  now,
					LastTransitionTime: now,
					Reason:             "KubeletReady",
					Message:            "kubelet is posting ready status",
				},
				{
					Type:               corev1.NodeMemoryPressure,
					Status:             corev1.ConditionFalse,
					LastHeartbeatTime:  now,
					LastTransitionTime: now,
					Reason:             "KubeletHasSufficientMemory",
					Message:            "kubelet has sufficient memory available",
				},
				{
					Type:               corev1.NodeDiskPressure,
					Status:             corev1.ConditionFalse,
					LastHeartbeatTime:  now,
					LastTransitionTime: now,
					Reason:             "KubeletHasNoDiskPressure",
					Message:            "kubelet has no disk pressure",
				},
				{
					Type:               corev1.NodePIDPressure,
					Status:             corev1.ConditionFalse,
					LastHeartbeatTime:  now,
					LastTransitionTime: now,
					Reason:             "KubeletHasSufficientPID",
					Message:            "kubelet has sufficient PID available",
				},
			},
			Addresses: []corev1.NodeAddress{
				{Type: corev1.NodeInternalIP, Address: fmt.Sprintf("10.244.0.%d", 10+idx)},
				{Type: corev1.NodeHostName, Address: nc.Name},
			},
			NodeInfo: corev1.NodeSystemInfo{
				OSImage:                 "Ubuntu 24.04.1 LTS",
				KernelVersion:           "6.8.0-49-generic",
				ContainerRuntimeVersion: "containerd://2.0.0",
				KubeletVersion:          "v1.34.0",
				OperatingSystem:         "linux",
				Architecture:            "amd64",
			},
		}

		if _, err := clientset.CoreV1().Nodes().UpdateStatus(ctx, created, metav1.UpdateOptions{}); err != nil {
			return fmt.Errorf("update status for virtual node %s: %w", nc.Name, err)
		}
	}
	return nil
}

// SyncVirtualPodsAndNodes keeps virtual nodes Ready and simulates kubelet pod
// lifecycle (Running/Ready and fast eviction on drain/delete) for multi-node labs.
func SyncVirtualPodsAndNodes(ctx context.Context, kubeconfigBytes []byte) error {
	restCfg, err := clientcmd.RESTConfigFromKubeConfig(kubeconfigBytes)
	if err != nil {
		return err
	}
	clientset, err := kubernetes.NewForConfig(restCfg)
	if err != nil {
		return err
	}

	now := metav1.NewTime(time.Now().UTC())
	nodes, err := clientset.CoreV1().Nodes().List(ctx, metav1.ListOptions{})
	if err == nil {
		for i := range nodes.Items {
			n := &nodes.Items[i]
			for j := range n.Status.Conditions {
				n.Status.Conditions[j].LastHeartbeatTime = now
			}
			_, _ = clientset.CoreV1().Nodes().UpdateStatus(ctx, n, metav1.UpdateOptions{})
		}
	}

	pods, err := clientset.CoreV1().Pods(metav1.NamespaceAll).List(ctx, metav1.ListOptions{})
	if err != nil {
		return err
	}
	zero := int64(0)
	for i := range pods.Items {
		p := &pods.Items[i]
		// Complete pod deletion/eviction immediately (no real kubelet to ack termination).
		if p.DeletionTimestamp != nil {
			_ = clientset.CoreV1().Pods(p.Namespace).Delete(ctx, p.Name, metav1.DeleteOptions{
				GracePeriodSeconds: &zero,
			})
			continue
		}
		// Leave unscheduled pods Pending so real kube-scheduler events remain visible.
		if p.Spec.NodeName == "" {
			continue
		}
		// Transition bound pods to Running & Ready.
		if p.Status.Phase == corev1.PodRunning && isPodReady(p) {
			continue
		}
		podIP := fmt.Sprintf("10.244.1.%d", (i%200)+10)
		hostIP := "10.244.0.10"
		started := true
		cStatuses := make([]corev1.ContainerStatus, 0, len(p.Spec.Containers))
		for _, c := range p.Spec.Containers {
			cStatuses = append(cStatuses, corev1.ContainerStatus{
				Name:    c.Name,
				Image:   c.Image,
				Ready:   true,
				Started: &started,
				State: corev1.ContainerState{
					Running: &corev1.ContainerStateRunning{StartedAt: now},
				},
			})
		}
		p.Status = corev1.PodStatus{
			Phase:     corev1.PodRunning,
			HostIP:    hostIP,
			PodIP:     podIP,
			PodIPs:    []corev1.PodIP{{IP: podIP}},
			StartTime: &now,
			Conditions: []corev1.PodCondition{
				{Type: corev1.PodInitialized, Status: corev1.ConditionTrue, LastTransitionTime: now},
				{Type: corev1.PodReady, Status: corev1.ConditionTrue, LastTransitionTime: now},
				{Type: corev1.ContainersReady, Status: corev1.ConditionTrue, LastTransitionTime: now},
				{Type: corev1.PodScheduled, Status: corev1.ConditionTrue, LastTransitionTime: now},
			},
			ContainerStatuses: cStatuses,
		}
		_, _ = clientset.CoreV1().Pods(p.Namespace).UpdateStatus(ctx, p, metav1.UpdateOptions{})
	}
	return nil
}
