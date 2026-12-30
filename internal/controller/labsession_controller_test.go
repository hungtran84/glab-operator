package controller

import (
	"context"
	"testing"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	labv1alpha1 "github.com/hungtran84/glab-operator/api/v1alpha1"
)

func TestReconcileLifecycle(t *testing.T) {
	scheme := runtime.NewScheme()
	if err := clientgoscheme.AddToScheme(scheme); err != nil {
		t.Fatalf("add k8s scheme: %v", err)
	}
	if err := labv1alpha1.AddToScheme(scheme); err != nil {
		t.Fatalf("add lab scheme: %v", err)
	}

	session := &labv1alpha1.LabSession{
		ObjectMeta: metav1.ObjectMeta{
			Name:              "lab-test123",
			Namespace:         "glab-platform",
			CreationTimestamp: metav1.NewTime(time.Now().UTC()),
		},
		Spec: labv1alpha1.LabSessionSpec{
			User:       "dev-user",
			Scenario:   "k8s-crashloop-debug",
			TTLSeconds: 3600,
		},
	}

	cl := fake.NewClientBuilder().
		WithScheme(scheme).
		WithStatusSubresource(&labv1alpha1.LabSession{}).
		WithObjects(session).
		Build()

	seeded := false
	reconciler := &LabSessionReconciler{
		Client: cl,
		Scheme: scheme,
		SeedFunc: func(ctx context.Context, kubeconfig []byte, scenario string) error {
			seeded = true
			return nil
		},
	}

	req := ctrl.Request{NamespacedName: types.NamespacedName{Namespace: "glab-platform", Name: "lab-test123"}}
	ctx := context.Background()

	// 1. First reconcile attaches finalizer.
	if _, err := reconciler.Reconcile(ctx, req); err != nil {
		t.Fatalf("reconcile 1: %v", err)
	}

	// 2. Second reconcile creates namespace, quota, netpol, vcluster StatefulSet.
	if _, err := reconciler.Reconcile(ctx, req); err != nil {
		t.Fatalf("reconcile 2: %v", err)
	}

	var ns corev1.Namespace
	if err := cl.Get(ctx, types.NamespacedName{Name: "lab-test123"}, &ns); err != nil {
		t.Fatalf("expected namespace lab-test123: %v", err)
	}
	var netpol networkingv1.NetworkPolicy
	if err := cl.Get(ctx, types.NamespacedName{Namespace: "lab-test123", Name: "lab-isolation"}, &netpol); err != nil {
		t.Fatalf("expected networkpolicy: %v", err)
	}

	// Simulate vCluster becoming Ready and exporting kubeconfig Secret.
	var sts appsv1.StatefulSet
	if err := cl.Get(ctx, types.NamespacedName{Namespace: "lab-test123", Name: VClusterName}, &sts); err != nil {
		t.Fatalf("expected vcluster statefulset: %v", err)
	}
	sts.Status.ReadyReplicas = 1
	if err := cl.Status().Update(ctx, &sts); err != nil {
		t.Fatalf("update sts status: %v", err)
	}
	if err := cl.Create(ctx, &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Namespace: "lab-test123", Name: KubeconfigSecret},
		Data:       map[string][]byte{"config": []byte("apiVersion: v1\nkind: Config\n")},
	}); err != nil {
		t.Fatalf("create kubeconfig secret: %v", err)
	}

	// 3. Reconcile seeds scenario and creates lab-shell pod.
	if _, err := reconciler.Reconcile(ctx, req); err != nil {
		t.Fatalf("reconcile 3: %v", err)
	}
	if !seeded {
		t.Fatal("expected scenario to be seeded")
	}

	var shellPod corev1.Pod
	if err := cl.Get(ctx, types.NamespacedName{Namespace: "lab-test123", Name: ShellPodName}, &shellPod); err != nil {
		t.Fatalf("expected lab-shell pod: %v", err)
	}
	shellPod.Status.Phase = corev1.PodRunning
	shellPod.Status.Conditions = []corev1.PodCondition{{Type: corev1.PodReady, Status: corev1.ConditionTrue}}
	if err := cl.Status().Update(ctx, &shellPod); err != nil {
		t.Fatalf("update shell pod status: %v", err)
	}

	// 4. Reconcile transitions LabSession to Ready.
	if _, err := reconciler.Reconcile(ctx, req); err != nil {
		t.Fatalf("reconcile 4: %v", err)
	}
	var updated labv1alpha1.LabSession
	if err := cl.Get(ctx, req.NamespacedName, &updated); err != nil {
		t.Fatalf("get updated session: %v", err)
	}
	if updated.Status.Phase != labv1alpha1.PhaseReady {
		t.Fatalf("expected phase Ready, got %s", updated.Status.Phase)
	}
}
