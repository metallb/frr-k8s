// SPDX-License-Identifier:Apache-2.0

package main

import (
	"flag"
	"fmt"
	stdlog "log"
	"net"
	"net/http"
	"net/http/pprof"
	"os"
	"time"

	"github.com/go-kit/log"
	"github.com/go-kit/log/level"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"k8s.io/client-go/rest"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/metrics/filters"
	metricsserver "sigs.k8s.io/controller-runtime/pkg/metrics/server"

	"github.com/metallb/frr-k8s/cmd/metrics/collector"
	"github.com/metallb/frr-k8s/cmd/metrics/liveness"
	"github.com/metallb/frr-k8s/cmd/metrics/vtysh"
	"github.com/metallb/frr-k8s/internal/logging"
	"github.com/metallb/frr-k8s/internal/tlsconfig"
	"github.com/metallb/frr-k8s/internal/version"
)

var (
	metricsPort         = flag.Uint("metrics-port", 9141, "Port to listen on for web interface.")
	metricsBindAddress  = flag.String("metrics-bind-address", "0.0.0.0", "The address the metric endpoint binds to; an IPv6 address goes without brackets")
	metricsPath         = flag.String("metrics-path", "/metrics", "Path under which to expose metrics.")
	disableMetricsAuth  = flag.Bool("disable-metrics-auth", false, "Serve metrics without Kubernetes authentication and authorization, e.g. outside a cluster. Anyone who can reach the listener can read them.")
	livezLoopbackOnly   = flag.Bool("livez-loopback-only", false, "Serve /livez only to clients connecting from a loopback address and reply 403 to the others. Liveness probes must then target 127.0.0.1, so --metrics-bind-address must cover loopback, as the default does.")
	tlsCertFile         = flag.String("tls-cert-file", "", "x509 certificate for HTTPS. If empty, a self-signed cert is auto-generated.")
	tlsKeyFile          = flag.String("tls-private-key-file", "", "x509 private key matching --tls-cert-file.")
	tlsCipherSuites     = flag.String("tls-cipher-suites", "", "Comma-separated list of TLS cipher suites. If empty, uses Go defaults.")
	tlsCurvePreferences = flag.String("tls-curve-preferences", "", "Comma-separated list of numeric CurveID values (see https://pkg.go.dev/crypto/tls#CurveID). If empty, uses Go defaults.")
	tlsMinVersionFlag   = flag.String("tls-min-version", "", "Minimum TLS version (VersionTLS12 or VersionTLS13). If empty, defaults to VersionTLS13.")
	pprofBindAddress    = flag.String("pprof-bind-address", "", "The address the pprof endpoints bind to, empty or \"0\" to disable them. pprof is served over plain HTTP without authentication and exposes sensitive information, so bind it to localhost or an otherwise protected address.")
)

func main() {
	flag.Parse()

	if err := logging.Init(); err != nil {
		fmt.Printf("failed to initialize logging: %s\n", err)
		os.Exit(1)
	}
	logger := logging.GetLogger()
	logger.SetLogLevel(logging.LevelError)

	level.Info(logger).Log("version", version.Version(), "commit", version.CommitHash(), "branch", version.Branch(), "goversion", version.GoString(), "msg", "FRR metrics exporter starting "+version.String())

	mux := http.NewServeMux()
	metricsHandler, err := newMetricsHandler(*disableMetricsAuth)
	if err != nil {
		level.Error(logger).Log("msg", "failed to create metrics handler", "error", err)
		os.Exit(1)
	}
	mux.Handle(*metricsPath, metricsHandler)
	livezHandler := liveness.Handler(vtysh.Run, logger)
	if *livezLoopbackOnly {
		livezHandler = liveness.LoopbackOnly(livezHandler)
	}
	mux.Handle("/livez", livezHandler)

	if err := servePprof(*pprofBindAddress, logger); err != nil {
		level.Error(logger).Log("msg", "failed to start pprof server", "error", err)
		os.Exit(1)
	}

	tlsOpt, err := tlsconfig.OptFor(*tlsCipherSuites, *tlsCurvePreferences, *tlsMinVersionFlag)
	if err != nil {
		level.Error(logger).Log("msg", "failed to parse TLS flags", "error", err)
		os.Exit(1)
	}
	tlsCfg, err := tlsconfig.For(tlsOpt, *tlsCertFile, *tlsKeyFile)
	if err != nil {
		level.Error(logger).Log("msg", "failed to configure TLS", "error", err)
		os.Exit(1)
	}

	srv := &http.Server{
		Addr:        net.JoinHostPort(*metricsBindAddress, fmt.Sprint(*metricsPort)),
		ReadTimeout: 3 * time.Second,
		Handler:     mux,
		TLSConfig:   tlsCfg,
	}

	level.Info(logger).Log("msg", "Starting exporter", "metricsPath", *metricsPath, "port", *metricsPort, "metricsAuthDisabled", *disableMetricsAuth, "livezLoopbackOnly", *livezLoopbackOnly)

	if err := srv.ListenAndServeTLS("", ""); err != nil && err != http.ErrServerClosed {
		level.Error(logger).Log("error", err)
		os.Exit(1)
	}
}

func servePprof(addr string, logger log.Logger) error {
	if addr == "" || addr == "0" {
		return nil
	}

	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("listening on %s: %w", addr, err)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/debug/pprof/", pprof.Index)
	mux.HandleFunc("/debug/pprof/cmdline", pprof.Cmdline)
	mux.HandleFunc("/debug/pprof/profile", pprof.Profile)
	mux.HandleFunc("/debug/pprof/symbol", pprof.Symbol)
	mux.HandleFunc("/debug/pprof/trace", pprof.Trace)

	srv := &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 3 * time.Second,
	}

	level.Info(logger).Log("msg", "Starting pprof server", "address", listener.Addr().String())

	go func() {
		if err := srv.Serve(listener); err != nil && err != http.ErrServerClosed {
			level.Error(logger).Log("msg", "pprof server failed", "error", err)
		}
	}()

	return nil
}

func newMetricsHandler(disableAuth bool) (http.Handler, error) {
	handler := promHandler()
	if disableAuth {
		return handler, nil
	}
	filter, err := rbacFilter()
	if err != nil {
		return nil, err
	}
	return filter(ctrl.Log.WithName("metrics-auth"), handler)
}

func promHandler() http.Handler {
	logger := logging.GetLogger()
	registry := prometheus.NewRegistry()
	opts := promhttp.HandlerOpts{
		ErrorLog:      stdlog.New(log.NewStdlibAdapter(level.Error(logger)), "", 0),
		ErrorHandling: promhttp.ContinueOnError,
		Registry:      registry,
	}

	// The collectors are built per scrape so that their vtysh calls end with
	// the request, when Prometheus gives up at its scrape timeout.
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cli := func(args string) (string, error) { return vtysh.RunContext(r.Context(), args) }
		collectors := prometheus.NewRegistry()
		collectors.MustRegister(collector.NewBGP(logger, cli), collector.NewBFD(logger, cli), collector.NewEVPN(logger, cli))
		promhttp.HandlerFor(prometheus.Gatherers{prometheus.DefaultGatherer, registry, collectors}, opts).ServeHTTP(w, r)
	})
}

func rbacFilter() (metricsserver.Filter, error) {
	config, err := rest.InClusterConfig()
	if err != nil {
		return nil, fmt.Errorf("getting in-cluster config: %w", err)
	}
	httpClient, err := rest.HTTPClientFor(config)
	if err != nil {
		return nil, fmt.Errorf("creating HTTP client: %w", err)
	}
	return filters.WithAuthenticationAndAuthorization(config, httpClient)
}
