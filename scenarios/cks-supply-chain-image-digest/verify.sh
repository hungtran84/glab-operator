#!/bin/sh
set -eu
IMG=$(kubectl -n supply-chain get deploy checkout -o jsonpath='{.spec.template.spec.containers[0].image}')
echo "$IMG" | grep -q '@sha256:'
! kubectl -n supply-chain get deploy legacy-tool >/dev/null 2>&1
