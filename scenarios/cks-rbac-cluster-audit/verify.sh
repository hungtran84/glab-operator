#!/bin/sh
set -eu
! kubectl get clusterrolebinding dev-cluster-admin >/dev/null 2>&1
kubectl auth can-i list pods -n dev-ops --as=system:serviceaccount:dev-ops:dev-bot | grep -qx yes
