package v1alpha1

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// LabSessionPhase represents the lifecycle phase of a LabSession.
type LabSessionPhase string

const (
	PhasePending      LabSessionPhase = "Pending"
	PhaseProvisioning LabSessionPhase = "Provisioning"
	PhaseReady        LabSessionPhase = "Ready"
	PhaseExpired      LabSessionPhase = "Expired"
	PhaseFailed       LabSessionPhase = "Failed"
	PhaseDeleting     LabSessionPhase = "Deleting"
	// PhaseInterrupted means a Ready environment was lost, for example
	// because its Spot node was preempted. The user can start the lab again.
	PhaseInterrupted LabSessionPhase = "Interrupted"
)

// InterruptedMessage is shown to the user when a Ready lab environment is lost.
const InterruptedMessage = "Your lab environment was interrupted. Please start it again."

// ReadyPodsAnnotation stores the UIDs of the lab Pods observed when the
// session became Ready, so a later disappearance or replacement is detected.
const ReadyPodsAnnotation = "lab.glab.io/ready-pod-uids"

// LabSessionSpec defines the desired state of LabSession.
type LabSessionSpec struct {
	// User identifies the owner of this lab session (e.g. OIDC sub/email or dev-user).
	User string `json:"user"`

	// Scenario is the scenario identifier to seed inside the vCluster (e.g. k8s-crashloop-debug).
	Scenario string `json:"scenario"`

	// TTLSeconds is the maximum session lifetime in seconds. Defaults to 7200 (2h).
	TTLSeconds int32 `json:"ttlSeconds,omitempty"`

	// IdleTimeoutSeconds is the idle expiry window in seconds. Defaults to 1800 (30m).
	IdleTimeoutSeconds int32 `json:"idleTimeoutSeconds,omitempty"`

	// Environments optionally lists the environments of this session.
	// When empty, the environments come from the scenario; a scenario
	// without environments is one kubernetes environment.
	Environments []LabEnvironment `json:"environments,omitempty"`
}

// LabEnvironment describes one environment of a lab session.
type LabEnvironment struct {
	// Name identifies the environment inside the session. Defaults to the type.
	Name string `json:"name,omitempty"`
	// Type is kubernetes, linux-container, database or linux-vm.
	Type string `json:"type"`
	// Image optionally overrides the default image of the environment type.
	Image string `json:"image,omitempty"`
}

// LabSessionStatus defines the observed state of LabSession.
type LabSessionStatus struct {
	Phase               LabSessionPhase `json:"phase,omitempty"`
	Namespace           string          `json:"namespace,omitempty"`
	VClusterName        string          `json:"vclusterName,omitempty"`
	ShellPodName        string          `json:"shellPodName,omitempty"`
	KubeconfigSecretRef string          `json:"kubeconfigSecretRef,omitempty"`
	ExpiresAt           *metav1.Time    `json:"expiresAt,omitempty"`
	LastActivityAt      *metav1.Time    `json:"lastActivityAt,omitempty"`
	ScenarioSeeded      bool            `json:"scenarioSeeded,omitempty"`
	Message             string          `json:"message,omitempty"`
	// Environments lists the provisioned environments and their terminal targets.
	Environments []EnvironmentStatus `json:"environments,omitempty"`
}

// EnvironmentStatus is the observed state of one environment.
type EnvironmentStatus struct {
	Name      string   `json:"name"`
	Type      string   `json:"type"`
	PodName   string   `json:"podName,omitempty"`
	Container string   `json:"container,omitempty"`
	Command   []string `json:"command,omitempty"`
	Ready     bool     `json:"ready,omitempty"`
}

// LabSession is the Schema for the labsessions API.
type LabSession struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   LabSessionSpec   `json:"spec,omitempty"`
	Status LabSessionStatus `json:"status,omitempty"`
}

// LabSessionList contains a list of LabSession.
type LabSessionList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []LabSession `json:"items"`
}

func init() {
	SchemeBuilder.Register(&LabSession{}, &LabSessionList{})
}
