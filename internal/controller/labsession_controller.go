package controller

import (
	"context"
	"strings"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	"sigs.k8s.io/controller-runtime/pkg/log"

	labv1alpha1 "github.com/hungtran84/glab-operator/api/v1alpha1"
	"github.com/hungtran84/glab-operator/internal/telemetry"
	"go.opentelemetry.io/otel/attribute"
)

const (
	FinalizerName          = "lab.glab.io/cleanup"
	DefaultTTLSeconds      = int32(7200)
	DefaultIdleTimeoutSecs = int32(1800)
)

// LabSessionReconciler reconciles a LabSession object.
type LabSessionReconciler struct {
	client.Client
	Scheme *runtime.Scheme
	// SeedFunc allows overriding vCluster scenario seeding in unit tests.
	SeedFunc func(ctx context.Context, kubeconfig []byte, scenario string) error
}

// Reconcile drives a LabSession through Provisioning -> Ready -> Expired/Deleting.
func (r *LabSessionReconciler) Reconcile(ctx context.Context, req ctrl.Request) (res ctrl.Result, retErr error) {
	ctx, span := telemetry.Tracer().Start(ctx, "LabSession.Reconcile")
	span.SetAttributes(attribute.String("labsession", req.Name))
	defer func() {
		result := "ok"
		if retErr != nil {
			result = "error"
		}
		telemetry.RecordReconcile(ctx, "", result)
		span.End()
	}()
	logger := log.FromContext(ctx)

	var session labv1alpha1.LabSession
	if err := r.Get(ctx, req.NamespacedName, &session); err != nil {
		if apierrors.IsNotFound(err) {
			return ctrl.Result{}, nil
		}
		return ctrl.Result{}, err
	}

	labNS := sessionNamespaceName(session.Name)

	// Handle deletion via finalizer: remove the per-session namespace first.
	if !session.DeletionTimestamp.IsZero() {
		if controllerutil.ContainsFinalizer(&session, FinalizerName) {
			logger.Info("cleaning up lab session namespace", "session", session.Name, "namespace", labNS)
			var ns corev1.Namespace
			err := r.Get(ctx, types.NamespacedName{Name: labNS}, &ns)
			if err == nil {
				if ns.DeletionTimestamp.IsZero() {
					if delErr := r.Delete(ctx, &ns); delErr != nil && !apierrors.IsNotFound(delErr) {
						return ctrl.Result{}, delErr
					}
				}
				return ctrl.Result{RequeueAfter: 5 * time.Second}, nil
			}
			if !apierrors.IsNotFound(err) {
				return ctrl.Result{}, err
			}

			crb := &rbacv1.ClusterRoleBinding{ObjectMeta: metav1.ObjectMeta{Name: vclusterNodeReaderBindingName(labNS)}}
			_ = r.Delete(ctx, crb)

			controllerutil.RemoveFinalizer(&session, FinalizerName)
			if err := r.Update(ctx, &session); err != nil {
				return ctrl.Result{}, err
			}
		}
		return ctrl.Result{}, nil
	}

	// Ensure finalizer is attached before creating any host resources.
	if !controllerutil.ContainsFinalizer(&session, FinalizerName) {
		controllerutil.AddFinalizer(&session, FinalizerName)
		if err := r.Update(ctx, &session); err != nil {
			return ctrl.Result{}, err
		}
		return ctrl.Result{Requeue: true}, nil
	}

	now := time.Now().UTC()
	ttl := session.Spec.TTLSeconds
	if ttl <= 0 {
		ttl = DefaultTTLSeconds
	}
	idleSecs := session.Spec.IdleTimeoutSeconds
	if idleSecs <= 0 {
		idleSecs = DefaultIdleTimeoutSecs
	}

	// Initialize status timestamps and namespace on first reconcile.
	statusChanged := false
	if session.Status.Namespace == "" {
		session.Status.Namespace = labNS
		session.Status.VClusterName = VClusterName
		session.Status.ShellPodName = ShellPodName
		session.Status.KubeconfigSecretRef = KubeconfigSecret
		statusChanged = true
	}
	if session.Status.ExpiresAt == nil {
		exp := metav1.NewTime(session.CreationTimestamp.Time.Add(time.Duration(ttl) * time.Second))
		if session.CreationTimestamp.IsZero() {
			exp = metav1.NewTime(now.Add(time.Duration(ttl) * time.Second))
		}
		session.Status.ExpiresAt = &exp
		statusChanged = true
	}
	if session.Status.LastActivityAt == nil {
		act := metav1.NewTime(now)
		session.Status.LastActivityAt = &act
		statusChanged = true
	}
	if session.Status.Phase == "" || session.Status.Phase == labv1alpha1.PhasePending {
		session.Status.Phase = labv1alpha1.PhaseProvisioning
		session.Status.Message = "Preparing your lab environment"
		statusChanged = true
	}
	if statusChanged {
		if err := r.Status().Update(ctx, &session); err != nil {
			return ctrl.Result{}, err
		}
	}

	// Enforce TTL and idle timeout.
	idleDeadline := session.Status.LastActivityAt.Time.Add(time.Duration(idleSecs) * time.Second)
	if now.After(session.Status.ExpiresAt.Time) || now.After(idleDeadline) {
		reason := "Lab session TTL expired"
		if now.After(idleDeadline) && !now.After(session.Status.ExpiresAt.Time) {
			reason = "Lab session idle timeout reached"
		}
		logger.Info("expiring lab session", "session", session.Name, "reason", reason)
		session.Status.Phase = labv1alpha1.PhaseExpired
		session.Status.Message = reason
		_ = r.Status().Update(ctx, &session)
		if err := r.Delete(ctx, &session); err != nil && !apierrors.IsNotFound(err) {
			return ctrl.Result{}, err
		}
		return ctrl.Result{}, nil
	}

	// A Ready environment whose Pods disappeared (for example a preempted
	// Spot node) is marked Interrupted and is not recreated.
	if session.Status.Phase == labv1alpha1.PhaseInterrupted {
		return ctrl.Result{RequeueAfter: 30 * time.Second}, nil
	}
	if session.Status.Phase == labv1alpha1.PhaseReady {
		lost, err := r.environmentLost(ctx, &session, labNS)
		if err != nil {
			return ctrl.Result{}, err
		}
		if lost {
			if err := r.markInterrupted(ctx, &session); err != nil {
				return ctrl.Result{}, err
			}
			return ctrl.Result{}, nil
		}
		if err := r.recordReadyPods(ctx, &session, labNS); err != nil {
			return ctrl.Result{}, err
		}
	}

	// Multi-environment scenarios (linux-container, database, linux-vm).
	// A scenario without environments keeps the original kubernetes path.
	envs := sessionEnvironments(&session)
	if !IsLegacyKubernetes(envs) {
		res, err := r.reconcileEnvironments(ctx, &session, labNS, envs)
		if err == nil && session.Status.Phase == labv1alpha1.PhaseReady {
			if rerr := r.recordReadyPods(ctx, &session, labNS); rerr != nil {
				return ctrl.Result{}, rerr
			}
			if res.RequeueAfter == 0 || res.RequeueAfter > readyCheckInterval {
				res.RequeueAfter = readyCheckInterval
			}
		}
		return res, err
	}

	// Ensure namespace, quota, limitrange, networkpolicy, and vCluster resources.
	if err := r.ensureLabResources(ctx, &session, labNS); err != nil {
		logger.Error(err, "failed to ensure lab resources", "session", session.Name)
		session.Status.Phase = labv1alpha1.PhaseFailed
		session.Status.Message = "Failed to provision lab environment"
		_ = r.Status().Update(ctx, &session)
		return ctrl.Result{RequeueAfter: 10 * time.Second}, nil
	}

	// Check vCluster StatefulSet readiness.
	var sts appsv1.StatefulSet
	if err := r.Get(ctx, types.NamespacedName{Namespace: labNS, Name: VClusterName}, &sts); err != nil {
		return ctrl.Result{RequeueAfter: 5 * time.Second}, nil
	}
	if sts.Status.ReadyReplicas < 1 {
		return ctrl.Result{RequeueAfter: 5 * time.Second}, nil
	}

	// Wait for vCluster to export kubeconfig Secret.
	var kubeSecret corev1.Secret
	if err := r.Get(ctx, types.NamespacedName{Namespace: labNS, Name: KubeconfigSecret}, &kubeSecret); err != nil {
		if apierrors.IsNotFound(err) {
			return ctrl.Result{RequeueAfter: 5 * time.Second}, nil
		}
		return ctrl.Result{}, err
	}
	kubeconfigBytes := kubeSecret.Data["config"]
	if len(kubeconfigBytes) == 0 {
		return ctrl.Result{RequeueAfter: 5 * time.Second}, nil
	}

	// Seed scenario workload once inside the vCluster.
	if !session.Status.ScenarioSeeded {
		seedFn := r.SeedFunc
		if seedFn == nil {
			seedFn = SeedScenario
		}
		if err := seedFn(ctx, kubeconfigBytes, session.Spec.Scenario); err != nil {
			logger.Error(err, "scenario seeding retry", "session", session.Name, "scenario", session.Spec.Scenario)
			session.Status.Message = "Initializing lab environment"
			_ = r.Status().Update(ctx, &session)
			return ctrl.Result{RequeueAfter: 5 * time.Second}, nil
		}
		session.Status.ScenarioSeeded = true
		session.Status.Message = "Starting interactive terminal"
		if err := r.Status().Update(ctx, &session); err != nil {
			return ctrl.Result{}, err
		}
	}

	// Ensure sanitized student kubeconfig Secret exists before launching shell pod.
	sanitizedSecret, err := sanitizedKubeconfigSecret(labNS, kubeconfigBytes)
	if err != nil {
		logger.Error(err, "failed to sanitize kubeconfig", "session", session.Name)
		return ctrl.Result{RequeueAfter: 5 * time.Second}, nil
	}
	if err := r.ensureExists(ctx, sanitizedSecret); err != nil {
		return ctrl.Result{}, err
	}

	// Ensure lab-shell pod exists and is Ready.
	if err := r.ensureExists(ctx, labShellPod(labNS)); err != nil {
		return ctrl.Result{}, err
	}
	var shellPod corev1.Pod
	if err := r.Get(ctx, types.NamespacedName{Namespace: labNS, Name: ShellPodName}, &shellPod); err != nil {
		return ctrl.Result{RequeueAfter: 5 * time.Second}, nil
	}
	if !isPodReady(&shellPod) {
		return ctrl.Result{RequeueAfter: 5 * time.Second}, nil
	}

	// Mark Ready.
	if session.Status.Phase != labv1alpha1.PhaseReady {
		if session.Status.Phase != labv1alpha1.PhaseReady && !session.CreationTimestamp.IsZero() {
			telemetry.RecordLabReady(ctx, time.Since(session.CreationTimestamp.Time).Seconds(), session.Spec.Scenario, session.Name)
		}
		session.Status.Phase = labv1alpha1.PhaseReady
		session.Status.Message = "Lab environment ready"
		if err := r.Status().Update(ctx, &session); err != nil {
			return ctrl.Result{}, err
		}
	}

	// For multi-node virtual-scheduler labs, keep virtual nodes Ready and sync bound pod status.
	multiNode := IsMultiNodeScenario(session.Spec.Scenario)
	if multiNode && r.SeedFunc == nil {
		_ = SyncVirtualPodsAndNodes(ctx, kubeconfigBytes)
	}

	if session.Status.Phase == labv1alpha1.PhaseReady {
		if err := r.recordReadyPods(ctx, &session, labNS); err != nil {
			return ctrl.Result{}, err
		}
	}

	// Requeue before next TTL or idle deadline.
	nextCheck := time.Until(session.Status.ExpiresAt.Time)
	if untilIdle := time.Until(idleDeadline); untilIdle < nextCheck {
		nextCheck = untilIdle
	}
	if multiNode {
		if nextCheck > 3*time.Second {
			nextCheck = 3 * time.Second
		}
	} else if nextCheck > 30*time.Second {
		nextCheck = 30 * time.Second
	}
	if session.Status.Phase == labv1alpha1.PhaseReady && nextCheck > readyCheckInterval {
		nextCheck = readyCheckInterval
	}
	if nextCheck < 5*time.Second {
		nextCheck = 5 * time.Second
	}
	return ctrl.Result{RequeueAfter: nextCheck}, nil
}

