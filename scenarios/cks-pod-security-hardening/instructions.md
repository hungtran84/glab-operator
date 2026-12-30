# Enforce Restricted Pod Security Standards and Harden a Deployment

**Exam:** CKS | **Domain:** Pod Security & Hardening | **Cluster:** 1 node (`controlplane`)

## Tasks
1. Label namespace `secure-app` with `pod-security.kubernetes.io/enforce=restricted`.
2. Harden Deployment `api-server` in namespace `secure-app` so its pod and container `api` satisfy the restricted profile:
   - `runAsNonRoot: true` and `runAsUser: 1000`
   - `seccompProfile.type: RuntimeDefault`
   - `allowPrivilegeEscalation: false`
   - `readOnlyRootFilesystem: true`
   - `capabilities.drop: ["ALL"]`
3. Verify the hardened pod is `Running` and `Ready`.
