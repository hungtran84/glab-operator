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
)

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