func (r *LabSessionReconciler) ensureLabResources(ctx context.Context, session *labv1alpha1.LabSession, ns string) error {
	objects := []client.Object{
		labNamespace(ns, session.Name, session.Spec.User, session.Spec.Scenario),
		labResourceQuota(ns),
		labLimitRange(ns),
		vclusterServiceAccount(ns),
		vclusterWorkloadServiceAccount(ns),
		vclusterRole(ns),
		vclusterRoleBinding(ns),
		vclusterConfigSecret(ns, IsMultiNodeScenario(session.Spec.Scenario)),
		vclusterService(ns),
		controlPlaneService(ns),
		vclusterHeadlessService(ns),
		vclusterStatefulSet(ns),
	}
	if IsMultiNodeScenario(session.Spec.Scenario) {
		objects = append(objects, vclusterNodeReaderBinding(ns))
	}
	if activeConfig.NetworkPolicyEnabled {
		objects = append(objects, labNetworkPolicy(ns))
	}
	for _, obj := range objects {
		if err := r.ensureExists(ctx, obj); err != nil {
			return err
		}
	}
	return nil
}

func (r *LabSessionReconciler) ensureExists(ctx context.Context, obj client.Object) error {
	err := r.Create(ctx, obj)
	if err != nil && !apierrors.IsAlreadyExists(err) {
		return err
	}
	return nil
}

