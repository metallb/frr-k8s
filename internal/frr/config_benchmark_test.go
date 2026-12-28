// SPDX-License-Identifier:Apache-2.0

package frr

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/metallb/frr-k8s/internal/ipfamily"
)

// networkCounts is the ladder of networks a node advertises. The last point is
// the reference workload of 2000 networks on every node.
var networkCounts = []int{40, 100, 400, 2000}

// shapes are the two use cases of internal/scaletest, told apart by which
// router a network is advertised from.
var shapes = []struct {
	name   string
	perVRF bool
}{
	{"pervrf", true},      // each network from a router in its own VRF
	{"defaultvrf", false}, // every network from the default VRF router
}

// BenchmarkTemplateConfig measures rendering the merged config to frr.conf,
// the last step before the file reaches the reloader.
func BenchmarkTemplateConfig(b *testing.B) {
	for _, shape := range shapes {
		for _, networks := range networkCounts {
			b.Run(fmt.Sprintf("%s/networks=%d", shape.name, networks), func(b *testing.B) {
				cfg := benchConfig(networks, shape.perVRF)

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

// maxBytesPerNetwork bounds how much frr.conf one network may render to. It
// guards against the template growing silently: at the reference workload's
// 2000 networks every extra 100 B per network is another 200 KB of config to
// write, diff and reload. Raise it deliberately, with the reason.
const maxBytesPerNetwork = 3000

// etcdMaxRequestBytes is etcd's default --max-request-bytes, the ceiling a
// single object write has to stay under.
const etcdMaxRequestBytes = 1536 * 1024

// TestRenderedConfigSize measures the rendered frr.conf across the network
// ladder and compares it with the etcd object limit.
//
// FRRNodeState.runningConfig carries the node's whole running config in a CR
// status (api/v1beta1/frr_node_state_types.go), so past that limit the status
// update fails permanently rather than slowly.
//
// What is measured here is the file frr-k8s renders, not what that status
// holds. The status holds the running config FRR reports back, which FRR
// writes in its own form: repeated raw stanzas collapse, for one. The two
// sizes differ, so the crossing point logged here is an estimate of where the
// status stops fitting and not the exact count.
//
// The breach is a known unfixed defect, so the test reports it instead of
// failing on it; what it does enforce is maxBytesPerNetwork, which catches the
// template getting more expensive.
func TestRenderedConfigSize(t *testing.T) {
	for _, shape := range shapes {
		for _, networks := range networkCounts {
			out, err := templateConfig(benchConfig(networks, shape.perVRF))
			if err != nil {
				t.Fatalf("%s networks=%d: %v", shape.name, networks, err)
			}

			size := len(out)
			perNetwork := float64(size) / float64(networks)
			t.Logf("%-11s networks=%-5d rendered %8d B (%5.1f%% of the %d B etcd limit), %6.0f B/network",
				shape.name, networks, size, 100*float64(size)/etcdMaxRequestBytes, etcdMaxRequestBytes, perNetwork)

			if size >= etcdMaxRequestBytes {
				t.Logf("  ^ the rendered file is over the etcd limit, which it reaches at roughly %.0f networks. "+
					"Expect FRRNodeState.runningConfig to stop fitting near that count.", etcdMaxRequestBytes/perNetwork)
			}

			if perNetwork > maxBytesPerNetwork {
				t.Errorf("%s networks=%d: %.0f B/network exceeds the %d B budget",
					shape.name, networks, perNetwork, maxBytesPerNetwork)
			}
		}
	}
}

// benchConfig builds the merged config for one node advertising the given
// number of networks, as apiToFRR would produce it.
//
// The perVRF argument selects between the two use cases of internal/scaletest.
// With it, each network has its own router, with its own neighbors, in its own
// VRF. Without it, every network is advertised from the default VRF router,
// which imports each network's VRF, and each network adds a router in its VRF
// that imports the default one.
//
// This mirrors internal/scaletest by hand rather than importing it, because
// that package builds API types and this one needs the merged FRR types. Keep
// the two in step: a change to the routers, the neighbor count or the prefix
// count there belongs here too.
func benchConfig(networks int, perVRF bool) *Config {
	const (
		localASN            = 64512
		peerASN             = "64513"
		routerID            = "10.255.0.0"
		prefixesPerNetwork  = 1
		neighborsPerNetwork = 2 // a pair of routers, matching scaletest.NetworkDensity
	)

	cfg := &Config{
		Hostname: "worker-0",
		Loglevel: "informational",
		Routers:  make([]*RouterConfig, 0, networks+1),
	}

	// The raw "allowas-in origin" stanza every generated configuration
	// carries. frr-k8s concatenates them without deduplicating, so the merged
	// config carries one copy per network.
	var extra strings.Builder

	var defaultRouter *RouterConfig
	if !perVRF {
		// All of the node's objects name this router and these neighbors, so
		// every network's prefix and import accumulate on them below.
		defaultRouter = &RouterConfig{
			MyASN:    localASN,
			RouterID: routerID,
		}
		for peer := range neighborsPerNetwork {
			defaultRouter.Neighbors = append(defaultRouter.Neighbors, &NeighborConfig{
				IPFamily:    ipfamily.IPv4,
				Name:        fmt.Sprintf("%s@192.168.255.%d", peerASN, peer+1),
				ASN:         peerASN,
				Addr:        fmt.Sprintf("192.168.255.%d", peer+1),
				AlwaysBlock: []IncomingFilter{},
			})
		}
		cfg.Routers = append(cfg.Routers, defaultRouter)
	}

	for _, network := range inNameOrder(networks) {
		prefixes := make([]string, 0, prefixesPerNetwork)
		for i := range prefixesPerNetwork {
			n := network*prefixesPerNetwork + i
			prefixes = append(prefixes, fmt.Sprintf("10.%d.%d.0/24", n/256, n%256))
		}
		vrf := vrfName(network)

		if !perVRF {
			defaultRouter.IPV4Prefixes = append(defaultRouter.IPV4Prefixes, prefixes...)
			defaultRouter.ImportVRFs = append(defaultRouter.ImportVRFs, vrf)
			for _, n := range defaultRouter.Neighbors {
				n.Outgoing.PrefixesV4 = append(n.Outgoing.PrefixesV4, prefixes...)
			}
			// The router that leaks the default VRF into the network's VRF.
			cfg.Routers = append(cfg.Routers, &RouterConfig{
				MyASN:      localASN,
				RouterID:   routerID,
				VRF:        vrf,
				ImportVRFs: []string{"default"},
			})

			fmt.Fprintf(&extra, "router bgp %d\n", localASN)
			extra.WriteString(" address-family ipv4 unicast\n")
			for _, n := range defaultRouter.Neighbors {
				fmt.Fprintf(&extra, "  neighbor %s allowas-in origin\n", n.Addr)
			}
			extra.WriteString(" exit-address-family\nexit\n!\n\n")
			continue
		}

		neighbors := make([]*NeighborConfig, 0, neighborsPerNetwork)
		for peer := range neighborsPerNetwork {
			n := network*neighborsPerNetwork + peer
			addr := fmt.Sprintf("192.168.%d.%d", n/254, n%254+1)
			neighbors = append(neighbors, &NeighborConfig{
				IPFamily:    ipfamily.IPv4,
				Name:        fmt.Sprintf("%s@%s", peerASN, addr),
				ASN:         peerASN,
				Addr:        addr,
				VRFName:     vrf,
				Outgoing:    AllowedOut{PrefixesV4: prefixes},
				AlwaysBlock: []IncomingFilter{},
			})
		}

		fmt.Fprintf(&extra, "router bgp %d vrf %s\n", localASN, vrf)
		extra.WriteString(" address-family ipv4 unicast\n")
		for _, n := range neighbors {
			fmt.Fprintf(&extra, "  neighbor %s allowas-in origin\n", n.Addr)
		}
		extra.WriteString(" exit-address-family\nexit\n!\n\n")

		// apiToFRR orders a router's neighbors by address, as text.
		slices.SortFunc(neighbors, func(a, b *NeighborConfig) int {
			return strings.Compare(a.Addr, b.Addr)
		})

		cfg.Routers = append(cfg.Routers, &RouterConfig{
			MyASN:        localASN,
			RouterID:     routerID,
			VRF:          vrf,
			Neighbors:    neighbors,
			IPV4Prefixes: prefixes,
		})
	}

	if defaultRouter != nil {
		// apiToFRR hands over these lists ordered.
		slices.Sort(defaultRouter.IPV4Prefixes)
		slices.Sort(defaultRouter.ImportVRFs)
		for _, n := range defaultRouter.Neighbors {
			slices.Sort(n.Outgoing.PrefixesV4)
		}
	}

	cfg.ExtraConfig = extra.String()
	return cfg
}

func vrfName(network int) string { return fmt.Sprintf("vrf-%d", network) }

// inNameOrder returns the network indexes ordered the way their names sort,
// which is the order apiToFRR hands routers and raw stanzas over in.
func inNameOrder(networks int) []int {
	res := make([]int, networks)
	for i := range res {
		res[i] = i
	}
	slices.SortFunc(res, func(a, b int) int {
		return strings.Compare(strconv.Itoa(a), strconv.Itoa(b))
	})
	return res
}
