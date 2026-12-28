// SPDX-License-Identifier:Apache-2.0

package controller

import (
	"net"
	"runtime"
	"testing"

	"github.com/metallb/frr-k8s/internal/scaletest"
)

// benchWorkloads is a ladder from a size that runs in seconds to the reference
// workload, so a regression shows up as a change in shape and not only in the
// largest point.
var benchWorkloads = []scaletest.Workload{
	// Networks advertised from the default VRF: all of a node's objects fold
	// onto the same router and the same neighbors.
	scaletest.NetworkDensity.Scaled(12, 40),   // 480
	scaletest.NetworkDensity.Scaled(12, 100),  // 1,200
	scaletest.NetworkDensity.Scaled(12, 400),  // 4,800
	scaletest.NetworkDensity.Scaled(60, 2000), // 120,000, half the reference's nodes
	scaletest.NetworkDensity,                  // 240,000, the reference

	// Networks advertised from their own VRF, for comparison: a router with
	// its own neighbors per network, and nothing folded together.
	scaletest.NetworkDensityPerVRF.Scaled(12, 400),
	scaletest.NetworkDensityPerVRF,

	// The reference with one neighbor instead of a pair. The neighbor count is
	// an assumption of the model, so this point exists to bound how much it
	// matters.
	scaletest.NetworkDensitySinglePeer,
}

func eachWorkload(b *testing.B, run func(b *testing.B, w scaletest.Workload)) {
	b.Helper()
	for _, w := range benchWorkloads {
		b.Run(w.String(), func(b *testing.B) { run(b, w) })
	}
}

// BenchmarkConfigsForNode measures the per-reconcile scan of every cached
// configuration to find the ones selecting this node.
func BenchmarkConfigsForNode(b *testing.B) {
	eachWorkload(b, func(b *testing.B, w scaletest.Workload) {
		configs := scaletest.FRRConfigurations(w)
		labels := scaletest.NodeLabels(w.Nodes / 2)

		b.ReportAllocs()
		for b.Loop() {
			matching, err := configsForNode(configs, labels)
			if err != nil {
				b.Fatal(err)
			}
			if len(matching) != w.NetworksPerNode {
				b.Fatalf("expected %d matching configurations, got %d", w.NetworksPerNode, len(matching))
			}
		}
	})
}

// BenchmarkAPIToFRR measures the merge of one node's configurations into the
// FRR config, with the scan already done. This is the work Validate repeats on
// every admission.
func BenchmarkAPIToFRR(b *testing.B) {
	eachWorkload(b, func(b *testing.B, w scaletest.Workload) {
		resources := ClusterResources{FRRConfigs: scaletest.FRRConfigurationsForNode(w, 0)}

		b.ReportAllocs()
		for b.Loop() {
			cfg, err := apiToFRR(resources, []net.IPNet{})
			if err != nil {
				b.Fatal(err)
			}
			if len(cfg.Routers) != w.RoutersPerNode() {
				b.Fatalf("expected %d routers, got %d", w.RoutersPerNode(), len(cfg.Routers))
			}
		}
	})
}

// BenchmarkReconcilePipeline measures scan and merge together, which is what a
// reconcile does between an event arriving and the config reaching the
// debouncer.
func BenchmarkReconcilePipeline(b *testing.B) {
	eachWorkload(b, func(b *testing.B, w scaletest.Workload) {
		configs := scaletest.FRRConfigurations(w)
		labels := scaletest.NodeLabels(w.Nodes / 2)

		b.ReportAllocs()
		for b.Loop() {
			matching, err := configsForNode(configs, labels)
			if err != nil {
				b.Fatal(err)
			}
			if _, err := apiToFRR(ClusterResources{FRRConfigs: matching}, []net.IPNet{}); err != nil {
				b.Fatal(err)
			}
		}
	})
}

// BenchmarkCacheFootprint reports the heap cost of the informer cache contents.
//
// The daemon caches every FRRConfiguration in the namespace, not only the ones
// selecting its node, so B/config multiplied by the object count is the floor
// for the cache of a single daemon. It is a floor and not the whole cost:
// client-go holds the objects in a threadsafe store with its own indices, and
// the watch decoder's buffers are not counted here.
func BenchmarkCacheFootprint(b *testing.B) {
	eachWorkload(b, func(b *testing.B, w scaletest.Workload) {
		retained := retainedBytes(func() any { return scaletest.FRRConfigurations(w) })
		count := w.Configurations()

		b.ReportMetric(float64(retained)/float64(count), "B/config")
		b.ReportMetric(float64(retained)/(1<<20), "MB/daemon")

		b.ReportAllocs()
		for b.Loop() {
			runtime.KeepAlive(scaletest.FRRConfigurations(w))
		}
	})
}

// retainedBytes is the live heap growth caused by holding what build returns.
// Both collections run with the result unreachable and reachable respectively,
// so the difference excludes the garbage build itself produced.
func retainedBytes(build func() any) uint64 {
	var before, after runtime.MemStats

	runtime.GC()
	runtime.GC()
	runtime.ReadMemStats(&before)

	held := build()

	runtime.GC()
	runtime.GC()
	runtime.ReadMemStats(&after)
	runtime.KeepAlive(held)

	if after.HeapAlloc < before.HeapAlloc {
		return 0
	}
	return after.HeapAlloc - before.HeapAlloc
}

// TestCacheFootprintReport prints the cache cost of every workload in the
// ladder. It asserts nothing: it is the measurement to size the daemon's memory
// request and limit against, in place of an assumed cost per object.
func TestCacheFootprintReport(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping scale measurement")
	}
	for _, w := range benchWorkloads {
		retained := retainedBytes(func() any { return scaletest.FRRConfigurations(w) })
		perConfig := float64(retained) / float64(w.Configurations())
		t.Logf("%-34s %8.0f B/config %8.1f MB total", w, perConfig, float64(retained)/(1<<20))
	}
}
