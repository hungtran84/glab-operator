#!/bin/sh
set -eu
VP_NODE=$(kubectl -n sec-isolation get pod -l app=vault-proxy -o jsonpath='{.items[0].spec.nodeName}')
PW_NODE=$(kubectl -n sec-isolation get pod -l app=public-web -o jsonpath='{.items[0].spec.nodeName}')
[ "$VP_NODE" = "node01" ] && [ "$PW_NODE" = "controlplane" ]
