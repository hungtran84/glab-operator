# Troubleshoot Pods Blocked by a Namespace ResourceQuota

**Exam:** CKA | **Domain:** Troubleshooting | **Cluster:** 1 node (`controlplane`)

## Tasks
1. Inspect Deployment `ledger`, its ReplicaSet events, and `ResourceQuota/finance-quota` in namespace `finance`.
2. Keep `finance-quota` intact (do not delete or raise it).
3. Adjust `ledger` container requests/limits so both replicas fit comfortably inside the quota (for example: requests `50m` CPU / `64Mi` memory, limits `150m` CPU / `128Mi` memory).
4. Verify both `ledger` pods are `Running` and `Ready`.
