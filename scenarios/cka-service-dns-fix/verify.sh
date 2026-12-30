#!/bin/sh
set -eu
kubectl -n shop get endpoints catalog-svc -o jsonpath='{.subsets[0].addresses[0].ip}' | grep -q '.'
