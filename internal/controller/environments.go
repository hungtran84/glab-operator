package controller

import (
	"context"
	"fmt"
	"path"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/yaml"

	labv1alpha1 "github.com/hungtran84/glab-operator/api/v1alpha1"
	"github.com/hungtran84/glab-operator/scenarios"
)

const (
	EnvKubernetes     = "kubernetes"
	EnvLinuxContainer = "linux-container"
	EnvDatabase       = "database"
	EnvLinuxVM        = "linux-vm"
)

type Environment struct {
	Name  string
	Type  string
	Image string
}

type scenarioEnvironments struct {
	Environments []struct {
		Name  string
		Type  string
		Image string
	}
}

func ScenarioEnvironments(scenarioID string) []Environment {
	raw, err := scenarios.ReadFile(path.Join(scenarioID, "scenario.yaml"))
	if err != nil {
		return nil
	}
	var se scenarioEnvironments
	if err := yaml.Unmarshal(raw, &se); err != nil {
		return nil
	}
	out := make([]Environment, 0, len(se.Environments))
	for _, e := range se.Environments {
		t := strings.TrimSpace(e.Type)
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

func IsLegacyKubernetes(envs []Environment) bool {
	if len(envs) == 0 {
		return true
	}
	return len(envs) == 1 && envs[0].Type == EnvKubernetes
}

type Provisioner interface {
	Type() string
	Provision(ctx context.Context, s *labv1alpha1.LabSession, ns string, env Environment) error
	Ready(ctx context.Context, s *labv1alpha1.LabSession, ns string, env Environment) (bool, string, error)
	TerminalTarget(ns string, env Environment) labv1alpha1.EnvironmentStatus
}

func provisionerFor(t string) (Provisioner, error) {
	switch t {
	case EnvKubernetes:
		return kubernetesProvisioner{}, nil
	case EnvLinuxContainer:
		return linuxContainerProvisioner{}, nil
	case EnvDatabase:
		return databaseProvisioner{}, nil
	case EnvLinuxVM:
		return linuxVMProvisioner{}, nil
	default:
		return nil, fmt.Errorf("unknown environment type %q", t)
	}
}

func envPodName(env Environment) string {
	name := strings.ToLower(env.Name)
	name = strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' {
			return r
		}
		return '-'
	}, name)
	return "env-" + strings.Trim(name, "-")
}

func scenarioFile(scenarioID, file string) (string, bool) {
	raw, err := scenarios.ReadFile(path.Join(scenarioID, file))
	if err != nil {
		return "", false
	}
	return string(raw), true
}

func envConfigMap(ns, scenarioID string, env Environment) *corev1.ConfigMap {
	data := map[string]string{}
	if s, ok := scenarioFile(scenarioID, path.Join("environments", env.Name, "setup.sh")); ok {
		data["setup.sh"] = s
	} else if s, ok := scenarioFile(scenarioID, "setup.sh"); ok {
		data["setup.sh"] = s
	}
	if s, ok := scenarioFile(scenarioID, path.Join("environments", env.Name, "seed.sql")); ok {
		data["seed.sql"] = s
	} else if s, ok := scenarioFile(scenarioID, "seed.sql"); ok {
		data["seed.sql"] = s
	}
	return &corev1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{Name: envPodName(env) + "-files", Namespace: ns},
		Data:       data,
	}
}

func envResources() corev1.ResourceRequirements {
	return corev1.ResourceRequirements{
		Requests: corev1.ResourceList{
			corev1.ResourceCPU:              resource.MustParse("50m"),
			corev1.ResourceMemory:           resource.MustParse("64Mi"),
			corev1.ResourceEphemeralStorage: resource.MustParse("64Mi"),
		},
		Limits: corev1.ResourceList{
			corev1.ResourceCPU:              resource.MustParse("500m"),
			corev1.ResourceMemory:           resource.MustParse("512Mi"),
			corev1.ResourceEphemeralStorage: resource.MustParse("512Mi"),
		},
	}
}

func emptyDirVolume(name string) corev1.Volume {
	return corev1.Volume{Name: name, VolumeSource: corev1.VolumeSource{EmptyDir: &corev1.EmptyDirVolumeSource{}}}
}

