#!/bin/sh
set -eu
kubectl -n payments get netpol default-deny-ingress allow-frontend-to-db >/dev/null
