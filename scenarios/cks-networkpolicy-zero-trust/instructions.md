# Implement Zero-Trust Ingress with NetworkPolicies

**Exam:** CKS | **Domain:** NetworkPolicy | **Cluster:** 1 node (`controlplane`)

## Tasks
In namespace `payments`:
1. Create a NetworkPolicy named `default-deny-ingress` that selects all pods (`podSelector: {}`) and denies all ingress traffic (`policyTypes: ["Ingress"]`).
2. Create a NetworkPolicy named `allow-frontend-to-db` that selects pods with label `app=db` and allows ingress ONLY from pods with label `app=frontend` on TCP port `5432`.
