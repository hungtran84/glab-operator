# Debug a CrashLoopBackOff Pod

**Exam:** CKA | **Domain:** Troubleshooting | **Cluster:** 1 node (`controlplane`)

## Scenario
The Deployment `web-app` in the `default` namespace is failing to stay running.

## Tasks
1. Inspect the pods and logs in the `default` namespace to identify why `web-app` is crashing.
2. Update the `web-app` Deployment so the `APP_MODE` environment variable is set to `production`.
3. Verify that the pod is `Running` and `Ready`.

## Useful Commands
```bash
kubectl get pods
kubectl logs -l app=web-app
kubectl set env deploy/web-app APP_MODE=production
kubectl rollout status deploy/web-app
```
