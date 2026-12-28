// SPDX-License-Identifier:Apache-2.0

package webhooks

import (
	"testing"

	"github.com/metallb/frr-k8s/api/v1beta1"
	"github.com/metallb/frr-k8s/internal/controller"
	"github.com/metallb/frr-k8s/internal/scaletest"
	corev1 "k8s.io/api/core/v1"
)

func BenchmarkValidateConfig(b *testing.B) {
	benchmarkValidateConfig(b, scaletest.NetworkDensity.Scaled(100, 20))
}

// BenchmarkValidateConfigLargeCluster covers clusters with more distinct
// per-node selectors than a small selector cache can hold, where every
// admission scans the selectors of all existing configurations.
func BenchmarkValidateConfigLargeCluster(b *testing.B) {
	benchmarkValidateConfig(b, scaletest.NetworkDensity.Scaled(1000, 3))
}

// BenchmarkValidateConfigNetworkDensity is the reference workload: 120 nodes,
// each with a configuration per network, 2000 of them. The two benchmarks above
// hold the total near 3000 and vary the node count, which is what sizing the
// selector cache needed. Here the admitted object joins the 2000 that already
// select its node, so this is the case that moves when Validate's merge of
// those changes.
func BenchmarkValidateConfigNetworkDensity(b *testing.B) {
	benchmarkValidateConfig(b, scaletest.NetworkDensity)
}

// BenchmarkValidateConfigNetworkDensityHalfNodes is the reference workload on
// 60 nodes. The merge is the same and half as many objects are scanned, which
// separates the two costs.
func BenchmarkValidateConfigNetworkDensityHalfNodes(b *testing.B) {
	benchmarkValidateConfig(b, scaletest.NetworkDensity.Scaled(60, 2000))
}

func benchmarkValidateConfig(b *testing.B, w scaletest.Workload) {
	nodes := scaletest.Nodes(w.Nodes)
	configs := scaletest.FRRConfigurations(w)

	originalGetNodes := getNodes
	originalGetFRRConfigurations := getFRRConfigurations
	originalValidate := Validate

	defer func() {
		getNodes = originalGetNodes
		getFRRConfigurations = originalGetFRRConfigurations
		Validate = originalValidate
	}()

	getNodes = func() ([]corev1.Node, error) {
		return nodes, nil
	}

	getFRRConfigurations = func() (*v1beta1.FRRConfigurationList, error) {
		return &v1beta1.FRRConfigurationList{Items: configs}, nil
	}

	Validate = controller.Validate

	// An incoming configuration for one more network on the first node, which
	// is what every one of the rollout's admissions looks like.
	incoming := scaletest.FRRConfiguration(w, 0, w.NetworksPerNode)

	b.ReportAllocs()
	for b.Loop() {
		_, err := validateConfig(&incoming)
		if err != nil {
			b.Fatalf("validation failed: %v", err)
		}
	}
}
