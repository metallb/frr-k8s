// SPDX-License-Identifier:Apache-2.0

package collector

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/go-kit/log"
	"github.com/metallb/frr-k8s/cmd/metrics/vtysh"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"
)

func TestScrapeFailureAndRecovery(t *testing.T) {
	for _, tt := range []struct {
		name, collector, command string
		partial, dropped         string // series that survive or go with a partial failure
	}{
		{"bgp", "bgp", "show bgp vrf default neighbors json", "", ""},
		{"bfd", "bfd", "show bfd vrf default peers json", "", ""},
		{"bfd counters", "bfd", "show bfd vrf default peers counters json", "frrk8s_bfd_session_up", "frrk8s_bfd_control_packet_input"},
		{"evpn", "evpn", "show evpn vni json", "", ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			fail := true
			c := scrapeCollector(tt.collector, func(command string) (string, error) {
				if fail && command == tt.command {
					return "", errors.New("read failed")
				}
				return scrapeCLI(command)
			})
			checkScrape(t, c, tt.collector, 0)
			if tt.partial == "" && testutil.CollectAndCount(withoutDuration(c)) != 1 {
				t.Fatal("want only the failure status")
			}
			if tt.partial != "" && (testutil.CollectAndCount(c, tt.partial) == 0 || testutil.CollectAndCount(c, tt.dropped) != 0) {
				t.Fatalf("want %s and no %s after a partial failure", tt.partial, tt.dropped)
			}
			fail = false
			checkScrape(t, c, tt.collector, 1)
		})
	}
}

func TestScrapeEmptyInventory(t *testing.T) {
	for _, tt := range []struct {
		collector, command string
	}{
		{"bgp", "show bgp vrf default neighbors json"},
		{"bfd", "show bgp vrfs json"},
		{"evpn", "show evpn vni json"},
	} {
		t.Run(tt.collector, func(t *testing.T) {
			c := scrapeCollector(tt.collector, func(command string) (string, error) {
				if command == tt.command {
					return "{}", nil
				}
				return scrapeCLI(command)
			})
			checkScrape(t, c, tt.collector, 1)
			if n := testutil.CollectAndCount(withoutDuration(c)); n != 1 {
				t.Fatalf("want only the success status, got %d series", n)
			}
		})
	}
}

func TestScrapeJointRegistration(t *testing.T) {
	r := prometheus.NewPedanticRegistry()
	for _, name := range []string{"bgp", "bfd", "evpn"} {
		if err := r.Register(scrapeCollector(name, scrapeCLI)); err != nil {
			t.Fatalf("registering %s: %v", name, err)
		}
	}
	expected := scrapeSuccessText("bfd", 1) + "frrk8s_scrape_success{collector=\"bgp\"} 1\nfrrk8s_scrape_success{collector=\"evpn\"} 1\n"
	if err := testutil.GatherAndCompare(r, strings.NewReader(expected), "frrk8s_scrape_success"); err != nil {
		t.Fatal(err)
	}
}

func scrapeCollector(name string, cli vtysh.Cli) prometheus.Collector {
	l := log.NewNopLogger()
	switch name {
	case "bgp":
		return NewBGP(l, cli)
	case "bfd":
		return NewBFD(l, cli)
	case "evpn":
		return NewEVPN(l, cli)
	default:
		panic("unknown collector " + name)
	}
}

func scrapeCLI(command string) (string, error) {
	switch command {
	case "show bgp vrfs json":
		return `{"vrfs":{"default":{}}}`, nil
	case "show bgp vrf default neighbors json":
		return neighborsIPv4Only, nil
	case "show bfd vrf default peers json":
		return peersIPv4, nil
	case "show bfd vrf default peers counters json":
		return peersCountersIPv4, nil
	case "show evpn vni json":
		return evpnCapture, nil
	default:
		return "", fmt.Errorf("unexpected command %q", command)
	}
}

func scrapeSuccessText(collector string, success int) string {
	return fmt.Sprintf(`# HELP frrk8s_scrape_success 1 if all collector reads and parses succeeded, 0 otherwise
# TYPE frrk8s_scrape_success gauge
frrk8s_scrape_success{collector=%q} %d
`, collector, success)
}

func checkScrape(t *testing.T, c prometheus.Collector, collector string, success int) {
	t.Helper()
	if err := testutil.CollectAndCompare(c, strings.NewReader(scrapeSuccessText(collector, success)), "frrk8s_scrape_success"); err != nil {
		t.Fatal(err)
	}
}

func TestScrapeDuration(t *testing.T) {
	const wait = 20 * time.Millisecond

	for _, tt := range []struct {
		name, collector string
		fail            bool
	}{
		{"bgp", "bgp", false},
		{"bfd", "bfd", false},
		{"evpn", "evpn", false},
		{"bgp failing", "bgp", true},
		{"bfd failing", "bfd", true},
		{"evpn failing", "evpn", true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			c := scrapeCollector(tt.collector, func(command string) (string, error) {
				time.Sleep(wait)
				if tt.fail {
					return "", errors.New("read failed")
				}
				return scrapeCLI(command)
			})

			r := prometheus.NewPedanticRegistry()
			if err := r.Register(c); err != nil {
				t.Fatal(err)
			}
			families, err := r.Gather()
			if err != nil {
				t.Fatal(err)
			}

			found := false
			for _, family := range families {
				if family.GetName() != "frrk8s_scrape_duration_seconds" {
					continue
				}
				found = true
				if len(family.GetMetric()) != 1 {
					t.Fatalf("want one duration series, got %d", len(family.GetMetric()))
				}
				m := family.GetMetric()[0]
				if len(m.GetLabel()) != 1 || m.GetLabel()[0].GetName() != "collector" || m.GetLabel()[0].GetValue() != tt.collector {
					t.Fatalf("want the label collector=%q, got %v", tt.collector, m.GetLabel())
				}
				// Every collector runs at least one command, failing or not.
				if got := m.GetGauge().GetValue(); got < wait.Seconds() {
					t.Fatalf("want at least %v, got %vs", wait, got)
				}
			}
			if !found {
				t.Fatal("want frrk8s_scrape_duration_seconds to be reported")
			}
		})
	}
}

// withoutDuration hides the scrape duration, whose value changes on every
// collection, from tests that compare everything a collector reports.
func withoutDuration(c prometheus.Collector) prometheus.Collector {
	return stableCollector{c}
}

type stableCollector struct {
	prometheus.Collector
}

func (s stableCollector) Describe(ch chan<- *prometheus.Desc) {
	all := make(chan *prometheus.Desc)
	go func() {
		s.Collector.Describe(all)
		close(all)
	}()
	for d := range all {
		if !isScrapeDuration(d) {
			ch <- d
		}
	}
}

func (s stableCollector) Collect(ch chan<- prometheus.Metric) {
	all := make(chan prometheus.Metric)
	go func() {
		s.Collector.Collect(all)
		close(all)
	}()
	for m := range all {
		if !isScrapeDuration(m.Desc()) {
			ch <- m
		}
	}
}

func isScrapeDuration(d *prometheus.Desc) bool {
	return strings.Contains(d.String(), "frrk8s_scrape_duration_seconds")
}
