# Isolate Sensitive Workloads onto a Dedicated Hardened Node

**Exam:** CKS | **Domain:** Cluster Hardening | **Cluster:** 2 nodes (`controlplane`, `node01`)

## Tasks
1. Taint `node01` with `security=high:NoSchedule`.
2. Label `node01` with `security-zone=restricted`.
3. Update Deployment `vault-proxy` in namespace `sec-isolation`:
   - Add `nodeSelector: { security-zone: restricted }`.
   - Add a toleration for `security=high:NoSchedule`.
   - Set `runAsNonRoot: true` and `runAsUser: 1000`.
4. Verify `vault-proxy` is `Running` on `node01` and `public-web` is `Running` on `controlplane`.
