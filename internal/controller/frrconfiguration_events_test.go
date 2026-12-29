// SPDX-License-Identifier:Apache-2.0

package controller

import (
	"context"
	"testing"

	frrk8sv1beta1 "github.com/metallb/frr-k8s/api/v1beta1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func TestConfigurationEventsOfOtherNodesAreSkipped(t *testing.T) {
	const namespace = "frr-k8s-system"

	thisNode := &corev1.Node{ObjectMeta: metav1.ObjectMeta{
		Name:   "node-a",
		Labels: map[string]string{corev1.LabelHostname: "node-a", "zone": "east"},
	}}

	hostname := func(name string) metav1.LabelSelector {
		return metav1.LabelSelector{MatchLabels: map[string]string{corev1.LabelHostname: name}}
	}
	zoneIn := func(zones ...string) metav1.LabelSelector {
		return metav1.LabelSelector{MatchExpressions: []metav1.LabelSelectorRequirement{
			{Key: "zone", Operator: metav1.LabelSelectorOpIn, Values: zones},
		}}
	}

	tests := []struct {
		name     string
		selector metav1.LabelSelector
		nodes    []client.Object
		enqueued bool
	}{
		{
			name:     "selects this node by hostname",
			selector: hostname("node-a"),
			nodes:    []client.Object{thisNode},
			enqueued: true,
		},
		{
			name:     "selects another node by hostname",
			selector: hostname("node-b"),
			nodes:    []client.Object{thisNode},
			enqueued: false,
		},
		{
			name:     "selects every node",
			selector: metav1.LabelSelector{},
			nodes:    []client.Object{thisNode},
			enqueued: true,
		},
		{
			name:     "selects this node by expression",
			selector: zoneIn("east", "north"),
			nodes:    []client.Object{thisNode},
			enqueued: true,
		},
		{
			name:     "selects other nodes by expression",
			selector: zoneIn("west"),
			nodes:    []client.Object{thisNode},
			enqueued: false,
		},
		{
			// The reconcile is what reports an invalid selector, so it has to run.
			name: "has an invalid selector",
			selector: metav1.LabelSelector{MatchExpressions: []metav1.LabelSelectorRequirement{
				{Key: "zone", Operator: "Unknown"},
			}},
			nodes:    []client.Object{thisNode},
			enqueued: true,
		},
		{
			// Without the node there is nothing to compare with, so do not skip.
			name:     "arrives before the node is known",
			selector: hostname("node-b"),
			nodes:    nil,
			enqueued: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			scheme := runtime.NewScheme()
			if err := corev1.AddToScheme(scheme); err != nil {
				t.Fatal(err)
			}
			r := &FRRConfigurationReconciler{
				Client:   fake.NewClientBuilder().WithScheme(scheme).WithObjects(tc.nodes...).Build(),
				NodeName: "node-a",
			}
			cfg := &frrk8sv1beta1.FRRConfiguration{
				ObjectMeta: metav1.ObjectMeta{Name: "cfg", Namespace: namespace},
				Spec:       frrk8sv1beta1.FRRConfigurationSpec{NodeSelector: tc.selector},
			}

			got := r.reconcileRequestForOwnFRRConfiguration(context.Background(), cfg)

			if !tc.enqueued {
				if len(got) != 0 {
					t.Fatalf("expected no request, got %v", got)
				}
				return
			}
			want := types.NamespacedName{Name: frrConfigurationReconcileName, Namespace: namespace}
			if len(got) != 1 || got[0].NamespacedName != want {
				t.Fatalf("expected one request for %v, got %v", want, got)
			}
		})
	}
}
