// SPDX-License-Identifier:Apache-2.0

package frr

import (
	"github.com/prometheus/client_golang/prometheus"
	"sigs.k8s.io/controller-runtime/pkg/metrics"
)

var (
	metricsNamespace = "frrk8s"
	metricsSubsystem = "config"

	configSizeBytes = prometheus.NewGauge(prometheus.GaugeOpts{
		Namespace: metricsNamespace,
		Subsystem: metricsSubsystem,
		Name:      "size_bytes",
		Help:      "Size of the last FRR configuration file written.",
	})

	reloadRequests = prometheus.NewCounter(prometheus.CounterOpts{
		Namespace: metricsNamespace,
		Subsystem: metricsSubsystem,
		Name:      "reload_requests_total",
		Help:      "Number of times FRR was asked to reload its configuration file.",
	})
)

func init() {
	metrics.Registry.MustRegister(configSizeBytes, reloadRequests)
}
