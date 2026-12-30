#!/bin/sh
set -eu
AVAIL=$(kubectl -n finance get deploy ledger -o jsonpath='{.status.availableReplicas}')
[ "${AVAIL:-0}" -eq 2 ]
