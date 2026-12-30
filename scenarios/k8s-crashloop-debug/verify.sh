#!/bin/sh
set -eu
READY=$(kubectl get deploy web-app -n default -o jsonpath='{.status.availableReplicas}' 2>/dev/null || echo "0")
MODE=$(kubectl get deploy web-app -n default -o jsonpath='{.spec.template.spec.containers[0].env[?(@.name=="APP_MODE")].value}' 2>/dev/null || echo "")
if [ "$READY" -ge 1 ] 2>/dev/null && [ "$MODE" = "production" ]; then
  echo "PASS: web-app is running with APP_MODE=production"
  exit 0
fi
echo "FAIL: availableReplicas=$READY APP_MODE=$MODE (expected >=1 and production)" >&2
exit 1
