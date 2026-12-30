# Pin Workload Images to Immutable Digests and Remove Untrusted Deployments

**Exam:** CKS | **Domain:** Supply Chain Security | **Cluster:** 1 node (`controlplane`)

## Tasks
1. In namespace `supply-chain`, update Deployment `checkout` to use the verified immutable digest:
   ```
   busybox@sha256:73aaf090f3d85aa34ee199857f03fa3a95c8ede2ffd4cc2cdb5b94e566b11662
   ```
2. Delete the unapproved `legacy-tool` Deployment in namespace `supply-chain`.
3. Verify `checkout` is `Running` and `Ready`.
