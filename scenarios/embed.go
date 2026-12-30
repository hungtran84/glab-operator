package scenarios

import "embed"

// FS embeds scenario manifests for seeding inside vClusters.
//
//go:embed k8s-crashloop-debug/*
var FS embed.FS
