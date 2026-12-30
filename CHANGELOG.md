# Changelog

## [0.2.0](https://github.com/hungtran84/glab-operator/compare/v0.1.0...v0.2.0) (2026-12-30)


### Features

* initial glab-operator for ephemeral vCluster LabSession ([7f2c2a0](https://github.com/hungtran84/glab-operator/commit/7f2c2a0954264efdd9484a1c40e7161062092255))


### Bug Fixes

* **netpol:** allow GKE NodeLocal DNS egress and fast lab-shell termination ([#13](https://github.com/hungtran84/glab-operator/issues/13)) ([f5ec48d](https://github.com/hungtran84/glab-operator/commit/f5ec48d22d1d3c4cdf9e672ed81c89d3cdc87584))
* **netpol:** allow glab-platform ingress to vcluster port 8443 ([#12](https://github.com/hungtran84/glab-operator/issues/12)) ([7444394](https://github.com/hungtran84/glab-operator/commit/7444394f5233ae64cbcde8d0062dcb85d9ee963e))
* **vcluster:** enable k8s apiServer/controllerManager and add service SANs ([#10](https://github.com/hungtran84/glab-operator/issues/10)) ([9912611](https://github.com/hungtran84/glab-operator/commit/99126113f42cbe0160a07aca1415b0ffb32d6a26))
* **vcluster:** enable minimal CoreDNS so vCluster pod syncer resolves DNS service IP ([#14](https://github.com/hungtran84/glab-operator/issues/14)) ([0535679](https://github.com/hungtran84/glab-operator/commit/05356791ffe745e4a606d1d50c43db81f81c43ae))
* **vcluster:** set controlPlane.proxy bindAddress and port 8443 ([#11](https://github.com/hungtran84/glab-operator/issues/11)) ([344d6e4](https://github.com/hungtran84/glab-operator/commit/344d6e48d17edb16337af3e2840f751323239f4c))
* **vcluster:** supply CoreDNS service defaults and workload ServiceAccount for Helm-less deploy ([#15](https://github.com/hungtran84/glab-operator/issues/15)) ([6d5e296](https://github.com/hungtran84/glab-operator/commit/6d5e29601960a4a6215b844103af5dc0d7582548))
