#!/bin/sh
set -eu
READY=$(kubectl get deploy web-app -n default -o jsonpath='{.status.availableReplicas}' 2>/dev/null || echo "0")
MODE=$(kubectl get deploy web-app -n default -o jsonpath='{.spec.template.spec.containers[0].env[?(@.name=="APP_MODE")].value}' 2>/dev/null || echo "")
[ "${READY:-0}" -ge 1 ] && [ "$MODE" = "production" ]
