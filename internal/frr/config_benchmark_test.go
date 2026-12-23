// SPDX-License-Identifier:Apache-2.0

package frr

import (
	"fmt"
	"strings"
	"testing"

	"github.com/metallb/frr-k8s/internal/ipfamily"
	"k8s.io/utils/ptr"
)

// routerCounts is the ladder of per-node router counts, one router per CUDN.
// The last point is the scale test target of 2000 CUDNs on every node.
var routerCounts = []int{40, 100, 400, 2000}

// shapes are the two router layouts ovn-kubernetes can generate, decided by
// the RouteAdvertisements targetVRF. See internal/scaletest.
var shapes = []struct {
	name   string
	perVRF bool
}{
	{"pervrf", true},      // targetVRF "auto": one router per CUDN
	{"defaultvrf", false}, // targetVRF unset: what ovn-kubernetes#7077's lane runs
}

// BenchmarkTemplateConfig measures rendering the merged config to frr.conf,
// the last step before the file reaches the reloader.
func BenchmarkTemplateConfig(b *testing.B) {
	for _, shape := range shapes {
		for _, cudns := range routerCounts {
			b.Run(fmt.Sprintf("%s/cudns=%d", shape.name, cudns), func(b *testing.B) {
				cfg := benchConfig(cudns, shape.perVRF)

				b.ReportAllocs()
				for b.Loop() {
					out, err := templateConfig(cfg)
					if err != nil {
						b.Fatal(err)
					}
					if len(out) == 0 {
						b.Fatal("rendered an empty config")
					}
				}
			})
		}
	}
}

// maxBytesPerRouter bounds how much frr.conf one router may render to. It
// guards against the template growing silently: at the scale test's 2000
// routers every extra 100 B per router is another 200 KB of config to write,
// diff and reload. Raise it deliberately, with the reason.
const maxBytesPerRouter = 3000

// etcdMaxRequestBytes is etcd's default --max-request-bytes, the ceiling a
// single object write has to stay under.
const etcdMaxRequestBytes = 1536 * 1024

// TestRenderedConfigSize measures the rendered frr.conf across the router
// ladder and reports where it crosses the etcd object limit.
//
// FRRNodeState.runningConfig carries the whole running config in a CR status
// (api/v1beta1/frr_node_state_types.go), so past that limit the status update
// fails permanently rather than slowly. The breach is a known unfixed defect,
// so the test reports it instead of failing on it; what it does enforce is
// maxBytesPerRouter, which catches the template getting more expensive.
func TestRenderedConfigSize(t *testing.T) {
	for _, shape := range shapes {
		for _, cudns := range routerCounts {
			out, err := templateConfig(benchConfig(cudns, shape.perVRF))
			if err != nil {
				t.Fatalf("%s cudns=%d: %v", shape.name, cudns, err)
			}

			size := len(out)
			perCUDN := float64(size) / float64(cudns)
			t.Logf("%-11s cudns=%-5d rendered %8d B (%5.1f%% of the %d B etcd limit), %6.0f B/cudn",
				shape.name, cudns, size, 100*float64(size)/etcdMaxRequestBytes, etcdMaxRequestBytes, perCUDN)

			if size >= etcdMaxRequestBytes {
				t.Logf("  ^ over the etcd limit: FRRNodeState.runningConfig cannot hold this config. "+
					"The limit is reached at roughly %.0f CUDNs.", etcdMaxRequestBytes/perCUDN)
			}

			if perCUDN > maxBytesPerRouter {
				t.Errorf("%s cudns=%d: %.0f B/cudn exceeds the %d B budget",
					shape.name, cudns, perCUDN, maxBytesPerRouter)
			}
		}
	}
}

