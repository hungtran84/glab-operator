# glab-operator

Kubernetes operator (controller-runtime) for `LabSession` (`lab.glab.io/v1alpha1`) ephemeral vCluster lab sessions on GKE Autopilot.

- Creates an isolated per-session namespace with `ResourceQuota`, `LimitRange`, and default-deny `NetworkPolicy`.
- Deploys a minimal vCluster (`v0.31.0`, Kubernetes `v1.34.0`, embedded SQLite, `emptyDir`, no PVC).
- Seeds the scenario workload inside the vCluster and launches a non-root `lab-shell` pod with `kubectl`.
- Cleans up namespaces via finalizer on TTL (default 2h), idle timeout (30m), or explicit deletion.
