/*
Copyright 2023.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package main

import (
	"context"
	"crypto/tls"
	"flag"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"time"

	// Import all Kubernetes client auth plugins (e.g. Azure, GCP, OIDC, etc.)
	// to ensure that exec-entrypoint and run can make use of them.
	_ "k8s.io/client-go/plugin/pkg/client/auth"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/fields"
	"k8s.io/apimachinery/pkg/runtime"
	utilruntime "k8s.io/apimachinery/pkg/util/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/cache"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/event"
	"sigs.k8s.io/controller-runtime/pkg/healthz"
	"sigs.k8s.io/controller-runtime/pkg/log/zap"
	"sigs.k8s.io/controller-runtime/pkg/manager"
	"sigs.k8s.io/controller-runtime/pkg/metrics/filters"
	metricsserver "sigs.k8s.io/controller-runtime/pkg/metrics/server"

	frrk8sv1beta1 "github.com/metallb/frr-k8s/api/v1beta1"
	"github.com/metallb/frr-k8s/internal/controller"
	"github.com/metallb/frr-k8s/internal/frr"
	"github.com/metallb/frr-k8s/internal/logging"
	"github.com/metallb/frr-k8s/internal/tlsconfig"
	"github.com/metallb/frr-k8s/internal/version"
	//+kubebuilder:scaffold:imports
)

var (
	scheme   = runtime.NewScheme()
	setupLog = ctrl.Log.WithName("setup")
)

func init() {
	utilruntime.Must(clientgoscheme.AddToScheme(scheme))

	utilruntime.Must(frrk8sv1beta1.AddToScheme(scheme))
	//+kubebuilder:scaffold:scheme
}

const (
	defaultDebounceTimeout = 3 * time.Second
)

type params struct {
	metricsAddr          string
	metricsCertDir       string
	healthProbeAddr      string
	logLevel             string
	nodeName             string
	namespace            string
	podName              string
	pprofAddr            string
	alwaysBlockCIDRs     string
	tlsCipherSuites      string
	tlsCurvePreferences  string
	tlsMinVersion        string
	bgpDebounceTimeoutMs string
}

func main() {
	params := params{}

	flag.StringVar(&params.metricsAddr, "metrics-bind-address", "0.0.0.0:9140", "The address the metric endpoint binds to.")
	flag.StringVar(&params.metricsCertDir, "metrics-cert-dir", "", "Directory containing tls.crt and tls.key for the metrics server. If empty, auto-generates self-signed certs.")
	flag.StringVar(&params.healthProbeAddr, "health-probe-bind-address", "127.0.0.1:7572", "The address the health probe endpoint binds to.")
	flag.StringVar(&params.logLevel, "log-level", "info", fmt.Sprintf("log level. must be one of: [%s]", logging.Levels.String()))
	flag.StringVar(&params.nodeName, "node-name", "", "The node this daemon is running on.")
	flag.StringVar(&params.namespace, "namespace", "", "The namespace this daemon is deployed in")
	flag.StringVar(&params.podName, "pod-name", "", "The name of the pod this process is running in")
	flag.StringVar(&params.pprofAddr, "pprof-bind-address", "", "The address the pprof endpoints bind to.")
	flag.StringVar(&params.alwaysBlockCIDRs, "always-block", "", "a list of comma separated cidrs we need to always block")
	flag.StringVar(&params.tlsCipherSuites, "tls-cipher-suites", "", "Comma-separated list of TLS cipher suites. If empty, uses Go defaults.")
	flag.StringVar(&params.tlsCurvePreferences, "tls-curve-preferences", "", "Comma-separated list of numeric CurveID values (see https://pkg.go.dev/crypto/tls#CurveID). If empty, uses Go defaults.")
	flag.StringVar(&params.tlsMinVersion, "tls-min-version", "", "Minimum TLS version (VersionTLS12 or VersionTLS13). If empty, defaults to VersionTLS13.")
	flag.StringVar(&params.bgpDebounceTimeoutMs, "bgp-debounce-timeout", os.Getenv("FRR_K8S_BGP_DEBOUNCE_TIMEOUT"),
		"BGP debounce timeout for FRR configuration reloads, in milliseconds. "+
			"Can also be set via FRR_K8S_BGP_DEBOUNCE_TIMEOUT. Default is 3000 ms. This feature is experimental.")

	opts := zap.Options{
		Development: true,
	}
	opts.BindFlags(flag.CommandLine)
	flag.Parse()

	// Parse the default log level once, and from here on forward use the parsed *logging.Level everywhere for
	// the default log level.
	defaultLogLevel, err := logging.ParseLevel(params.logLevel)
	if err != nil {
		setupLog.Error(err, "failed to parse log-level", "log-level", params.logLevel)
		os.Exit(1)
	}

	if err := logging.Init(); err != nil {
		fmt.Printf("failed to initialize logging: %s\n", err)
		os.Exit(1)
	}
	logging.GetLogger().SetLogLevel(defaultLogLevel)

	tlsOpt, err := tlsconfig.OptFor(params.tlsCipherSuites, params.tlsCurvePreferences, params.tlsMinVersion)
	if err != nil {
		setupLog.Error(err, "failed to parse TLS flags")
		os.Exit(1)
	}

	options := ctrl.Options{
		Scheme:                 scheme,
		HealthProbeBindAddress: params.healthProbeAddr,
		Cache:                  cacheOptions(params.namespace, params.nodeName),
		Metrics: metricsserver.Options{
			BindAddress:    params.metricsAddr,
			SecureServing:  true,
			CertDir:        params.metricsCertDir,
			TLSOpts:        []func(*tls.Config){tlsOpt},
			FilterProvider: filters.WithAuthenticationAndAuthorization,
		},
		PprofBindAddress: params.pprofAddr,
	}

	mgr, err := ctrl.NewManager(ctrl.GetConfigOrDie(), options)
	if err != nil {
		setupLog.Error(err, "unable to start manager")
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

	ctx := ctrl.SetupSignalHandler()

	//+kubebuilder:scaffold:builder

	startFRRControllers(ctx, mgr, params, defaultLogLevel)

	setupLog.Info("starting frr-k8s", "version", version.String(), "params", fmt.Sprintf("%+v", params))
	if err := mgr.Start(ctx); err != nil {
		setupLog.Error(err, "problem running manager")
		os.Exit(1)
	}
}

func startFRRControllers(ctx context.Context, mgr manager.Manager, params params, defaultLogLevel logging.Level) {
	setupLog.Info("Starting controllers")
	reloadStatusChan := make(chan event.GenericEvent)
	reloadStatus := func() {
		reloadStatusChan <- controller.NewStateEvent()
	}

	// Parse BGP debounce timeout from flag/env or use default (3 seconds).
	// The debounce timeout throttles how often FRR configuration reloads are applied, so that
	// bursts of updates are coalesced into fewer reloads.
	dbTimeout := defaultDebounceTimeout
	if params.bgpDebounceTimeoutMs != "" {
		parsed, err := strconv.Atoi(params.bgpDebounceTimeoutMs)
		if err != nil || parsed <= 0 {
			setupLog.Error(fmt.Errorf("invalid value"), "invalid BGP debounce timeout value, must be a positive integer", "provided", params.bgpDebounceTimeoutMs)
			os.Exit(1)
		}
		dbTimeout = time.Duration(parsed) * time.Millisecond
	}
	setupLog.Info("using BGP debounce timeout", "milliseconds", dbTimeout.Milliseconds())

	frrInstance, err := frr.NewFRR(ctx, reloadStatus, dbTimeout)
	if err != nil {
		setupLog.Error(err, "failed to create FRR instance")
		os.Exit(1)
	}

	alwaysBlock, err := parseCIDRs(params.alwaysBlockCIDRs)
	if err != nil {
		setupLog.Error(err, "failed to parse the always-block parameter", "always-block", params.alwaysBlockCIDRs)
		os.Exit(1)
	}

	configReconciler := &controller.FRRConfigurationReconciler{
		Client:           mgr.GetClient(),
		Scheme:           mgr.GetScheme(),
		FRRHandler:       frrInstance,
		NodeName:         params.nodeName,
		ReloadStatus:     reloadStatus,
		AlwaysBlockCIDRS: alwaysBlock,
		DefaultLogLevel:  defaultLogLevel,
		Namespace:        params.namespace,
	}
	if err = configReconciler.SetupWithManager(mgr); err != nil {
		setupLog.Error(err, "unable to create controller", "controller", "FRRConfiguration")
		os.Exit(1)
	}

	if err = (&controller.FRRStateReconciler{
		Client:           mgr.GetClient(),
		Scheme:           mgr.GetScheme(),
		FRRStatus:        frrInstance,
		NodeName:         params.nodeName,
		Update:           reloadStatusChan,
		ConversionResult: configReconciler,
	}).SetupWithManager(mgr); err != nil {
		setupLog.Error(err, "unable to create controller", "controller", "FRRStatus")
		os.Exit(1)
	}

	if err = (&controller.FRRK8sConfigurationReconciler{
		Client:          mgr.GetClient(),
		Scheme:          mgr.GetScheme(),
		DefaultLogLevel: defaultLogLevel,
		Namespace:       params.namespace,
	}).SetupWithManager(mgr); err != nil {
		setupLog.Error(err, "unable to create controller", "controller", "FRRK8sConfiguration")
		os.Exit(1)
	}
}

func parseCIDRs(cidrs string) ([]net.IPNet, error) {
	if cidrs == "" {
		return nil, nil
	}

	elems := strings.Split(cidrs, ",")
	res := make([]net.IPNet, 0, len(elems))
	for _, e := range elems {
		trimmed := strings.Trim(e, " ")
		_, cidr, err := net.ParseCIDR(trimmed)
		if err != nil {
			return nil, fmt.Errorf("failed to parse cidr %s: %w", e, err)
		}
		res = append(res, *cidr)
	}
	return res, nil
}

// cacheOptions scopes what the daemon caches to its namespace and its node,
// and trims what it stores of each object.
func cacheOptions(namespace, nodeName string) cache.Options {
	namespaceSelector := cache.ByObject{
		Field: fields.ParseSelectorOrDie(fmt.Sprintf("metadata.namespace=%s", namespace)),
	}
	// Reconciliation only reads this node's labels and FRRNodeState. Filter at
	// the informer so each daemon avoids caching every Node in the cluster.
	nodeSelector := cache.ByObject{
		Field: fields.ParseSelectorOrDie(fmt.Sprintf("metadata.name=%s", nodeName)),
	}

	return cache.Options{
		// Nothing here reads managed fields, and they are a sizeable part of
		// every cached object.
		DefaultTransform: cache.TransformStripManagedFields(),
		ByObject: map[client.Object]cache.ByObject{
			&corev1.Secret{}:                     namespaceSelector,
			&corev1.Pod{}:                        namespaceSelector,
			&corev1.Node{}:                       nodeSelector,
			&frrk8sv1beta1.FRRConfiguration{}:    namespaceSelector,
			&frrk8sv1beta1.FRRK8sConfiguration{}: namespaceSelector,
			&frrk8sv1beta1.FRRNodeState{}:        nodeSelector,
		},
	}
}