func podReadyByName(ctx context.Context, c client.Client, ns, name string) (bool, string, error) {
	var pod corev1.Pod
	if err := c.Get(ctx, client.ObjectKey{Namespace: ns, Name: name}, &pod); err != nil {
		return false, "Starting environment", client.IgnoreNotFound(err)
	}
	if isPodReady(&pod) {
		return true, "", nil
	}
	msg := "Starting environment"
	for _, cs := range pod.Status.ContainerStatuses {
		if cs.State.Waiting != nil && cs.State.Waiting.Reason != "" {
			msg = "Starting environment: " + cs.State.Waiting.Reason
		}
	}
	return false, msg, nil
}

var envClient client.Client

func createIfMissing(ctx context.Context, c client.Client, obj client.Object) error {
	existing := obj.DeepCopyObject().(client.Object)
	if err := c.Get(ctx, client.ObjectKeyFromObject(obj), existing); err == nil {
		return nil
	} else if !apierrors.IsNotFound(err) {
		return err
	}
	err := c.Create(ctx, obj)
	if err != nil && !apierrors.IsAlreadyExists(err) {
		return err
	}
	return nil
}

type linuxContainerProvisioner struct{}

func (linuxContainerProvisioner) Type() string { return EnvLinuxContainer }

func (linuxContainerProvisioner) Provision(ctx context.Context, s *labv1alpha1.LabSession, ns string, env Environment) error {
	if !activeConfig.LinuxContainerEnabled {
		return fmt.Errorf("environment type linux-container is disabled")
	}
	cm := envConfigMap(ns, s.Spec.Scenario, env)
	if err := createIfMissing(ctx, envClient, cm); err != nil {
		return err
	}
	image := env.Image
	if image == "" {
		image = activeConfig.LinuxContainerImage
	}
	runtimeClass := activeConfig.LinuxContainerRuntimeClass
	root := runtimeClass != ""
	uid := int64(1000)
	podSC := &corev1.PodSecurityContext{
		RunAsNonRoot:   boolPtr(!root),
		FSGroup:        int64Ptr(uid),
		SeccompProfile: &corev1.SeccompProfile{Type: corev1.SeccompProfileTypeRuntimeDefault},
	}
	if !root {
		podSC.RunAsUser = int64Ptr(uid)
		podSC.RunAsGroup = int64Ptr(uid)
	}
	mode := int32(0444)
	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name:      envPodName(env),
			Namespace: ns,
			Labels: map[string]string{
				"app":                     envPodName(env),
				"lab.glab.io/component":   "environment",
				"lab.glab.io/environment": env.Name,
				"lab.glab.io/env-type":    EnvLinuxContainer,
			},
		},
		Spec: corev1.PodSpec{
			Hostname:                     "ubuntu",
			AutomountServiceAccountToken: boolPtr(false),
			RestartPolicy:                corev1.RestartPolicyAlways,
			SecurityContext:              podSC,
			Volumes: []corev1.Volume{
				emptyDirVolume("home"),
				emptyDirVolume("tmp"),
				{
					Name: "files",
					VolumeSource: corev1.VolumeSource{ConfigMap: &corev1.ConfigMapVolumeSource{
						LocalObjectReference: corev1.LocalObjectReference{Name: cm.Name},
						DefaultMode:          &mode,
						Optional:             boolPtr(true),
					}},
				},
			},
			Containers: []corev1.Container{{
				Name:       "env",
				Image:      RewriteScenarioImage(image),
				Command:    []string{"/bin/bash", "-c", "if [ -f /lab/setup.sh ] && [ ! -f /home/student/.setup-done ]; then bash /lab/setup.sh && touch /home/student/.setup-done; fi; exec sleep infinity"},
				WorkingDir: "/home/student",
				Env: []corev1.EnvVar{
					{Name: "HOME", Value: "/home/student"},
					{Name: "USER", Value: "student"},
					{Name: "TERM", Value: "xterm-256color"},
				},
				VolumeMounts: []corev1.VolumeMount{
					{Name: "home", MountPath: "/home/student"},
					{Name: "tmp", MountPath: "/tmp"},
					{Name: "files", MountPath: "/lab", ReadOnly: true},
				},
				Resources: envResources(),
				SecurityContext: &corev1.SecurityContext{
					AllowPrivilegeEscalation: boolPtr(false),
					Capabilities:             &corev1.Capabilities{Drop: []corev1.Capability{"ALL"}},
				},
			}},
		},
	}
	applyPodPlacement(&pod.Spec)
	if runtimeClass != "" {
		rc := runtimeClass
		pod.Spec.RuntimeClassName = &rc
	}
	return createIfMissing(ctx, envClient, pod)
}

