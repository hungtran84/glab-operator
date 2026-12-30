# Cordon and Drain a Worker Node for Maintenance

**Exam:** CKA | **Domain:** Cluster Architecture | **Cluster:** 3 nodes (`controlplane`, `node01`, `node02`)

## Scenario
Worker `node01` requires maintenance. The `payments-api` Deployment (2 replicas) in namespace `maintenance` currently runs across `node01` and `node02`.

## Tasks
1. Verify which nodes `payments-api` pods are currently running on.
2. Mark `node01` as unschedulable (`cordon`) and evict its workloads (`drain`).
3. Verify that `node01` is `SchedulingDisabled`, `node02` remains schedulable, and both `payments-api` replicas are `Running` on `node02`.

## Useful Commands
```bash
kubectl get nodes
kubectl -n maintenance get pods -o wide
kubectl drain node01 --ignore-daemonsets --delete-emptydir-data
```
