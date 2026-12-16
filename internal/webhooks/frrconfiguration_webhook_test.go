// SPDX-License-Identifier:Apache-2.0

package webhooks

import (
	"fmt"
	"testing"

	"github.com/go-kit/log"
	"github.com/google/go-cmp/cmp"
	"github.com/metallb/frr-k8s/api/v1beta1"
	v1core "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

const TestNamespace = "test-namespace"

var existingConfig = v1beta1.FRRConfiguration{
	ObjectMeta: metav1.ObjectMeta{
		Name:      "test-config",
		Namespace: TestNamespace,
	},
}

func TestValidateFRRConfiguration(t *testing.T) {
	Logger = log.NewNopLogger()
	toRestore := getFRRConfigurations
	toRestoreNodes := getNodes
	getNodes = func() ([]v1core.Node, error) {
		return []v1core.Node{
			{
				ObjectMeta: metav1.ObjectMeta{
					Name: "testnode",
					Labels: map[string]string{
						"mode": "test",
					},
				},
			},
		}, nil
	}

	defer func() {
		getFRRConfigurations = toRestore
		getNodes = toRestoreNodes
	}()

	tests := []struct {
		desc         string
		before       *v1beta1.FRRConfiguration
		config       *v1beta1.FRRConfiguration
		isNew        bool
		failValidate bool
		expected     *v1beta1.FRRConfigurationList
		warnings     []string
	}{
		{
			desc:   "Second config",
			before: &existingConfig,
			config: &v1beta1.FRRConfiguration{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test",
					Namespace: TestNamespace,
				},
			},
			isNew: true,
			expected: &v1beta1.FRRConfigurationList{
				Items: []v1beta1.FRRConfiguration{
					{
						ObjectMeta: metav1.ObjectMeta{
							Name:      "test-config",
							Namespace: TestNamespace,
						},
					},
					{
						ObjectMeta: metav1.ObjectMeta{
							Name:      "test",
							Namespace: TestNamespace,
						},
					},
				},
			},
		},
		{
			desc:   "Same, update",
			before: &existingConfig,
			config: &v1beta1.FRRConfiguration{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-config",
					Namespace: TestNamespace,
				},
			},
			isNew: false,
			expected: &v1beta1.FRRConfigurationList{
				Items: []v1beta1.FRRConfiguration{
					{
						ObjectMeta: metav1.ObjectMeta{
							Name:      "test-config",
							Namespace: TestNamespace,
						},
					},
				},
			},
		},
		{
			desc:   "Same, new",
			before: &existingConfig,
			config: &v1beta1.FRRConfiguration{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-config",
					Namespace: TestNamespace,
				},
			},
			isNew: true,
			expected: &v1beta1.FRRConfigurationList{
				Items: []v1beta1.FRRConfiguration{
					{
						ObjectMeta: metav1.ObjectMeta{
							Name:      "test-config",
							Namespace: TestNamespace,
						},
					},
				},
			},
			failValidate: true,
		},
		{
			desc: "Validation should fail if created with an invalid nodeSelector",
			config: &v1beta1.FRRConfiguration{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-config1",
					Namespace: TestNamespace,
				},
				Spec: v1beta1.FRRConfigurationSpec{
					NodeSelector: metav1.LabelSelector{
						MatchLabels: map[string]string{
							"app": "@",
						},
					},
				},
			},
			isNew:        true,
			expected:     nil,
			failValidate: true,
		},
		{
			desc: "return warning when enableGracefulRestart changes",
			before: &v1beta1.FRRConfiguration{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-config",
					Namespace: TestNamespace,
				},
				Spec: v1beta1.FRRConfigurationSpec{
					BGP: v1beta1.BGPConfig{
						Routers: []v1beta1.Router{
							{
								Neighbors: []v1beta1.Neighbor{
									{
										ASN:                   65002,
										EnableGracefulRestart: false,
									},
								},
							},
						},
					},
				},
			},
			config: &v1beta1.FRRConfiguration{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-config",
					Namespace: TestNamespace,
				},
				Spec: v1beta1.FRRConfigurationSpec{
					BGP: v1beta1.BGPConfig{
						Routers: []v1beta1.Router{
							{
								Neighbors: []v1beta1.Neighbor{
									{
										ASN:                   65002,
										EnableGracefulRestart: true,
									},
								},
							},
						},
					},
				},
			},
			isNew: false,
			expected: &v1beta1.FRRConfigurationList{
				Items: []v1beta1.FRRConfiguration{
					{
						ObjectMeta: metav1.ObjectMeta{
							Name:      "test-config",
							Namespace: TestNamespace,
						},
						Spec: v1beta1.FRRConfigurationSpec{
							BGP: v1beta1.BGPConfig{
								Routers: []v1beta1.Router{
									{
										Neighbors: []v1beta1.Neighbor{
											{
												ASN:                   65002,
												EnableGracefulRestart: true,
											},
										},
									},
								},
							},
						},
					},
				},
			},
			failValidate: false,
			warnings:     []string{"Graceful restart configuration changed, it will be available on the next restart"},
		},
		{
			desc:   "warning when disableMP is set",
			before: &existingConfig,
			config: &v1beta1.FRRConfiguration{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-config",
					Namespace: TestNamespace,
				},
				Spec: v1beta1.FRRConfigurationSpec{
					BGP: v1beta1.BGPConfig{
						Routers: []v1beta1.Router{
							{
								Neighbors: []v1beta1.Neighbor{
									{
										ASN:       65002,
										DisableMP: true,
									},
								},
							},
						},
					},
				},
			},
			isNew: true,
			expected: &v1beta1.FRRConfigurationList{
				Items: []v1beta1.FRRConfiguration{
					{
						ObjectMeta: metav1.ObjectMeta{
							Name:      "test-config",
							Namespace: TestNamespace,
						},
						Spec: v1beta1.FRRConfigurationSpec{
							BGP: v1beta1.BGPConfig{
								Routers: []v1beta1.Router{
									{
										Neighbors: []v1beta1.Neighbor{
											{
												ASN:       65002,
												DisableMP: true,
											},
										},
									},
								},
							},
						},
					},
				},
			},
			failValidate: false,
			warnings:     []string{"disableMP is deprecated, is ignored and will be removed in a future release"},
		},
		{
			desc:   "warning when a cleartext password is set",
			before: &existingConfig,
			config: &v1beta1.FRRConfiguration{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-config",
					Namespace: TestNamespace,
				},
				Spec: v1beta1.FRRConfigurationSpec{
					BGP: v1beta1.BGPConfig{
						Routers: []v1beta1.Router{
							{
								Neighbors: []v1beta1.Neighbor{
									{
										ASN:      65002,
										Address:  "192.168.111.1",
										Password: "password",
									},
								},
							},
						},
					},
				},
			},
			isNew: true,
			expected: &v1beta1.FRRConfigurationList{
				Items: []v1beta1.FRRConfiguration{
					{
						ObjectMeta: metav1.ObjectMeta{
							Name:      "test-config",
							Namespace: TestNamespace,
						},
						Spec: v1beta1.FRRConfigurationSpec{
							BGP: v1beta1.BGPConfig{
								Routers: []v1beta1.Router{
									{
										Neighbors: []v1beta1.Neighbor{
											{
												ASN:      65002,
												Address:  "192.168.111.1",
												Password: "password",
											},
										},
									},
								},
							},
						},
					},
				},
			},
			failValidate: false,
			warnings:     []string{cleartextPasswordWarning},
		},
		{
			desc:   "no warning when the password comes from a secret",
			before: &existingConfig,
			config: &v1beta1.FRRConfiguration{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-config",
					Namespace: TestNamespace,
				},
				Spec: v1beta1.FRRConfigurationSpec{
					BGP: v1beta1.BGPConfig{
						Routers: []v1beta1.Router{
							{
								Neighbors: []v1beta1.Neighbor{
									{
										ASN:            65002,
										Address:        "192.168.111.1",
										PasswordSecret: v1beta1.SecretReference{Name: "my-secret", Namespace: TestNamespace},
									},
								},
							},
						},
					},
				},
			},
			isNew: true,
			expected: &v1beta1.FRRConfigurationList{
				Items: []v1beta1.FRRConfiguration{
					{
						ObjectMeta: metav1.ObjectMeta{
							Name:      "test-config",
							Namespace: TestNamespace,
						},
						Spec: v1beta1.FRRConfigurationSpec{
							BGP: v1beta1.BGPConfig{
								Routers: []v1beta1.Router{
									{
										Neighbors: []v1beta1.Neighbor{
											{
												ASN:            65002,
												Address:        "192.168.111.1",
												PasswordSecret: v1beta1.SecretReference{Name: "my-secret", Namespace: TestNamespace},
											},
										},
									},
								},
							},
						},
					},
				},
			},
			failValidate: false,
			warnings:     nil,
		},
		{
			desc: "warning when an update sets a cleartext password on a later neighbor",
			before: &v1beta1.FRRConfiguration{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-config",
					Namespace: TestNamespace,
				},
			},
			config: cleartextPasswordOnLastNeighbor.DeepCopy(),
			isNew:  false,
			expected: &v1beta1.FRRConfigurationList{
				Items: []v1beta1.FRRConfiguration{*cleartextPasswordOnLastNeighbor.DeepCopy()},
			},
			failValidate: false,
			warnings:     []string{cleartextPasswordWarning},
		},
	}
	for _, test := range tests {
		t.Run(test.desc, func(t *testing.T) {
			var err error
			getFRRConfigurations = func() (*v1beta1.FRRConfigurationList, error) {
				return &v1beta1.FRRConfigurationList{
					Items: []v1beta1.FRRConfiguration{
						*test.before,
					},
				}, nil
			}
			mock := &mockValidator{}
			Validate = mock.Validate
			mock.forceError = test.failValidate

			var warnings []string

			if test.isNew {
				warnings, err = validateConfigCreate(test.config)
			} else {
				warnings, err = validateConfigUpdate(test.config)
			}
			if test.failValidate && err == nil {
				t.Fatalf("test %s failed, expecting error", test.desc)
			}
			if !test.failValidate && err != nil {
				t.Fatalf("test %s failed, unexpected error: %v", test.desc, err)
			}

			if !cmp.Equal(test.warnings, warnings) {
				t.Fatalf("admission warning message don't match: expected '%#v', got '%#v'", test.warnings, warnings)
			}

			if !cmp.Equal(test.expected, mock.configs) {
				t.Fatalf("test %s failed, %s", test.desc, cmp.Diff(test.expected, mock.configs))
			}
		})
	}
}