func isPodReady(pod *corev1.Pod) bool {
	if pod.Status.Phase != corev1.PodRunning {
		return false
	}
	for _, c := range pod.Status.Conditions {
		if c.Type == corev1.PodReady && c.Status == corev1.ConditionTrue {
			return true
		}
	}
	return false
}

func sessionNamespaceName(sessionName string) string {
	clean := strings.ToLower(sessionName)
	if strings.HasPrefix(clean, "lab-") {
		if len(clean) > 48 {
			return clean[:48]
		}
		return clean
	}
	name := "lab-" + clean
	if len(name) > 48 {
		return name[:48]
	}
	return name
}

// SetupWithManager sets up the controller with the Manager.
func (r *LabSessionReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&labv1alpha1.LabSession{}).
		Complete(r)
}

var (
	_ = rbacv1.Role{}
	_ = networkingv1.NetworkPolicy{}
)

// sessionEnvironments returns spec.environments when set, otherwise the
// environments declared by the scenario.
func sessionEnvironments(session *labv1alpha1.LabSession) []Environment {
	if len(session.Spec.Environments) == 0 {
		return ScenarioEnvironments(session.Spec.Scenario)
	}
	out := make([]Environment, 0, len(session.Spec.Environments))
	for _, e := range session.Spec.Environments {
		t := e.Type
		if t == "" {
			t = EnvKubernetes
		}
		name := e.Name
		if name == "" {
			name = t
		}
		out = append(out, Environment{Name: name, Type: t, Image: e.Image})
	}
	return out
}
