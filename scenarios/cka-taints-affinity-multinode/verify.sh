#!/bin/sh
set -eu
NODE=$(kubectl -n scheduling get pod -l app=ml-worker -o jsonpath='{.items[0].spec.nodeName}')
[ "$NODE" = "node01" ]
