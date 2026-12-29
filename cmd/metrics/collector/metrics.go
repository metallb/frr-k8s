// SPDX-License-Identifier:Apache-2.0

package collector

import (
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

func scrapeSuccessDesc(collector string) *prometheus.Desc {
	return prometheus.NewDesc(
		prometheus.BuildFQName(Namespace, "", "scrape_success"),
		"1 if all collector reads and parses succeeded, 0 otherwise",
		nil,
		prometheus.Labels{"collector": collector},
	)
}

func scrapeDurationDesc(collector string) *prometheus.Desc {
	return prometheus.NewDesc(
		prometheus.BuildFQName(Namespace, "", "scrape_duration_seconds"),
		"Time the collector took to read and parse its data from FRR",
		nil,
		prometheus.Labels{"collector": collector},
	)
}

// scrapeDuration reports how long a collection took, successful or not.
func scrapeDuration(desc *prometheus.Desc, start time.Time) prometheus.Metric {
	return prometheus.MustNewConstMetric(desc, prometheus.GaugeValue, time.Since(start).Seconds())
}

type metric struct {
	Name string
	Help string
}

var (
	Namespace = "frrk8s"
	Subsystem = "bgp"

	SessionUp = metric{
		Name: "session_up",
		Help: "BGP session state (1 is up, 0 is down)",
	}

	UpdatesSent = metric{
		Name: "updates_total",
		Help: "Number of BGP UPDATE messages sent",
	}

	Prefixes = metric{
		Name: "announced_prefixes_total",
		Help: "Number of prefixes currently being advertised on the BGP session",
	}

	ReceivedPrefixes = metric{
		Name: "received_prefixes_total",
		Help: "Number of prefixes currently being received on the BGP session",
	}
)
