# Revoke Over-Privileged cluster-admin Binding and Scope to Namespace

**Exam:** CKS | **Domain:** Cluster Setup & RBAC | **Cluster:** 1 node (`controlplane`)

## Tasks
1. Delete the overly permissive `ClusterRoleBinding/dev-cluster-admin`.
2. In namespace `dev-ops`, create Role `dev-pod-reader` allowing only `get` and `list` on `pods`.
3. Create RoleBinding `dev-pod-reader-binding` in `dev-ops` binding ServiceAccount `dev-bot` to Role `dev-pod-reader`.
4. Verify `dev-bot` can list pods in `dev-ops` but cannot list secrets cluster-wide.
