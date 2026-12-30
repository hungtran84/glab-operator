# Schedule Workloads with Taints, Tolerations & Node Selector

**Exam:** CKA | **Domain:** Workloads & Scheduling | **Cluster:** 2 nodes (`controlplane`, `node01`)

## Scenario
The `ml-worker` Deployment in namespace `scheduling` is stuck `Pending`. Worker `node01` has taint `workload=gpu:NoSchedule` and does not yet have the required `disk=ssd` label.

## Tasks
1. Inspect the nodes, their labels/taints, and why `ml-worker` is `Pending`.
2. Label `node01` with `disk=ssd`.
3. Update Deployment `ml-worker` in namespace `scheduling` to add a toleration for `workload=gpu:NoSchedule`.
4. Confirm the `ml-worker` pod is `Running` and scheduled on `node01`.

## Useful Commands
```bash
kubectl get nodes --show-labels
kubectl describe node node01
kubectl -n scheduling describe pod -l app=ml-worker
kubectl label node node01 disk=ssd
```
