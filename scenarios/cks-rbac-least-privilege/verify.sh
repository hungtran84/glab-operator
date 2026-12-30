#!/bin/sh
set -eu
kubectl auth can-i get pods -n audit-team --as=system:serviceaccount:audit-team:ci-viewer | grep -qx yes
! kubectl auth can-i list secrets -n audit-team --as=system:serviceaccount:audit-team:ci-viewer | grep -qx yes