func (linuxContainerProvisioner) Ready(ctx context.Context, s *labv1alpha1.LabSession, ns string, env Environment) (bool, string, error) {
	return podReadyByName(ctx, envClient, ns, envPodName(env))
}

func (linuxContainerProvisioner) TerminalTarget(ns string, env Environment) labv1alpha1.EnvironmentStatus {
	return labv1alpha1.EnvironmentStatus{Name: env.Name, Type: env.Type, PodName: envPodName(env), Container: "env", Command: []string{"/bin/bash"}}
}

type databaseProvisioner struct{}

func (databaseProvisioner) Type() string { return EnvDatabase }

func (databaseProvisioner) Provision(ctx context.Context, s *labv1alpha1.LabSession, ns string, env Environment) error {
	if !activeConfig.DatabaseEnabled {
		return fmt.Errorf("environment type database is disabled")
	}
	cm := envConfigMap(ns, s.Spec.Scenario, env)
	if err := createIfMissing(ctx, envClient, cm); err != nil {
		return err
	}
	image := env.Image
	if image == "" {
		image = activeConfig.DatabaseImage
	}
	mode := int32(0444)
	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name:      envPodName(env),
			Namespace: ns,
			Labels: map[string]string{
				"app":                     envPodName(env),
				"lab.glab.io/component":   "environment",
				"lab.glab.io/environment": env.Name,
				"lab.glab.io/env-type":    EnvDatabase,
			},
		},
		Spec: corev1.PodSpec{
			Hostname:                     "database",
			AutomountServiceAccountToken: boolPtr(false),
			RestartPolicy:                corev1.RestartPolicyAlways,
			SecurityContext: &corev1.PodSecurityContext{
				RunAsNonRoot:   boolPtr(true),
				RunAsUser:      int64Ptr(999),
				RunAsGroup:     int64Ptr(999),
				FSGroup:        int64Ptr(999),
				SeccompProfile: &corev1.SeccompProfile{Type: corev1.SeccompProfileTypeRuntimeDefault},
			},
			Volumes: []corev1.Volume{
				emptyDirVolume("data"),
				emptyDirVolume("run"),
				emptyDirVolume("tmp"),
				{
					Name: "seed",
					VolumeSource: corev1.VolumeSource{ConfigMap: &corev1.ConfigMapVolumeSource{
						LocalObjectReference: corev1.LocalObjectReference{Name: cm.Name},
						DefaultMode:          &mode,
						Optional:             boolPtr(true),
					}},
				},
			},
			Containers: []corev1.Container{{
				Name:  "env",
				Image: RewriteScenarioImage(image),
				Env: []corev1.EnvVar{
					{Name: "POSTGRES_PASSWORD", Value: "student"},
					{Name: "POSTGRES_USER", Value: "student"},
					{Name: "POSTGRES_DB", Value: "lab"},
					{Name: "PGDATA", Value: "/var/lib/postgresql/data/pgdata"},
					{Name: "HOME", Value: "/tmp"},
					{Name: "PGHOST", Value: "/var/run/postgresql"},
					{Name: "PGUSER", Value: "student"},
					{Name: "PGDATABASE", Value: "lab"},
				},
				VolumeMounts: []corev1.VolumeMount{
					{Name: "data", MountPath: "/var/lib/postgresql/data"},
					{Name: "run", MountPath: "/var/run/postgresql"},
					{Name: "tmp", MountPath: "/tmp"},
					{Name: "seed", MountPath: "/docker-entrypoint-initdb.d", ReadOnly: true},
				},
				Resources: envResources(),
				ReadinessProbe: &corev1.Probe{
					ProbeHandler: corev1.ProbeHandler{Exec: &corev1.ExecAction{Command: []string{"pg_isready", "-U", "student", "-d", "lab"}}},
					PeriodSeconds: 3,
				},
				SecurityContext: &corev1.SecurityContext{
					AllowPrivilegeEscalation: boolPtr(false),
					Capabilities:             &corev1.Capabilities{Drop: []corev1.Capability{"ALL"}},
				},
			}},
		},
	}
	applyPodPlacement(&pod.Spec)
	return createIfMissing(ctx, envClient, pod)
}

func (databaseProvisioner) Ready(ctx context.Context, s *labv1alpha1.LabSession, ns string, env Environment) (bool, string, error) {
	return podReadyByName(ctx, envClient, ns, envPodName(env))
}