// benchConfig builds the merged config for one node carrying cudns CUDNs, as
// apiToFRR would produce it.
//
// The perVRF argument selects between the two shapes ovn-kubernetes can generate (see
// internal/scaletest): with it, each CUDN has its own router in its own VRF;
// without it, every CUDN is advertised from the single default VRF router,
// which is what ovn-kubernetes#7077's lane runs.
//
// This mirrors internal/scaletest by hand rather than importing it, because
// that package builds API types and this one needs the merged FRR types. Keep
// the two in step: a change to the neighbor or prefix count there belongs here
// too.
func benchConfig(cudns int, perVRF bool) *Config {
	const (
		localASN       = 64512
		peerASN        = "64513"
		prefixesPerVRF = 1
	)
	// A top-of-rack pair, matching scaletest.CUDNDensity. ovn-kubernetes#7077's
	// kind lane has a single uplink peer instead.
	const neighborsPerVRF = 2

	cfg := &Config{
		Hostname: "worker-0",
		Loglevel: "informational",
		Routers:  make([]*RouterConfig, 0, cudns),
	}

	// The raw "allowas-in origin" stanza ovn-kubernetes attaches to every
	// generated configuration. frr-k8s concatenates them without deduplicating,
	// so the merged config carries one copy per CUDN.
	var extra strings.Builder

	var defaultRouter *RouterConfig
	for vrf := range cudns {
		prefixes := make([]string, 0, prefixesPerVRF)
		for i := range prefixesPerVRF {
			n := vrf*prefixesPerVRF + i
			prefixes = append(prefixes, fmt.Sprintf("10.%d.%d.0/24", n/256, n%256))
		}

		routerVRF := vrfName(vrf)
		if !perVRF {
			routerVRF = ""
		}

		neighbors := make([]*NeighborConfig, 0, neighborsPerVRF)
		for peer := range neighborsPerVRF {
			addr := fmt.Sprintf("192.168.255.%d", peer+1)
			if perVRF {
				n := vrf*neighborsPerVRF + peer
				addr = fmt.Sprintf("192.168.%d.%d", n/254, n%254+1)
			}
			// Without per-VRF routers the advertise list accumulates below
			// instead, as every CUDN merges onto the same neighbor.
			outgoing := AllowedOut{}
			if perVRF {
				outgoing.PrefixesV4 = prefixes
			}
			neighbors = append(neighbors, &NeighborConfig{
				IPFamily:    ipfamily.IPv4,
				Name:        fmt.Sprintf("cudn%dpeer%d", vrf, peer),
				ASN:         peerASN,
				Addr:        addr,
				Port:        ptr.To[uint16](179),
				VRFName:     routerVRF,
				Outgoing:    outgoing,
				AlwaysBlock: []IncomingFilter{},
			})
		}

		if perVRF {
			fmt.Fprintf(&extra, "router bgp %d vrf %s\n", localASN, routerVRF)
		} else {
			fmt.Fprintf(&extra, "router bgp %d\n", localASN)
		}
		extra.WriteString(" address-family ipv4 unicast\n")
		for _, n := range neighbors {
			fmt.Fprintf(&extra, "  neighbor %s allowas-in origin\n", n.Addr)
		}
		extra.WriteString(" exit-address-family\nexit\n!\n")

		if !perVRF {
			// Every CUDN merges into the one default router: its prefixes
			// accumulate there and on the shared neighbors' advertise lists.
			if defaultRouter == nil {
				defaultRouter = &RouterConfig{
					MyASN:     localASN,
					RouterID:  "10.255.0.0",
					Neighbors: neighbors,
				}
				cfg.Routers = append(cfg.Routers, defaultRouter)
			}
			defaultRouter.IPV4Prefixes = append(defaultRouter.IPV4Prefixes, prefixes...)
			for _, n := range defaultRouter.Neighbors {
				n.Outgoing.PrefixesV4 = append(n.Outgoing.PrefixesV4, prefixes...)
			}
			continue
		}

		cfg.Routers = append(cfg.Routers, &RouterConfig{
			MyASN:        localASN,
			RouterID:     "10.255.0.0",
			VRF:          routerVRF,
			Neighbors:    neighbors,
			IPV4Prefixes: prefixes,
		})
	}

	cfg.ExtraConfig = extra.String()
	return cfg
}

func vrfName(vrf int) string { return fmt.Sprintf("cudn-%d", vrf) }
