#!/bin/sh
set -eu
UNSCHED=$(kubectl get node node01 -o jsonpath='{.spec.unschedulable}')
[ "$UNSCHED" = "true" ]
