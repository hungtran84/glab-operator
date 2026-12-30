#!/bin/sh
set -eu
kubectl get ns secure-app -o jsonpath='{.metadata.labels.pod-security\.kubernetes\.io/enforce}' | grep -qx restricted
