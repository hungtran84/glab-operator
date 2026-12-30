#!/bin/sh
set -eu
kubectl -n vault-lab get secret db-credentials >/dev/null
