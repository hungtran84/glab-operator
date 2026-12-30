#!/bin/sh
set -eu
kubectl -n storage-lab get cm app-config -o jsonpath='{.data.APP_ENV}' | grep -qx 'staging'
