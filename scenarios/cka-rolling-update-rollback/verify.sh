#!/bin/sh
set -eu
AVAIL=$(kubectl -n releases get deploy portal -o jsonpath='{.status.availableReplicas}')
[ "${AVAIL:-0}" -eq 2 ]
