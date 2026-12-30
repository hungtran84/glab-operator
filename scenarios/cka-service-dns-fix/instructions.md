# Fix a Misconfigured Service Selector and TargetPort

**Exam:** CKA | **Domain:** Services & Networking | **Cluster:** 1 node (`controlplane`)

## Scenario
Clients cannot reach `catalog-svc` in namespace `shop`. The backend `catalog-api` listens on port `8080`, but the Service has no active endpoints.

## Tasks
1. Inspect the pod labels on `catalog-api` and the current `catalog-svc` Service and Endpoints.
2. Fix `catalog-svc` so its selector matches `catalog-api` and it maps Service port `80` to `targetPort: 8080`.
3. Verify that `kubectl -n shop get endpoints catalog-svc` shows a ready endpoint on port `8080`.