func (databaseProvisioner) TerminalTarget(ns string, env Environment) labv1alpha1.EnvironmentStatus {
	return labv1alpha1.EnvironmentStatus{Name: env.Name, Type: env.Type, PodName: envPodName(env), Container: "env", Command: []string{"psql"}}
}

type kubernetesProvisioner struct{}

func (kubernetesProvisioner) Type() string { return EnvKubernetes }

func (kubernetesProvisioner) Provision(ctx context.Context, s *labv1alpha1.LabSession, ns string, env Environment) error {
	return fmt.Errorf("combining a kubernetes environment with other environment types is not supported yet")
}

func (kubernetesProvisioner) Ready(ctx context.Context, s *labv1alpha1.LabSession, ns string, env Environment) (bool, string, error) {
	return false, "not supported", nil
}

func (kubernetesProvisioner) TerminalTarget(ns string, env Environment) labv1alpha1.EnvironmentStatus {
	return labv1alpha1.EnvironmentStatus{Name: env.Name, Type: env.Type, PodName: ShellPodName, Container: "shell", Command: []string{"/bin/sh"}}
}

type linuxVMProvisioner struct{}

func (linuxVMProvisioner) Type() string { return EnvLinuxVM }

func (linuxVMProvisioner) Provision(ctx context.Context, s *labv1alpha1.LabSession, ns string, env Environment) error {
	return fmt.Errorf("environment type linux-vm is not enabled")
}

func (linuxVMProvisioner) Ready(ctx context.Context, s *labv1alpha1.LabSession, ns string, env Environment) (bool, string, error) {
	return false, "environment type linux-vm is not enabled", nil
}

func (linuxVMProvisioner) TerminalTarget(ns string, env Environment) labv1alpha1.EnvironmentStatus {
	return labv1alpha1.EnvironmentStatus{Name: env.Name, Type: env.Type}
}

func (r *LabSessionReconciler) reconcileEnvironments(ctx context.Context, session *labv1alpha1.LabSession, labNS string, envs []Environment) (ctrl.Result, error) {
	envClient = r.Client
	objects := []client.Object{
		labNamespace(labNS, session.Name, session.Spec.User, session.Spec.Scenario),
		labResourceQuota(labNS),
		labLimitRange(labNS),
	}
	if activeConfig.NetworkPolicyEnabled {
		objects = append(objects, labNetworkPolicy(labNS))
	}
	for _, obj := range objects {
		if err := r.ensureExists(ctx, obj); err != nil {
			return r.failEnvironment(ctx, session, "Failed to provision lab environment", err)
		}
	}
	statuses := make([]labv1alpha1.EnvironmentStatus, 0, len(envs))
	allReady := true
	message := "Starting lab environment"
	for _, env := range envs {
		p, err := provisionerFor(env.Type)
		if err == nil {
			err = p.Provision(ctx, session, labNS, env)
		}
		if err != nil {
			return r.failEnvironment(ctx, session, err.Error(), err)
		}
		ready, msg, err := p.Ready(ctx, session, labNS, env)
		if err != nil {
			return ctrl.Result{}, err
		}
		st := p.TerminalTarget(labNS, env)
		st.Ready = ready
		statuses = append(statuses, st)
		if !ready {
			allReady = false
			if msg != "" {
				message = msg
			}
		}
	}
	session.Status.Environments = statuses
	if len(statuses) > 0 {
		session.Status.ShellPodName = statuses[0].PodName
	}
	if allReady {
		session.Status.Phase = labv1alpha1.PhaseReady
		session.Status.Message = "Lab environment ready"
		session.Status.ScenarioSeeded = true
	} else {
		session.Status.Phase = labv1alpha1.PhaseProvisioning
		session.Status.Message = message
	}
	if err := r.Status().Update(ctx, session); err != nil {
		return ctrl.Result{}, err
	}
	if !allReady {
		return ctrl.Result{RequeueAfter: 5 * time.Second}, nil
	}
	return ctrl.Result{RequeueAfter: 30 * time.Second}, nil
}

func (r *LabSessionReconciler) failEnvironment(ctx context.Context, session *labv1alpha1.LabSession, msg string, err error) (ctrl.Result, error) {
	log.FromContext(ctx).Error(err, "environment provisioning failed", "session", session.Name)
	session.Status.Phase = labv1alpha1.PhaseFailed
	session.Status.Message = msg
	_ = r.Status().Update(ctx, session)
	return ctrl.Result{RequeueAfter: 15 * time.Second}, nil
}
