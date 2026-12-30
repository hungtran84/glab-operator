# Enforce Least-Privilege RBAC and Disable Default Token Automount

**Exam:** CKS | **Domain:** Cluster Setup & RBAC | **Cluster:** 1 node (`controlplane`)

## Tasks
1. Inspect `Role/ci-role` and `RoleBinding/ci-role-binding` in namespace `audit-team`.
2. Tighten `Role/ci-role` so `ci-viewer` can ONLY `get`, `list`, `watch` on `pods` and `pods/log` (in core API group `""`). It must NOT be able to read `secrets` or delete `pods`.
3. Patch the `default` ServiceAccount in namespace `audit-team` to set `automountServiceAccountToken: false`.
4. Test your changes with `kubectl auth can-i --as=system:serviceaccount:audit-team:ci-viewer ...`.
