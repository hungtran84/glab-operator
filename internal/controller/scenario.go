package controller

import (
	"context"
	"fmt"
	"path"

	appsv1 "k8s.io/api/apps/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/tools/clientcmd"
	"sigs.k8s.io/yaml"

	"github.com/hungtran84/glab-operator/scenarios"
)

// SeedScenario applies the scenario's setup.yaml inside the session's vCluster.
func SeedScenario(ctx context.Context, kubeconfigBytes []byte, scenarioID string) error {
	setupPath := path.Join(scenarioID, "setup.yaml")
	raw, err := scenarios.FS.ReadFile(setupPath)
	if err != nil {
		return fmt.Errorf("unknown scenario %q: %w", scenarioID, err)
	}

	var deploy appsv1.Deployment
	if err := yaml.Unmarshal(raw, &deploy); err != nil {
		return fmt.Errorf("parse setup.yaml for %q: %w", scenarioID, err)
	}

	restCfg, err := clientcmd.RESTConfigFromKubeConfig(kubeconfigBytes)
	if err != nil {
		return fmt.Errorf("build vcluster rest config: %w", err)
	}

	clientset, err := kubernetes.NewForConfig(restCfg)
	if err != nil {
		return fmt.Errorf("build vcluster clientset: %w", err)
	}

	ns := deploy.Namespace
	if ns == "" {
		ns = "default"
	}

	_, err = clientset.AppsV1().Deployments(ns).Create(ctx, &deploy, metav1.CreateOptions{})
	if err != nil && !apierrors.IsAlreadyExists(err) {
		return fmt.Errorf("create scenario deployment %s/%s: %w", ns, deploy.Name, err)
	}
	return nil
}
