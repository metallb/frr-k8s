// SPDX-License-Identifier:Apache-2.0

package main

import (
	"testing"

	frrk8sv1beta1 "github.com/metallb/frr-k8s/api/v1beta1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func TestCacheDropsManagedFields(t *testing.T) {
	opts := cacheOptions("frr-k8s-system", "node-a")
	if opts.DefaultTransform == nil {
		t.Fatal("expected the cache to transform the objects it stores")
	}

	cfg := &frrk8sv1beta1.FRRConfiguration{
		ObjectMeta: metav1.ObjectMeta{
			Name:          "cfg",
			Labels:        map[string]string{"key": "value"},
			ManagedFields: []metav1.ManagedFieldsEntry{{Manager: "writer"}},
		},
		Spec: frrk8sv1beta1.FRRConfigurationSpec{
			BGP: frrk8sv1beta1.BGPConfig{Routers: []frrk8sv1beta1.Router{{ASN: 65000}}},
		},
	}

	out, err := opts.DefaultTransform(cfg)
	if err != nil {
		t.Fatalf("transform failed: %v", err)
	}
	stored, ok := out.(*frrk8sv1beta1.FRRConfiguration)
	if !ok {
		t.Fatalf("expected an FRRConfiguration, got %T", out)
	}
	if len(stored.ManagedFields) != 0 {
		t.Errorf("expected no managed fields, got %d", len(stored.ManagedFields))
	}
	if stored.Labels["key"] != "value" || len(stored.Spec.BGP.Routers) != 1 {
		t.Errorf("expected labels and spec to be kept, got %+v", stored)
	}
}

func TestCacheTransformKeepsUnknownObjects(t *testing.T) {
	opts := cacheOptions("frr-k8s-system", "node-a")

	// Informers also hand over tombstones and other values that are not API objects.
	in := "not an object"
	out, err := opts.DefaultTransform(in)
	if err != nil {
		t.Fatalf("transform failed: %v", err)
	}
	if out != in {
		t.Errorf("expected the value unchanged, got %v", out)
	}
}

func TestCacheIsScopedToNamespaceAndNode(t *testing.T) {
	opts := cacheOptions("frr-k8s-system", "node-a")

	for obj, want := range map[string]string{
		"FRRConfiguration": "metadata.namespace=frr-k8s-system",
		"Secret":           "metadata.namespace=frr-k8s-system",
		"Node":             "metadata.name=node-a",
		"FRRNodeState":     "metadata.name=node-a",
	} {
		found := false
		for key, byObject := range opts.ByObject {
			var kind string
			switch key.(type) {
			case *frrk8sv1beta1.FRRConfiguration:
				kind = "FRRConfiguration"
			case *corev1.Secret:
				kind = "Secret"
			case *corev1.Node:
				kind = "Node"
			case *frrk8sv1beta1.FRRNodeState:
				kind = "FRRNodeState"
			}
			if kind != obj {
				continue
			}
			found = true
			if got := byObject.Field.String(); got != want {
				t.Errorf("%s: expected field selector %q, got %q", obj, want, got)
			}
		}
		if !found {
			t.Errorf("%s: expected a cache scope", obj)
		}
	}
}
