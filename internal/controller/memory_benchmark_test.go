// SPDX-License-Identifier:Apache-2.0

package controller

import (
	"testing"

	"github.com/metallb/frr-k8s/internal/scaletest"
)

// BenchmarkConfigsForNodeThreeThousandNodes covers the opposite shape to the
// network density workload: many nodes with a couple of configurations each,
// rather than fewer nodes with a configuration per network. See
// BenchmarkConfigsForNode in pipeline_benchmark_test.go for the latter.
func BenchmarkConfigsForNodeThreeThousandNodes(b *testing.B) {
	workload := scaletest.NetworkDensity.Scaled(3000, 2)
	configs := scaletest.FRRConfigurations(workload)
	nodeLabels := scaletest.NodeLabels(1500)

	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		matching, err := configsForNode(configs, nodeLabels)
		if err != nil {
			b.Fatal(err)
		}
		if len(matching) != workload.NetworksPerNode {
			b.Fatalf("expected %d matching configurations, got %d", workload.NetworksPerNode, len(matching))
		}
	}
}