// TestSelectorCacheRetainsPerNodeSelectors checks that a cluster using one
// FRRConfiguration per node keeps every node selector cached. Each admission
// scans the selectors of all existing configurations, so a cache smaller than
// the number of distinct selectors misses on nearly every lookup.
func TestSelectorCacheRetainsPerNodeSelectors(t *testing.T) {
	selectorCache.Clear()
	t.Cleanup(selectorCache.Clear)

	const nodes = 1000
	for i := range nodes {
		nodeSelector := metav1.LabelSelector{
			MatchLabels: map[string]string{"kubernetes.io/hostname": fmt.Sprintf("node-%d", i)},
		}
		if _, err := getCachedSelector(nodeSelector); err != nil {
			t.Fatalf("failed to resolve selector for node-%d: %v", i, err)
		}
	}

	if got := selectorCache.Len(); got != nodes {
		t.Fatalf("selector cache holds %d selectors, want %d", got, nodes)
	}
}

var cleartextPasswordOnLastNeighbor = v1beta1.FRRConfiguration{
	ObjectMeta: metav1.ObjectMeta{
		Name:      "test-config",
		Namespace: TestNamespace,
	},
	Spec: v1beta1.FRRConfigurationSpec{
		BGP: v1beta1.BGPConfig{
			Routers: []v1beta1.Router{
				{
					Neighbors: []v1beta1.Neighbor{
						{ASN: 65002, Address: "192.168.111.1"},
					},
				},
				{
					VRF: "red",
					Neighbors: []v1beta1.Neighbor{
						{ASN: 65002, Address: "192.168.111.2"},
						{ASN: 65002, Address: "192.168.111.3", Password: "password"},
					},
				},
			},
		},
	},
}
