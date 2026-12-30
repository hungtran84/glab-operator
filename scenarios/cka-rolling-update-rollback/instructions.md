# Repair a Failed Deployment Image Rollout and Scale Up

**Exam:** CKA | **Domain:** Workloads & Scheduling | **Cluster:** 1 node (`controlplane`)

## Tasks
1. Inspect Deployment `portal` and its pods in namespace `releases`.
2. Update container `portal` to use image `busybox:1.36`.
3. Scale Deployment `portal` to `2` replicas and wait for both pods to become `Running` and `Ready`.
