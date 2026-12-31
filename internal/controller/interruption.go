package controller

import (
	"context"
	"sort"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/log"

	labv1alpha1 "github.com/hungtran84/glab-operator/api/v1alpha1"
	"github.com/hungtran84/glab-operator/internal/telemetry"
)

// readyCheckInterval is how often a Ready session is re-checked for a lost environment.
const readyCheckInterval = 10 * time.Second

// recordReadyPods stores the UIDs of the Pods in the lab namespace once the
// session is Ready. Pods created later are added on the next checks only if
// they are new; the recorded set is the baseline for interruption detection.
func (r *LabSessionReconciler) recordReadyPods(ctx context.Context, session *labv1alpha1.LabSession, labNS string) error {
	if session.Annotations[labv1alpha1.ReadyPodsAnnotation] != "" {
		return nil
	}
	uids, err := r.livePodUIDs(ctx, labNS)
	if err != nil {
		return err
	}
	if len(uids) == 0 {
		return nil
	}
	before := session.DeepCopy()
	if session.Annotations == nil {
		session.Annotations = map[string]string{}
	}
	session.Annotations[labv1alpha1.ReadyPodsAnnotation] = strings.Join(uids, ",")
	return r.Patch(ctx, session, client.MergeFrom(before))
}

func (r *LabSessionReconciler) livePodUIDs(ctx context.Context, labNS string) ([]string, error) {
	var pods corev1.PodList
	if err := r.List(ctx, &pods, client.InNamespace(labNS)); err != nil {
		return nil, err
	}
	uids := make([]string, 0, len(pods.Items))
	for i := range pods.Items {
		p := &pods.Items[i]
		if p.DeletionTimestamp != nil {
			continue
		}
		if p.Status.Phase == corev1.PodFailed || p.Status.Phase == corev1.PodSucceeded {
			continue
		}
		uids = append(uids, string(p.UID))
	}
	sort.Strings(uids)
	return uids, nil
}

// environmentLost reports whether any Pod recorded when the session became
// Ready is gone, terminating, or finished. A Spot preemption deletes or fails
// the Pods on that node, and a controller that recreates them gives them new UIDs.
func (r *LabSessionReconciler) environmentLost(ctx context.Context, session *labv1alpha1.LabSession, labNS string) (bool, error) {
	recorded := session.Annotations[labv1alpha1.ReadyPodsAnnotation]
	if recorded == "" {
		return false, nil
	}
	live, err := r.livePodUIDs(ctx, labNS)
	if err != nil {
		return false, err
	}
	alive := map[string]bool{}
	for _, uid := range live {
		alive[uid] = true
	}
	for _, uid := range strings.Split(recorded, ",") {
		if uid != "" && !alive[uid] {
			return true, nil
		}
	}
	return false, nil
}

// markInterrupted sets the user-visible Interrupted status and leaves the
// remaining lab objects in place until the session is deleted.
func (r *LabSessionReconciler) markInterrupted(ctx context.Context, session *labv1alpha1.LabSession) error {
	log.FromContext(ctx).Info("lab environment lost", "session", session.Name)
	session.Status.Phase = labv1alpha1.PhaseInterrupted
	telemetry.RecordLabInterrupted(ctx, session.Spec.Scenario, session.Name, "environment_interrupted")
	session.Status.Message = labv1alpha1.InterruptedMessage
	for i := range session.Status.Environments {
		session.Status.Environments[i].Ready = false
	}
	return r.Status().Update(ctx, session)
}
