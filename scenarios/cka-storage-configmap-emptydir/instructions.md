# Mount a ConfigMap and Share an emptyDir Volume with a Sidecar

**Exam:** CKA | **Domain:** Storage | **Cluster:** 1 node (`controlplane`)

## Tasks
1. In namespace `storage-lab`, create ConfigMap `app-config` with keys:
   - `APP_ENV=staging`
   - `LOG_DIR=/var/log/app`
2. Update Deployment `log-processor` in `storage-lab`:
   - Mount ConfigMap `app-config` read-only at `/etc/app` in the `writer` container.
   - Add an `emptyDir` volume named `shared-logs`, mounted at `/var/log/app` in `writer`.
   - Add a second container named `reader` using image `busybox:1.36` (`command: ["/bin/sh", "-c", "exec sleep infinity"]`) with non-root `securityContext` that mounts `shared-logs` read-only at `/logs`.
3. Verify the pod is `2/2 Running`.
