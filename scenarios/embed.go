package scenarios

import "embed"

// FS embeds all lab scenarios.
//
//go:embed k8s-crashloop-debug/* cka-taints-affinity-multinode/* cka-node-drain-maintenance/* cka-service-dns-fix/* cka-storage-configmap-emptydir/* cka-rolling-update-rollback/* cka-resource-quota-fix/* cks-rbac-least-privilege/* cks-networkpolicy-zero-trust/* cks-pod-security-hardening/* cks-secrets-file-mount/* cks-supply-chain-image-digest/* cks-rbac-cluster-audit/* cks-multinode-isolation-taint/*
var FS embed.FS

// ListIDs returns all embedded scenario IDs in catalog order.
var ListIDs = []string{
	"k8s-crashloop-debug",
	"cka-taints-affinity-multinode",
	"cka-node-drain-maintenance",
	"cka-service-dns-fix",
	"cka-storage-configmap-emptydir",
	"cka-rolling-update-rollback",
	"cka-resource-quota-fix",
	"cks-rbac-least-privilege",
	"cks-networkpolicy-zero-trust",
	"cks-pod-security-hardening",
	"cks-secrets-file-mount",
	"cks-supply-chain-image-digest",
	"cks-rbac-cluster-audit",
	"cks-multinode-isolation-taint",
}
