# Debug a CrashLoopBackOff Pod

A `web-app` Deployment in the `default` namespace is failing to start.

## Tasks
1. Check pod status:
   ```bash
   kubectl get pods
   ```
2. Inspect the failing pod logs:
   ```bash
   kubectl logs -l app=web-app
   ```
3. Fix the misconfigured environment variable on `deploy/web-app` so `APP_MODE=production`:
   ```bash
   kubectl set env deployment/web-app APP_MODE=production
   ```
4. Wait until the pod is `Running` and `1/1` Ready, then click **Check Solution**.
