// SPDX-License-Identifier:Apache-2.0

package controller

import (
	"context"
	"io"
	"testing"

	frrk8sv1beta1 "github.com/metallb/frr-k8s/api/v1beta1"
	"github.com/metallb/frr-k8s/internal/logging"
	"github.com/prometheus/client_golang/prometheus/testutil"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func TestConfigurationCountMetrics(t *testing.T) {
	const namespace = "frr-k8s-system"

	if err := logging.InitWithWriter(io.Discard); err != nil {
		t.Fatal(err)
	}

	node := &corev1.Node{ObjectMeta: metav1.ObjectMeta{
		Name:   "node-a",
		Labels: map[string]string{corev1.LabelHostname: "node-a"},
	}}
	configFor := func(name, hostname string) *frrk8sv1beta1.FRRConfiguration {
		return &frrk8sv1beta1.FRRConfiguration{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: namespace},
			Spec: frrk8sv1beta1.FRRConfigurationSpec{
				NodeSelector: metav1.LabelSelector{MatchLabels: map[string]string{corev1.LabelHostname: hostname}},
			},
		}
	}
	invalid := configFor("invalid", "node-a")
	invalid.Spec.NodeSelector.MatchExpressions = []metav1.LabelSelectorRequirement{{Key: "zone", Operator: "Unknown"}}

	tests := []struct {
		name         string
		objects      []client.Object
		wantErr      bool
		wantCached   float64
		wantSelected float64
	}{
		{
			name:         "configurations for this node and for others",
			objects:      []client.Object{node, configFor("a1", "node-a"), configFor("a2", "node-a"), configFor("b1", "node-b")},
			wantCached:   3,
			wantSelected: 2,
		},
		{
			name:         "no configuration",
			objects:      []client.Object{node},
			wantCached:   0,
			wantSelected: 0,
		},
		{
			// Nothing is applied, so nothing is selected.
			name:         "a configuration with an invalid selector",
			objects:      []client.Object{node, configFor("a1", "node-a"), invalid},
			wantErr:      true,
			wantCached:   2,
			wantSelected: 0,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			scheme := runtime.NewScheme()
			if err := corev1.AddToScheme(scheme); err != nil {
				t.Fatal(err)
			}
			if err := frrk8sv1beta1.AddToScheme(scheme); err != nil {
				t.Fatal(err)
			}
			// Start from values no case expects, to see that each reconcile sets both.
			configsCached.Set(-1)
			configsSelected.Set(-1)

			r := &FRRConfigurationReconciler{
				Client:          fake.NewClientBuilder().WithScheme(scheme).WithObjects(tc.objects...).Build(),
				FRRHandler:      &fakeFRR{},
				NodeName:        "node-a",
				Namespace:       namespace,
				ReloadStatus:    func() {},
				DefaultLogLevel: logging.LevelInfo,
			}

			_, err := r.Reconcile(context.Background(), ctrl.Request{
				NamespacedName: types.NamespacedName{Name: frrConfigurationReconcileName, Namespace: namespace},
			})
			if (err != nil) != tc.wantErr {
				t.Fatalf("expected error: %v, got %v", tc.wantErr, err)
			}

			if got := testutil.ToFloat64(configsCached); got != tc.wantCached {
				t.Errorf("expected %v cached configurations, got %v", tc.wantCached, got)
			}
			if got := testutil.ToFloat64(configsSelected); got != tc.wantSelected {
				t.Errorf("expected %v selected configurations, got %v", tc.wantSelected, got)
			}
		})
	}
}
