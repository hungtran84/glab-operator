package main

import (
	"context"
	"flag"
	"os"

	"k8s.io/apimachinery/pkg/runtime"
	utilruntime "k8s.io/apimachinery/pkg/util/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/healthz"
	"sigs.k8s.io/controller-runtime/pkg/log/zap"
	metricsserver "sigs.k8s.io/controller-runtime/pkg/metrics/server"

	labv1alpha1 "github.com/hungtran84/glab-operator/api/v1alpha1"
	"github.com/hungtran84/glab-operator/internal/controller"
	"github.com/hungtran84/glab-operator/internal/telemetry"
	"github.com/hungtran84/glab-operator/scenarios"
)

var (
	scheme   = runtime.NewScheme()
	setupLog = ctrl.Log.WithName("setup")
)

func init() {
	utilruntime.Must(clientgoscheme.AddToScheme(scheme))
	utilruntime.Must(labv1alpha1.AddToScheme(scheme))
}

func main() {
	var metricsAddr string
	var probeAddr string
	flag.StringVar(&metricsAddr, "metrics-bind-address", ":8080", "The address the metric endpoint binds to.")
	flag.StringVar(&probeAddr, "health-probe-bind-address", ":8081", "The address the probe endpoint binds to.")
	flag.Parse()

	ctrl.SetLogger(zap.New(zap.UseFlagOptions(&zap.Options{Development: false})))

	telProvider, telErr := telemetry.Init(context.Background(), "glab-operator", "v0.4.0")
	if telErr != nil {
		setupLog.Error(telErr, "opentelemetry init failed, continuing without telemetry")
	} else if telProvider != nil && telProvider.Enabled {
		setupLog.Info("opentelemetry enabled")
	}
	defer func() { _ = telProvider.Shutdown(context.Background()) }()

	mgr, err := ctrl.NewManager(ctrl.GetConfigOrDie(), ctrl.Options{
		Scheme:                 scheme,
		Metrics:                metricsserver.Options{BindAddress: metricsAddr},
		HealthProbeBindAddress: probeAddr,
	})
	if err != nil {
		setupLog.Error(err, "unable to start manager")
		os.Exit(1)
	}

	clusterCfg, cfgFound, err := controller.LoadClusterConfig(context.Background(), mgr.GetAPIReader(), controller.OperatorNamespace())
	if err != nil {
		setupLog.Error(err, "unable to load cluster configuration")
		os.Exit(1)
	}
	controller.SetClusterConfig(clusterCfg)
	setupLog.Info("cluster configuration loaded",
		"configMapFound", cfgFound,
		"platformNamespace", clusterCfg.PlatformNamespace,
		"dnsServerIPs", clusterCfg.DNSServerIPs,
		"deniedEgressCIDRs", clusterCfg.DeniedEgressCIDRs,
		"storageClass", clusterCfg.StorageClass,
		"nodeSelector", clusterCfg.NodeSelector,
		"runtimeClass", clusterCfg.RuntimeClass,
		"networkPolicyEnabled", clusterCfg.NetworkPolicyEnabled,
	)

	if err = (&controller.LabSessionReconciler{
		Client: mgr.GetClient(),
		Scheme: mgr.GetScheme(),
	}).SetupWithManager(mgr); err != nil {
		setupLog.Error(err, "unable to create controller", "controller", "LabSession")
		os.Exit(1)
	}

	if err := mgr.AddHealthzCheck("healthz", healthz.Ping); err != nil {
		setupLog.Error(err, "unable to set up health check")
		os.Exit(1)
	}
	if err := mgr.AddReadyzCheck("readyz", healthz.Ping); err != nil {
		setupLog.Error(err, "unable to set up ready check")
		os.Exit(1)
	}

	src, err := scenarios.Load()
	if err != nil {
		setupLog.Error(err, "unable to load scenarios")
		os.Exit(1)
	}
	scenarios.SetSource(src)
	setupLog.Info("scenario source loaded", "type", src.Type, "version", src.Version, "count", len(src.IDs))

	setupLog.Info("starting glab-operator manager")
	if err := mgr.Start(ctrl.SetupSignalHandler()); err != nil {
		setupLog.Error(err, "problem running manager")
		os.Exit(1)
	}
}
