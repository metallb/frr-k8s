// SPDX-License-Identifier:Apache-2.0

package controller

import (
	"testing"

	"github.com/metallb/frr-k8s/internal/scaletest"
)

// BenchmarkConfigsForNodeThreeThousandNodes covers the opposite shape to the
// CUDN density workload: many nodes with a couple of configurations each,
// rather than few nodes with a configuration per CUDN. See
// BenchmarkConfigsForNode in pipeline_benchmark_test.go for the latter.
func BenchmarkConfigsForNodeThreeThousandNodes(b *testing.B) {
	workload := scaletest.CUDNDensity.Scaled(3000, 2)
	configs := scaletest.FRRConfigurations(workload)
	nodeLabels := scaletest.NodeLabels(1500)

	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		matching, err := configsForNode(configs, nodeLabels)
		if err != nil {
			b.Fatal(err)
		}
		if len(matching) != workload.VRFsPerNode {
			b.Fatalf("expected %d matching configurations, got %d", workload.VRFsPerNode, len(matching))
		}
	}
}
