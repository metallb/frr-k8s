// SPDX-License-Identifier:Apache-2.0

package controller

import (
	"fmt"
	"net"
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"
	v1beta1 "github.com/metallb/frr-k8s/api/v1beta1"
	"github.com/metallb/frr-k8s/internal/community"
	"github.com/metallb/frr-k8s/internal/frr"
	"github.com/metallb/frr-k8s/internal/ipfamily"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/sets"
	"k8s.io/utils/ptr"
)

func TestMergeRouters(t *testing.T) {
	tests := []struct {
		name     string
		curr     *frr.RouterConfig
		toMerge  *frr.RouterConfig
		expected *frr.RouterConfig
		err      error
	}{
		{
			name: "Full - Multiple neigbors",
			curr: &frr.RouterConfig{
				MyASN:    65001,
				RouterID: "192.0.2.1",
				VRF:      "",
				Neighbors: []*frr.NeighborConfig{
					{
						IPFamily: ipfamily.IPv4,
						Name:     "65040@192.0.1.20",
						ASN:      "65040",
						Addr:     "192.0.1.20",
						Outgoing: frr.AllowedOut{
							PrefixesV4: []string{"192.0.2.0/24", "192.0.3.0/24"},
							PrefixesV6: []string{"2001:db8::/64"},
							CommunityPrefixesModifiers: []frr.CommunityPrefixList{
								communityPrefixListFor("65040@192.0.1.20", "10:100", "ip", []string{"192.0.2.0/24"}),
								communityPrefixListFor("65040@192.0.1.20", "10:102", "ip", []string{"192.0.2.0/24"}),
								communityPrefixListFor("65040@192.0.1.20", "10:108", "ip", []string{"192.0.2.0/24"}),
								communityPrefixListFor("65040@192.0.1.20", "large:123:456:7890", "ip", []string{"192.0.2.0/24"}),
								communityPrefixListFor("65040@192.0.1.20", "large:123:456:7890", "ipv6", []string{"2001:db8::/64"}),
							},
							LocalPrefPrefixesModifiers: []frr.LocalPrefPrefixList{},
							AsPathPrependPrefixesModifiers: []frr.AsPathPrependPrefixList{
								asPathPrependPrefixListFor("65040@192.0.1.20", "65001", 1, "ip", []string{"192.0.2.0/24"}),
								asPathPrependPrefixListFor("65040@192.0.1.20", "65001", 1, "ipv6", []string{"2001:db8::/64"}),
							},
						},
						Incoming: frr.AllowedIn{
							All: false,
							PrefixesV4: []frr.IncomingFilter{
								{IPFamily: "ipv4", Prefix: "192.0.10.0/24"},
								{IPFamily: "ipv4", Prefix: "192.0.11.0/24"},
							},
							PrefixesV6: []frr.IncomingFilter{
								{IPFamily: "ipv6", Prefix: "2001:ee8::/64"},
							},
						},
					},
					{
						IPFamily: ipfamily.IPv4,
						Name:     "65040@192.0.1.21",
						ASN:      "65040",
						Addr:     "192.0.1.21",
						Outgoing: frr.AllowedOut{
							PrefixesV4: []string{"192.0.2.0/24", "192.0.3.0/24"},
							PrefixesV6: []string{"2001:db8::/64"},
							CommunityPrefixesModifiers: []frr.CommunityPrefixList{
								communityPrefixListFor("65040@192.0.1.21", "10:100", "ip", []string{"192.0.2.0/24"}),
								communityPrefixListFor("65040@192.0.1.21", "10:102", "ip", []string{"192.0.2.0/24"}),
								communityPrefixListFor("65040@192.0.1.21", "10:108", "ip", []string{"192.0.2.0/24"}),
								communityPrefixListFor("65040@192.0.1.21", "large:123:456:7890", "ip", []string{"192.0.2.0/24"}),
								communityPrefixListFor("65040@192.0.1.21", "10:108", "ipv6", []string{"2001:db8::/64"}),
							},
							LocalPrefPrefixesModifiers: []frr.LocalPrefPrefixList{},
						},
						Incoming: frr.AllowedIn{
							All: false,
							PrefixesV4: []frr.IncomingFilter{
								{IPFamily: "ipv4", Prefix: "192.0.10.0/24"},
								{IPFamily: "ipv4", Prefix: "192.0.11.0/24"},
							},
							PrefixesV6: []frr.IncomingFilter{
								{IPFamily: "ipv6", Prefix: "2001:ee8::/64"},
							},
						},
					},
					{
						IPFamily: ipfamily.IPv4,
						Name:     "65040@192.0.1.22",
						ASN:      "65040",
						Addr:     "192.0.1.22",
						Outgoing: frr.AllowedOut{
							PrefixesV4: []string{"192.0.2.0/24", "192.0.3.0/24"},
							PrefixesV6: []string{"2001:db8::/64"},
							CommunityPrefixesModifiers: []frr.CommunityPrefixList{
								communityPrefixListFor("65040@192.0.1.22", "10:100", "ip", []string{"192.0.2.0/24"}),
								communityPrefixListFor("65040@192.0.1.22", "10:102", "ip", []string{"192.0.2.0/24"}),
								communityPrefixListFor("65040@192.0.1.22", "10:108", "ip", []string{"192.0.2.0/24"}),
								communityPrefixListFor("65040@192.0.1.22", "large:123:456:7890", "ip", []string{"192.0.2.0/24"}),
								communityPrefixListFor("65040@192.0.1.22", "10:108", "ipv6", []string{"2001:db8::/64"}),
							},
							LocalPrefPrefixesModifiers: []frr.LocalPrefPrefixList{},
						},
						Incoming: frr.AllowedIn{
							All: false,
							PrefixesV4: []frr.IncomingFilter{
								{IPFamily: "ipv4", Prefix: "192.0.10.0/24"},
								{IPFamily: "ipv4", Prefix: "192.0.11.0/24"},
							},
							PrefixesV6: []frr.IncomingFilter{
								{IPFamily: "ipv6", Prefix: "2001:ee8::/64"},
							},
						},
					},
				},
				IPV4Prefixes: []string{"192.0.2.0/24"},
				IPV6Prefixes: []string{"2001:db8::/64"},
			},
			toMerge: &frr.RouterConfig{
				MyASN:        65001,
				RouterID:     "192.0.2.1",
				VRF:          "",
				IPV4Prefixes: []string{"192.0.3.0/24", "192.0.4.0/24"},
				IPV6Prefixes: []string{"2001:db9::/64"},
				Neighbors: []*frr.NeighborConfig{
					{
						IPFamily: ipfamily.IPv4,
						Name:     "65040@192.0.1.20",
						ASN:      "65040",
						Addr:     "192.0.1.20",
						Outgoing: frr.AllowedOut{
							PrefixesV4: []string{"192.0.2.0/24", "192.0.3.0/24", "192.0.4.0/24"},
							PrefixesV6: []string{"2001:db8::/64", "2001:db9::/64"},
							CommunityPrefixesModifiers: []frr.CommunityPrefixList{
								communityPrefixListFor("65040@192.0.1.20", "20:200", "ip", []string{"192.0.2.0/24"}),
								communityPrefixListFor("65040@192.0.1.20", "20:200", "ipv6", []string{"2001:db8::/64"}),

								communityPrefixListFor("65040@192.0.1.20", "large:123:456:7892", "ip", []string{"192.0.2.0/24"}),
								communityPrefixListFor("65040@192.0.1.20", "large:123:456:7890", "ipv6", []string{"2001:db8::/64"}),
							},
							LocalPrefPrefixesModifiers: []frr.LocalPrefPrefixList{
								localPrefPrefixListFor("65040@192.0.1.20", 150, "ip", []string{"192.0.3.0/24"}),
								localPrefPrefixListFor("65040@192.0.1.20", 200, "ipv6", []string{"2001:db8::/64"}),
							},
							AsPathPrependPrefixesModifiers: []frr.AsPathPrependPrefixList{
								asPathPrependPrefixListFor("65040@192.0.1.20", "65001", 1, "ip", []string{"192.0.4.0/24"}),
								asPathPrependPrefixListFor("65040@192.0.1.20", "65001", 1, "ipv6", []string{"2001:db8::/64"}),
							},
						},
						Incoming: frr.AllowedIn{
							All: false,
							PrefixesV4: []frr.IncomingFilter{
								{IPFamily: "ipv4", Prefix: "192.0.10.0/24"},
								{IPFamily: "ipv4", Prefix: "192.0.12.0/24"},
							},
							PrefixesV6: []frr.IncomingFilter{
								{IPFamily: "ipv6", Prefix: "2001:ee9::/64"},
							},
						},
					},
					{
						IPFamily: ipfamily.IPv4,
						Name:     "65040@192.0.1.21",
						ASN:      "65040",
						Addr:     "192.0.1.21",
						Outgoing: frr.AllowedOut{
							PrefixesV4: []string{"192.0.2.0/24", "192.0.3.0/24", "192.0.4.0/24"},
							PrefixesV6: []string{"2001:db8::/64", "2001:db9::/64"},
							CommunityPrefixesModifiers: []frr.CommunityPrefixList{
								communityPrefixListFor("65040@192.0.1.21", "20:200", "ip", []string{"192.0.2.0/24"}),
								communityPrefixListFor("65040@192.0.1.21", "large:123:456:7892", "ip", []string{"192.0.2.0/24"}),

								communityPrefixListFor("65040@192.0.1.21", "20:200", "ipv6", []string{"2001:db8::/64"}),

								communityPrefixListFor("65040@192.0.1.21", "large:123:456:7890", "ipv6", []string{"2001:db8::/64"}),
							},
							LocalPrefPrefixesModifiers: []frr.LocalPrefPrefixList{
								localPrefPrefixListFor("65040@192.0.1.21", 150, "ip", []string{"192.0.3.0/24"}),
								localPrefPrefixListFor("65040@192.0.1.21", 200, "ipv6", []string{"2001:db8::/64"}),
							},
						},
						Incoming: frr.AllowedIn{
							All: false,
							PrefixesV4: []frr.IncomingFilter{
								{IPFamily: "ipv4", Prefix: "192.0.10.0/24"},
								{IPFamily: "ipv4", Prefix: "192.0.12.0/24"},
							},
							PrefixesV6: []frr.IncomingFilter{
								{IPFamily: "ipv6", Prefix: "2001:ee9::/64"},
							},
						},
					},
					{
						IPFamily: ipfamily.IPv4,
						Name:     "65040@192.0.1.23",
						ASN:      "65040",
						Addr:     "192.0.1.23",
						Outgoing: frr.AllowedOut{
							PrefixesV4: []string{"192.0.2.0/24", "192.0.3.0/24", "192.0.4.0/24"},
							PrefixesV6: []string{"2001:db8::/64", "2001:db9::/64"},
							CommunityPrefixesModifiers: []frr.CommunityPrefixList{
								communityPrefixListFor("65040@192.0.1.23", "20:200", "ip", []string{"192.0.2.0/24"}),
								communityPrefixListFor("65040@192.0.1.23", "large:123:456:7892", "ip", []string{"192.0.2.0/24"}),

								communityPrefixListFor("65040@192.0.1.23", "20:200", "ipv6", []string{"2001:db8::/64"}),

								communityPrefixListFor("65040@192.0.1.23", "large:123:456:7890", "ipv6", []string{"2001:db8::/64"}),
							},
							LocalPrefPrefixesModifiers: []frr.LocalPrefPrefixList{
								localPrefPrefixListFor("65040@192.0.1.23", 150, "ip", []string{"192.0.3.0/24"}),
								localPrefPrefixListFor("65040@192.0.1.23", 200, "ipv6", []string{"2001:db8::/64"}),
							},
						},
						Incoming: frr.AllowedIn{
							All: false,
							PrefixesV4: []frr.IncomingFilter{
								{IPFamily: "ipv4", Prefix: "192.0.10.0/24"},
								{IPFamily: "ipv4", Prefix: "192.0.12.0/24"},
							},
							PrefixesV6: []frr.IncomingFilter{
								{IPFamily: "ipv6", Prefix: "2001:ee9::/64"},
							},
						},
					},
				},
			},
			expected: &frr.RouterConfig{
				MyASN:        65001,
				RouterID:     "192.0.2.1",
				VRF:          "",
				IPV4Prefixes: []string{"192.0.2.0/24", "192.0.3.0/24", "192.0.4.0/24"},
				IPV6Prefixes: []string{"2001:db8::/64", "2001:db9::/64"},
				Neighbors: []*frr.NeighborConfig{
					{
						IPFamily: ipfamily.IPv4,
						Name:     "65040@192.0.1.20",
						ASN:      "65040",
						Addr:     "192.0.1.20",
						Outgoing: frr.AllowedOut{
							PrefixesV4: []string{"192.0.2.0/24", "192.0.3.0/24", "192.0.4.0/24"},
							PrefixesV6: []string{"2001:db8::/64", "2001:db9::/64"},
							CommunityPrefixesModifiers: []frr.CommunityPrefixList{
								communityPrefixListFor("65040@192.0.1.20", "10:100", "ip", []string{"192.0.2.0/24"}),
								communityPrefixListFor("65040@192.0.1.20", "10:102", "ip", []string{"192.0.2.0/24"}),
								communityPrefixListFor("65040@192.0.1.20", "10:108", "ip", []string{"192.0.2.0/24"}),
								communityPrefixListFor("65040@192.0.1.20", "20:200", "ip", []string{"192.0.2.0/24"}),
								communityPrefixListFor("65040@192.0.1.20", "20:200", "ipv6", []string{"2001:db8::/64"}),
								communityPrefixListFor("65040@192.0.1.20", "large:123:456:7892", "ip", []string{"192.0.2.0/24"}),
								communityPrefixListFor("65040@192.0.1.20", "large:123:456:7890", "ip", []string{"192.0.2.0/24"}),
								communityPrefixListFor("65040@192.0.1.20", "large:123:456:7890", "ipv6", []string{"2001:db8::/64"}),
							},
							LocalPrefPrefixesModifiers: []frr.LocalPrefPrefixList{
								localPrefPrefixListFor("65040@192.0.1.20", 150, "ip", []string{"192.0.3.0/24"}),
								localPrefPrefixListFor("65040@192.0.1.20", 200, "ipv6", []string{"2001:db8::/64"}),
							},
							AsPathPrependPrefixesModifiers: []frr.AsPathPrependPrefixList{
								asPathPrependPrefixListFor("65040@192.0.1.20", "65001", 1, "ip", []string{"192.0.2.0/24", "192.0.4.0/24"}),
								asPathPrependPrefixListFor("65040@192.0.1.20", "65001", 1, "ipv6", []string{"2001:db8::/64"}),
							},
						},
						Incoming: frr.AllowedIn{
							All: false,
							PrefixesV4: []frr.IncomingFilter{
								{IPFamily: "ipv4", Prefix: "192.0.10.0/24"},
								{IPFamily: "ipv4", Prefix: "192.0.11.0/24"},
								{IPFamily: "ipv4", Prefix: "192.0.12.0/24"},
							},
							PrefixesV6: []frr.IncomingFilter{
								{IPFamily: "ipv6", Prefix: "2001:ee8::/64"},
								{IPFamily: "ipv6", Prefix: "2001:ee9::/64"},
							},
						},
					},
					{
						IPFamily: ipfamily.IPv4,
						Name:     "65040@192.0.1.21",
						ASN:      "65040",
						Addr:     "192.0.1.21",
						Outgoing: frr.AllowedOut{
							PrefixesV4: []string{"192.0.2.0/24", "192.0.3.0/24", "192.0.4.0/24"},
							PrefixesV6: []string{"2001:db8::/64", "2001:db9::/64"},
							CommunityPrefixesModifiers: []frr.CommunityPrefixList{
								communityPrefixListFor("65040@192.0.1.21", "10:100", "ip", []string{"192.0.2.0/24"}),
								communityPrefixListFor("65040@192.0.1.21", "10:102", "ip", []string{"192.0.2.0/24"}),
								communityPrefixListFor("65040@192.0.1.21", "10:108", "ip", []string{"192.0.2.0/24"}),
								communityPrefixListFor("65040@192.0.1.21", "large:123:456:7890", "ip", []string{"192.0.2.0/24"}),
								communityPrefixListFor("65040@192.0.1.21", "10:108", "ipv6", []string{"2001:db8::/64"}),
								communityPrefixListFor("65040@192.0.1.21", "20:200", "ip", []string{"192.0.2.0/24"}),
								communityPrefixListFor("65040@192.0.1.21", "large:123:456:7892", "ip", []string{"192.0.2.0/24"}),
								communityPrefixListFor("65040@192.0.1.21", "20:200", "ipv6", []string{"2001:db8::/64"}),
								communityPrefixListFor("65040@192.0.1.21", "large:123:456:7890", "ipv6", []string{"2001:db8::/64"}),
							},
							LocalPrefPrefixesModifiers: []frr.LocalPrefPrefixList{
								localPrefPrefixListFor("65040@192.0.1.21", 150, "ip", []string{"192.0.3.0/24"}),
								localPrefPrefixListFor("65040@192.0.1.21", 200, "ipv6", []string{"2001:db8::/64"}),
							},
						},
						Incoming: frr.AllowedIn{
							All: false,
							PrefixesV4: []frr.IncomingFilter{
								{IPFamily: "ipv4", Prefix: "192.0.10.0/24"},
								{IPFamily: "ipv4", Prefix: "192.0.11.0/24"},
								{IPFamily: "ipv4", Prefix: "192.0.12.0/24"},
							},
							PrefixesV6: []frr.IncomingFilter{
								{IPFamily: "ipv6", Prefix: "2001:ee8::/64"},
								{IPFamily: "ipv6", Prefix: "2001:ee9::/64"},
							},
						},
					},
					{
						IPFamily: ipfamily.IPv4,
						Name:     "65040@192.0.1.22",
						ASN:      "65040",
						Addr:     "192.0.1.22",
						Outgoing: frr.AllowedOut{
							PrefixesV4: []string{"192.0.2.0/24", "192.0.3.0/24"},
							PrefixesV6: []string{"2001:db8::/64"},
							CommunityPrefixesModifiers: []frr.CommunityPrefixList{
								communityPrefixListFor("65040@192.0.1.22", "10:100", "ip", []string{"192.0.2.0/24"}),
								communityPrefixListFor("65040@192.0.1.22", "10:102", "ip", []string{"192.0.2.0/24"}),
								communityPrefixListFor("65040@192.0.1.22", "10:108", "ip", []string{"192.0.2.0/24"}),
								communityPrefixListFor("65040@192.0.1.22", "large:123:456:7890", "ip", []string{"192.0.2.0/24"}),
								communityPrefixListFor("65040@192.0.1.22", "10:108", "ipv6", []string{"2001:db8::/64"}),
							},
						},
						Incoming: frr.AllowedIn{
							All: false,
							PrefixesV4: []frr.IncomingFilter{
								{IPFamily: "ipv4", Prefix: "192.0.10.0/24"},
								{IPFamily: "ipv4", Prefix: "192.0.11.0/24"},
							},
							PrefixesV6: []frr.IncomingFilter{
								{IPFamily: "ipv6", Prefix: "2001:ee8::/64"},
							},
						},
					},
					{
						IPFamily: ipfamily.IPv4,
						Name:     "65040@192.0.1.23",
						ASN:      "65040",
						Addr:     "192.0.1.23",
						Outgoing: frr.AllowedOut{
							PrefixesV4: []string{"192.0.2.0/24", "192.0.3.0/24", "192.0.4.0/24"},
							PrefixesV6: []string{"2001:db8::/64", "2001:db9::/64"},
							CommunityPrefixesModifiers: []frr.CommunityPrefixList{
								communityPrefixListFor("65040@192.0.1.23", "20:200", "ip", []string{"192.0.2.0/24"}),
								communityPrefixListFor("65040@192.0.1.23", "large:123:456:7892", "ip", []string{"192.0.2.0/24"}),

								communityPrefixListFor("65040@192.0.1.23", "20:200", "ipv6", []string{"2001:db8::/64"}),

								communityPrefixListFor("65040@192.0.1.23", "large:123:456:7890", "ipv6", []string{"2001:db8::/64"}),
							},
							LocalPrefPrefixesModifiers: []frr.LocalPrefPrefixList{
								localPrefPrefixListFor("65040@192.0.1.23", 150, "ip", []string{"192.0.3.0/24"}),
								localPrefPrefixListFor("65040@192.0.1.23", 200, "ipv6", []string{"2001:db8::/64"}),
							},
						},
						Incoming: frr.AllowedIn{
							All: false,
							PrefixesV4: []frr.IncomingFilter{
								{IPFamily: "ipv4", Prefix: "192.0.10.0/24"},
								{IPFamily: "ipv4", Prefix: "192.0.12.0/24"},
							},
							PrefixesV6: []frr.IncomingFilter{
								{IPFamily: "ipv6", Prefix: "2001:ee9::/64"},
							},
						},
					},
				},
			},
			err: nil,
		},
		{
			name: "Same VRF, different ASN",
			curr: &frr.RouterConfig{
				MyASN:        65001,
				RouterID:     "192.0.2.1",
				VRF:          "",
				IPV4Prefixes: []string{},
				IPV6Prefixes: []string{},
			},
			toMerge: &frr.RouterConfig{
				MyASN:        65002,
				RouterID:     "192.0.2.1",
				VRF:          "",
				IPV4Prefixes: []string{},
				IPV6Prefixes: []string{},
			},
			err: fmt.Errorf("different asns (%d != %d) specified for same vrf: %s", 65001, 65002, ""),
		},
		{
			name: "Same VRF+ASN, different RouterIDs",
			curr: &frr.RouterConfig{
				MyASN:        65001,
				RouterID:     "192.0.2.1",
				VRF:          "",
				IPV4Prefixes: []string{},
				IPV6Prefixes: []string{},
			},
			toMerge: &frr.RouterConfig{
				MyASN:        65001,
				RouterID:     "192.0.2.20",
				VRF:          "",
				IPV4Prefixes: []string{},
				IPV6Prefixes: []string{},
			},
			err: fmt.Errorf("different router ids (%s != %s) specified for same vrf: %s", "192.0.2.1", "192.0.2.20", ""),
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			merged, err := mergeRouterConfigs(test.curr, test.toMerge)
			if test.err != nil && err == nil {
				t.Fatalf("expected error, got nil")
			}
			if test.err == nil && err != nil {
				t.Fatalf("expected no error, got %v", err)
			}
			if test.err != nil && err != nil && !strings.Contains(err.Error(), test.err.Error()) {
				t.Fatalf("expected error containing %q, got %q", test.err.Error(), err.Error())
			}
			if diff := cmp.Diff(merged,
				test.expected,
				cmpopts.EquateEmpty(),
				cmp.Comparer(communityComparer),
				cmpopts.SortSlices(communityPrefixListSorter),
				cmpopts.SortSlices(localPrefPrefixListSorter),
				cmpopts.SortSlices(asPathPrependPrefixListSorter),
			); diff != "" {
				t.Fatalf("config different from expected: %s", diff)
			}
		})
	}
}

func TestMergeNeighbors(t *testing.T) {
	tests := []struct {
		name     string
		curr     []*frr.NeighborConfig
		toMerge  []*frr.NeighborConfig
		expected []*frr.NeighborConfig
		err      error
	}{
		{
			name: "One neighbor, multiple configs",
			curr: []*frr.NeighborConfig{
				{
					IPFamily: ipfamily.IPv4,
					Name:     "65040@192.0.1.20",
					ASN:      "65040",
					Addr:     "192.0.1.20",
					Outgoing: frr.AllowedOut{
						PrefixesV4: []string{"192.0.2.0/24", "192.0.3.0/24"},
						PrefixesV6: []string{"2001:db8::/64"},
						CommunityPrefixesModifiers: []frr.CommunityPrefixList{
							communityPrefixListFor("65040@192.0.1.20", "10:100", "ip", []string{"192.0.2.0/24"}),
							communityPrefixListFor("65040@192.0.1.20", "10:102", "ip", []string{"192.0.2.0/24"}),
							communityPrefixListFor("65040@192.0.1.20", "10:108", "ip", []string{"192.0.2.0/24"}),
							communityPrefixListFor("65040@192.0.1.20", "large:123:456:7890", "ip", []string{"192.0.2.0/24"}),
							communityPrefixListFor("65040@192.0.1.20", "10:108", "ipv6", []string{"2001:db8::/64"}),
						},
						LocalPrefPrefixesModifiers: []frr.LocalPrefPrefixList{},
						AsPathPrependPrefixesModifiers: []frr.AsPathPrependPrefixList{
							asPathPrependPrefixListFor("65040@192.0.1.20", "65000", 1, "ip", []string{"192.0.2.0/24"}),
						},
					},
					Incoming: frr.AllowedIn{
						All: false,
						PrefixesV4: []frr.IncomingFilter{
							{IPFamily: "ipv4", Prefix: "192.0.10.0/24"},
							{IPFamily: "ipv4", Prefix: "192.0.11.0/24"},
						},
						PrefixesV6: []frr.IncomingFilter{
							{IPFamily: "ipv6", Prefix: "2001:ee8::/64"},
						},
					},
				},
			},
			toMerge: []*frr.NeighborConfig{
				{
					IPFamily: ipfamily.IPv4,
					Name:     "65040@192.0.1.20",
					ASN:      "65040",
					Addr:     "192.0.1.20",
					Outgoing: frr.AllowedOut{
						PrefixesV4: []string{"192.0.2.0/24", "192.0.3.0/24", "192.0.4.0/24"},
						PrefixesV6: []string{"2001:db8::/64"},
						CommunityPrefixesModifiers: []frr.CommunityPrefixList{
							communityPrefixListFor("65040@192.0.1.20", "20:200", "ip", []string{"192.0.2.0/24"}),
							communityPrefixListFor("65040@192.0.1.20", "20:200", "ipv6", []string{"2001:db8::/64"}),

							communityPrefixListFor("65040@192.0.1.20", "large:123:456:7892", "ip", []string{"192.0.2.0/24"}),
							communityPrefixListFor("65040@192.0.1.20", "large:123:456:7892", "ipv6", []string{"2001:db8::/64"}),
						},
						LocalPrefPrefixesModifiers: []frr.LocalPrefPrefixList{
							localPrefPrefixListFor("65040@192.0.1.23", 150, "ip", []string{"192.0.3.0/24"}),
							localPrefPrefixListFor("65040@192.0.1.23", 200, "ipv6", []string{"2001:db8::/64"}),
						},
						AsPathPrependPrefixesModifiers: []frr.AsPathPrependPrefixList{
							asPathPrependPrefixListFor("65040@192.0.1.20", "65000", 2, "ip", []string{"192.0.4.0/24"}),
						},
					},
					Incoming: frr.AllowedIn{
						All: false,
						PrefixesV4: []frr.IncomingFilter{
							{IPFamily: "ipv4", Prefix: "192.0.10.0/24"},
							{IPFamily: "ipv4", Prefix: "192.0.12.0/24"},
						},
						PrefixesV6: []frr.IncomingFilter{
							{IPFamily: "ipv6", Prefix: "2001:ee9::/64"},
						},
					},
				},
			},
			expected: []*frr.NeighborConfig{
				{
					IPFamily: ipfamily.IPv4,
					Name:     "65040@192.0.1.20",
					ASN:      "65040",
					Addr:     "192.0.1.20",
					Outgoing: frr.AllowedOut{
						PrefixesV4: []string{"192.0.2.0/24", "192.0.3.0/24", "192.0.4.0/24"},
						PrefixesV6: []string{"2001:db8::/64"},
						CommunityPrefixesModifiers: []frr.CommunityPrefixList{
							communityPrefixListFor("65040@192.0.1.20", "10:100", "ip", []string{"192.0.2.0/24"}),
							communityPrefixListFor("65040@192.0.1.20", "10:102", "ip", []string{"192.0.2.0/24"}),
							communityPrefixListFor("65040@192.0.1.20", "10:108", "ip", []string{"192.0.2.0/24"}),
							communityPrefixListFor("65040@192.0.1.20", "large:123:456:7892", "ip", []string{"192.0.2.0/24"}),
							communityPrefixListFor("65040@192.0.1.20", "large:123:456:7890", "ip", []string{"192.0.2.0/24"}),
							communityPrefixListFor("65040@192.0.1.20", "10:108", "ipv6", []string{"2001:db8::/64"}),
							communityPrefixListFor("65040@192.0.1.20", "large:123:456:7892", "ipv6", []string{"2001:db8::/64"}),
							communityPrefixListFor("65040@192.0.1.20", "20:200", "ip", []string{"192.0.2.0/24"}),
							communityPrefixListFor("65040@192.0.1.20", "20:200", "ipv6", []string{"2001:db8::/64"}),
						},
						LocalPrefPrefixesModifiers: []frr.LocalPrefPrefixList{
							localPrefPrefixListFor("65040@192.0.1.23", 150, "ip", []string{"192.0.3.0/24"}),
							localPrefPrefixListFor("65040@192.0.1.23", 200, "ipv6", []string{"2001:db8::/64"}),
						},
						AsPathPrependPrefixesModifiers: []frr.AsPathPrependPrefixList{
							asPathPrependPrefixListFor("65040@192.0.1.20", "65000", 1, "ip", []string{"192.0.2.0/24"}),
							asPathPrependPrefixListFor("65040@192.0.1.20", "65000", 2, "ip", []string{"192.0.4.0/24"}),
						},
					},
					Incoming: frr.AllowedIn{
						All: false,
						PrefixesV4: []frr.IncomingFilter{
							{IPFamily: "ipv4", Prefix: "192.0.10.0/24"},
							{IPFamily: "ipv4", Prefix: "192.0.11.0/24"},
							{IPFamily: "ipv4", Prefix: "192.0.12.0/24"},
						},
						PrefixesV6: []frr.IncomingFilter{
							{IPFamily: "ipv6", Prefix: "2001:ee8::/64"},
							{IPFamily: "ipv6", Prefix: "2001:ee9::/64"},
						},
					},
				},
			},
			err: nil,
		},
		{
			name: "Multiple neighbors, multiple configs",
			curr: []*frr.NeighborConfig{
				{
					IPFamily: ipfamily.IPv4,
					Name:     "65040@192.0.1.20",
					ASN:      "65040",
					Addr:     "192.0.1.20",
					Outgoing: frr.AllowedOut{
						PrefixesV4: []string{"192.0.2.0/24", "192.0.3.0/24"},
						PrefixesV6: []string{"2001:db8::/64"},
						CommunityPrefixesModifiers: []frr.CommunityPrefixList{
							communityPrefixListFor("65040@192.0.1.20", "10:100", "ip", []string{"192.0.2.0/24"}),
							communityPrefixListFor("65040@192.0.1.20", "10:102", "ip", []string{"192.0.2.0/24"}),
							communityPrefixListFor("65040@192.0.1.20", "10:108", "ip", []string{"192.0.2.0/24"}),
							communityPrefixListFor("65040@192.0.1.20", "large:123:456:7890", "ip", []string{"192.0.2.0/24"}),
							communityPrefixListFor("65040@192.0.1.20", "10:108", "ipv6", []string{"2001:db8::/64"}),
						},
						LocalPrefPrefixesModifiers: []frr.LocalPrefPrefixList{},
					},
					Incoming: frr.AllowedIn{
						All: false,
						PrefixesV4: []frr.IncomingFilter{
							{IPFamily: "ipv4", Prefix: "192.0.10.0/24"},
							{IPFamily: "ipv4", Prefix: "192.0.11.0/24"},
						},
						PrefixesV6: []frr.IncomingFilter{
							{IPFamily: "ipv6", Prefix: "2001:ee8::/64"},
						},
					},
				},
				{
					IPFamily: ipfamily.IPv4,
					Name:     "65040@192.0.1.21",
					ASN:      "65040",
					Addr:     "192.0.1.21",
					Outgoing: frr.AllowedOut{
						PrefixesV4: []string{"192.0.2.0/24", "192.0.3.0/24"},
						PrefixesV6: []string{"2001:db8::/64"},
						CommunityPrefixesModifiers: []frr.CommunityPrefixList{
							communityPrefixListFor("65040@192.0.1.21", "10:100", "ip", []string{"192.0.2.0/24"}),
							communityPrefixListFor("65040@192.0.1.21", "10:102", "ip", []string{"192.0.2.0/24"}),
							communityPrefixListFor("65040@192.0.1.21", "10:108", "ip", []string{"192.0.2.0/24"}),
							communityPrefixListFor("65040@192.0.1.21", "large:123:456:7890", "ip", []string{"192.0.2.0/24"}),
							communityPrefixListFor("65040@192.0.1.21", "10:108", "ipv6", []string{"2001:db8::/64"}),
						},
						LocalPrefPrefixesModifiers: []frr.LocalPrefPrefixList{},
					},
					Incoming: frr.AllowedIn{
						All: false,
						PrefixesV4: []frr.IncomingFilter{
							{IPFamily: "ipv4", Prefix: "192.0.10.0/24"},
							{IPFamily: "ipv4", Prefix: "192.0.11.0/24"},
						},
						PrefixesV6: []frr.IncomingFilter{
							{IPFamily: "ipv6", Prefix: "2001:ee8::/64"},
						},
					},
				},
				{
					IPFamily: ipfamily.IPv4,
					Name:     "65040@192.0.1.22",
					ASN:      "65040",
					Addr:     "192.0.1.22",
					Outgoing: frr.AllowedOut{
						PrefixesV4: []string{"192.0.2.0/24", "192.0.3.0/24"},
						PrefixesV6: []string{"2001:db8::/64"},
						CommunityPrefixesModifiers: []frr.CommunityPrefixList{
							communityPrefixListFor("65040@192.0.1.22", "10:100", "ip", []string{"192.0.2.0/24"}),
							communityPrefixListFor("65040@192.0.1.22", "10:102", "ip", []string{"192.0.2.0/24"}),
							communityPrefixListFor("65040@192.0.1.22", "10:108", "ip", []string{"192.0.2.0/24"}),
							communityPrefixListFor("65040@192.0.1.22", "large:123:456:7890", "ip", []string{"192.0.2.0/24"}),
							communityPrefixListFor("65040@192.0.1.22", "10:108", "ipv6", []string{"2001:db8::/64"}),
						},
					},
					Incoming: frr.AllowedIn{
						All: false,
						PrefixesV4: []frr.IncomingFilter{
							{IPFamily: "ipv4", Prefix: "192.0.10.0/24"},
							{IPFamily: "ipv4", Prefix: "192.0.11.0/24"},
						},
						PrefixesV6: []frr.IncomingFilter{
							{IPFamily: "ipv6", Prefix: "2001:ee8::/64"},
						},
					},
				},
			},
			toMerge: []*frr.NeighborConfig{
				{
					IPFamily: ipfamily.IPv4,
					Name:     "65040@192.0.1.20",
					ASN:      "65040",
					Addr:     "192.0.1.20",
					Outgoing: frr.AllowedOut{
						PrefixesV4: []string{"192.0.2.0/24", "192.0.3.0/24", "192.0.4.0/24"},
						PrefixesV6: []string{"2001:db8::/64", "2001:db9::/64"},
						CommunityPrefixesModifiers: []frr.CommunityPrefixList{
							communityPrefixListFor("65040@192.0.1.20", "20:200", "ip", []string{"192.0.2.0/24"}),
							communityPrefixListFor("65040@192.0.1.20", "20:200", "ipv6", []string{"2001:db8::/64"}),

							communityPrefixListFor("65040@192.0.1.20", "large:123:456:7892", "ip", []string{"192.0.2.0/24"}),
							communityPrefixListFor("65040@192.0.1.20", "large:123:456:7892", "ipv6", []string{"2001:db8::/64"}),
						},
						LocalPrefPrefixesModifiers: []frr.LocalPrefPrefixList{
							localPrefPrefixListFor("65040@192.0.1.20", 150, "ip", []string{"192.0.3.0/24"}),
							localPrefPrefixListFor("65040@192.0.1.20", 200, "ipv6", []string{"2001:db8::/64"}),
						},
					},
					Incoming: frr.AllowedIn{
						All: false,
						PrefixesV4: []frr.IncomingFilter{
							{IPFamily: "ipv4", Prefix: "192.0.10.0/24"},
							{IPFamily: "ipv4", Prefix: "192.0.12.0/24"},
						},
						PrefixesV6: []frr.IncomingFilter{
							{IPFamily: "ipv6", Prefix: "2001:ee9::/64"},
						},
					},
				},
				{
					IPFamily: ipfamily.IPv4,
					Name:     "65040@192.0.1.21",
					ASN:      "65040",
					Addr:     "192.0.1.21",
					Outgoing: frr.AllowedOut{
						PrefixesV4: []string{"192.0.2.0/24", "192.0.3.0/24", "192.0.4.0/24"},
						PrefixesV6: []string{"2001:db8::/64", "2001:db9::/64"},
						CommunityPrefixesModifiers: []frr.CommunityPrefixList{
							communityPrefixListFor("65040@192.0.1.21", "20:200", "ip", []string{"192.0.2.0/24"}),
							communityPrefixListFor("65040@192.0.1.21", "large:123:456:7892", "ip", []string{"192.0.2.0/24"}),
							communityPrefixListFor("65040@192.0.1.21", "20:200", "ipv6", []string{"2001:db8::/64"}),
							communityPrefixListFor("65040@192.0.1.21", "large:123:456:7890", "ipv6", []string{"2001:db8::/64"}),
						},
						LocalPrefPrefixesModifiers: []frr.LocalPrefPrefixList{
							localPrefPrefixListFor("65040@192.0.1.21", 150, "ip", []string{"192.0.3.0/24"}),
							localPrefPrefixListFor("65040@192.0.1.21", 200, "ipv6", []string{"2001:db8::/64"}),
						},
					},
					Incoming: frr.AllowedIn{
						All: false,
						PrefixesV4: []frr.IncomingFilter{
							{IPFamily: "ipv4", Prefix: "192.0.10.0/24"},
							{IPFamily: "ipv4", Prefix: "192.0.12.0/24"},
						},
						PrefixesV6: []frr.IncomingFilter{
							{IPFamily: "ipv6", Prefix: "2001:ee9::/64"},
						},
					},
				},
				{
					IPFamily: ipfamily.IPv4,
					Name:     "65040@192.0.1.23",
					ASN:      "65040",
					Addr:     "192.0.1.23",
					Outgoing: frr.AllowedOut{
						PrefixesV4: []string{"192.0.2.0/24", "192.0.3.0/24", "192.0.4.0/24"},
						PrefixesV6: []string{"2001:db8::/64", "2001:db9::/64"},
						CommunityPrefixesModifiers: []frr.CommunityPrefixList{
							communityPrefixListFor("65040@192.0.1.23", "20:200", "ip", []string{"192.0.2.0/24"}),
							communityPrefixListFor("65040@192.0.1.23", "large:123:456:7892", "ip", []string{"192.0.2.0/24"}),

							communityPrefixListFor("65040@192.0.1.23", "20:200", "ipv6", []string{"2001:db8::/64"}),

							communityPrefixListFor("65040@192.0.1.23", "large:123:456:7890", "ipv6", []string{"2001:db8::/64"}),
						},
						LocalPrefPrefixesModifiers: []frr.LocalPrefPrefixList{
							localPrefPrefixListFor("65040@192.0.1.23", 150, "ip", []string{"192.0.3.0/24"}),
							localPrefPrefixListFor("65040@192.0.1.23", 200, "ipv6", []string{"2001:db8::/64"}),
						},
					},
					Incoming: frr.AllowedIn{
						All: false,
						PrefixesV4: []frr.IncomingFilter{
							{IPFamily: "ipv4", Prefix: "192.0.10.0/24"},
							{IPFamily: "ipv4", Prefix: "192.0.12.0/24"},
						},
						PrefixesV6: []frr.IncomingFilter{
							{IPFamily: "ipv6", Prefix: "2001:ee9::/64"},
						},
					},
				},
			},
			expected: []*frr.NeighborConfig{
				{
					IPFamily: ipfamily.IPv4,
					Name:     "65040@192.0.1.20",
					ASN:      "65040",
					Addr:     "192.0.1.20",
					Outgoing: frr.AllowedOut{
						PrefixesV4: []string{"192.0.2.0/24", "192.0.3.0/24", "192.0.4.0/24"},
						PrefixesV6: []string{"2001:db8::/64", "2001:db9::/64"},
						CommunityPrefixesModifiers: []frr.CommunityPrefixList{
							communityPrefixListFor("65040@192.0.1.20", "10:100", "ip", []string{"192.0.2.0/24"}),
							communityPrefixListFor("65040@192.0.1.20", "10:102", "ip", []string{"192.0.2.0/24"}),
							communityPrefixListFor("65040@192.0.1.20", "10:108", "ip", []string{"192.0.2.0/24"}),
							communityPrefixListFor("65040@192.0.1.20", "20:200", "ip", []string{"192.0.2.0/24"}),
							communityPrefixListFor("65040@192.0.1.20", "20:200", "ipv6", []string{"2001:db8::/64"}),
							communityPrefixListFor("65040@192.0.1.20", "large:123:456:7890", "ip", []string{"192.0.2.0/24"}),
							communityPrefixListFor("65040@192.0.1.20", "large:123:456:7892", "ip", []string{"192.0.2.0/24"}),
							communityPrefixListFor("65040@192.0.1.20", "large:123:456:7892", "ipv6", []string{"2001:db8::/64"}),
							communityPrefixListFor("65040@192.0.1.20", "10:108", "ipv6", []string{"2001:db8::/64"}),
						},
						LocalPrefPrefixesModifiers: []frr.LocalPrefPrefixList{
							localPrefPrefixListFor("65040@192.0.1.20", 150, "ip", []string{"192.0.3.0/24"}),
							localPrefPrefixListFor("65040@192.0.1.20", 200, "ipv6", []string{"2001:db8::/64"}),
						},
					},
					Incoming: frr.AllowedIn{
						All: false,
						PrefixesV4: []frr.IncomingFilter{
							{IPFamily: "ipv4", Prefix: "192.0.10.0/24"},
							{IPFamily: "ipv4", Prefix: "192.0.11.0/24"},
							{IPFamily: "ipv4", Prefix: "192.0.12.0/24"},
						},
						PrefixesV6: []frr.IncomingFilter{
							{IPFamily: "ipv6", Prefix: "2001:ee8::/64"},
							{IPFamily: "ipv6", Prefix: "2001:ee9::/64"},
						},
					},
				},
				{
					IPFamily: ipfamily.IPv4,
					Name:     "65040@192.0.1.21",
					ASN:      "65040",
					Addr:     "192.0.1.21",
					Outgoing: frr.AllowedOut{
						PrefixesV4: []string{"192.0.2.0/24", "192.0.3.0/24", "192.0.4.0/24"},
						PrefixesV6: []string{"2001:db8::/64", "2001:db9::/64"},
						CommunityPrefixesModifiers: []frr.CommunityPrefixList{
							communityPrefixListFor("65040@192.0.1.21", "10:100", "ip", []string{"192.0.2.0/24"}),
							communityPrefixListFor("65040@192.0.1.21", "10:102", "ip", []string{"192.0.2.0/24"}),
							communityPrefixListFor("65040@192.0.1.21", "10:108", "ip", []string{"192.0.2.0/24"}),
							communityPrefixListFor("65040@192.0.1.21", "large:123:456:7890", "ip", []string{"192.0.2.0/24"}),
							communityPrefixListFor("65040@192.0.1.21", "10:108", "ipv6", []string{"2001:db8::/64"}),
							communityPrefixListFor("65040@192.0.1.21", "20:200", "ip", []string{"192.0.2.0/24"}),
							communityPrefixListFor("65040@192.0.1.21", "large:123:456:7892", "ip", []string{"192.0.2.0/24"}),
							communityPrefixListFor("65040@192.0.1.21", "20:200", "ipv6", []string{"2001:db8::/64"}),
							communityPrefixListFor("65040@192.0.1.21", "large:123:456:7890", "ipv6", []string{"2001:db8::/64"}),
						},
						LocalPrefPrefixesModifiers: []frr.LocalPrefPrefixList{
							localPrefPrefixListFor("65040@192.0.1.21", 150, "ip", []string{"192.0.3.0/24"}),
							localPrefPrefixListFor("65040@192.0.1.21", 200, "ipv6", []string{"2001:db8::/64"}),
						},
					},
					Incoming: frr.AllowedIn{
						All: false,
						PrefixesV4: []frr.IncomingFilter{
							{IPFamily: "ipv4", Prefix: "192.0.10.0/24"},
							{IPFamily: "ipv4", Prefix: "192.0.11.0/24"},
							{IPFamily: "ipv4", Prefix: "192.0.12.0/24"},
						},
						PrefixesV6: []frr.IncomingFilter{
							{IPFamily: "ipv6", Prefix: "2001:ee8::/64"},
							{IPFamily: "ipv6", Prefix: "2001:ee9::/64"},
						},
					},
				},
				{
					IPFamily: ipfamily.IPv4,
					Name:     "65040@192.0.1.22",
					ASN:      "65040",
					Addr:     "192.0.1.22",
					Outgoing: frr.AllowedOut{
						PrefixesV4: []string{"192.0.2.0/24", "192.0.3.0/24"},
						PrefixesV6: []string{"2001:db8::/64"},
						CommunityPrefixesModifiers: []frr.CommunityPrefixList{
							communityPrefixListFor("65040@192.0.1.22", "10:100", "ip", []string{"192.0.2.0/24"}),
							communityPrefixListFor("65040@192.0.1.22", "10:102", "ip", []string{"192.0.2.0/24"}),
							communityPrefixListFor("65040@192.0.1.22", "10:108", "ip", []string{"192.0.2.0/24"}),
							communityPrefixListFor("65040@192.0.1.22", "large:123:456:7890", "ip", []string{"192.0.2.0/24"}),
							communityPrefixListFor("65040@192.0.1.22", "10:108", "ipv6", []string{"2001:db8::/64"}),
						},
					},
					Incoming: frr.AllowedIn{
						All: false,
						PrefixesV4: []frr.IncomingFilter{
							{IPFamily: "ipv4", Prefix: "192.0.10.0/24"},
							{IPFamily: "ipv4", Prefix: "192.0.11.0/24"},
						},
						PrefixesV6: []frr.IncomingFilter{
							{IPFamily: "ipv6", Prefix: "2001:ee8::/64"},
						},
					},
				},
				{
					IPFamily: ipfamily.IPv4,
					Name:     "65040@192.0.1.23",
					ASN:      "65040",
					Addr:     "192.0.1.23",
					Outgoing: frr.AllowedOut{
						PrefixesV4: []string{"192.0.2.0/24", "192.0.3.0/24", "192.0.4.0/24"},
						PrefixesV6: []string{"2001:db8::/64", "2001:db9::/64"},
						CommunityPrefixesModifiers: []frr.CommunityPrefixList{
							communityPrefixListFor("65040@192.0.1.23", "20:200", "ip", []string{"192.0.2.0/24"}),
							communityPrefixListFor("65040@192.0.1.23", "large:123:456:7892", "ip", []string{"192.0.2.0/24"}),

							communityPrefixListFor("65040@192.0.1.23", "20:200", "ipv6", []string{"2001:db8::/64"}),

							communityPrefixListFor("65040@192.0.1.23", "large:123:456:7890", "ipv6", []string{"2001:db8::/64"}),
						},
						LocalPrefPrefixesModifiers: []frr.LocalPrefPrefixList{
							localPrefPrefixListFor("65040@192.0.1.23", 150, "ip", []string{"192.0.3.0/24"}),
							localPrefPrefixListFor("65040@192.0.1.23", 200, "ipv6", []string{"2001:db8::/64"}),
						},
					},
					Incoming: frr.AllowedIn{
						All: false,
						PrefixesV4: []frr.IncomingFilter{
							{IPFamily: "ipv4", Prefix: "192.0.10.0/24"},
							{IPFamily: "ipv4", Prefix: "192.0.12.0/24"},
						},
						PrefixesV6: []frr.IncomingFilter{
							{IPFamily: "ipv6", Prefix: "2001:ee9::/64"},
						},
					},
				},
			},
		}, {
			name: "Incoming: first config has All, the other specific",
			curr: []*frr.NeighborConfig{
				{
					IPFamily: ipfamily.IPv4,
					Name:     "65040@192.0.1.20",
					ASN:      "65040",
					Addr:     "192.0.1.20",
					Incoming: frr.AllowedIn{
						All:        true,
						PrefixesV4: []frr.IncomingFilter{},
						PrefixesV6: []frr.IncomingFilter{},
					},
					Outgoing: frr.AllowedOut{
						PrefixesV4:                 []string{},
						PrefixesV6:                 []string{},
						CommunityPrefixesModifiers: []frr.CommunityPrefixList{},
						LocalPrefPrefixesModifiers: []frr.LocalPrefPrefixList{},
					},
				},
			},
			toMerge: []*frr.NeighborConfig{
				{
					IPFamily: ipfamily.IPv4,
					Name:     "65040@192.0.1.20",
					ASN:      "65040",
					Addr:     "192.0.1.20",
					Incoming: frr.AllowedIn{
						All: false,
						PrefixesV4: []frr.IncomingFilter{
							{IPFamily: "ipv4", Prefix: "192.0.10.0/24"},
							{IPFamily: "ipv4", Prefix: "192.0.12.0/24"},
						},
						PrefixesV6: []frr.IncomingFilter{
							{IPFamily: "ipv6", Prefix: "2001:ee9::/64"},
						},
					},
					Outgoing: frr.AllowedOut{
						PrefixesV4:                 []string{},
						PrefixesV6:                 []string{},
						CommunityPrefixesModifiers: []frr.CommunityPrefixList{},
						LocalPrefPrefixesModifiers: []frr.LocalPrefPrefixList{},
					},
				},
			},
			expected: []*frr.NeighborConfig{
				{
					IPFamily: ipfamily.IPv4,
					Name:     "65040@192.0.1.20",
					ASN:      "65040",
					Addr:     "192.0.1.20",
					Outgoing: frr.AllowedOut{
						PrefixesV4:                 []string{},
						PrefixesV6:                 []string{},
						CommunityPrefixesModifiers: []frr.CommunityPrefixList{},
						LocalPrefPrefixesModifiers: []frr.LocalPrefPrefixList{},
					},
					Incoming: frr.AllowedIn{
						All:        true,
						PrefixesV4: []frr.IncomingFilter{},
						PrefixesV6: []frr.IncomingFilter{},
					},
				},
			},
			err: nil,
		},
		{
			name: "Incoming: first config specific, the other All",
			curr: []*frr.NeighborConfig{
				{
					IPFamily: ipfamily.IPv4,
					Name:     "65040@192.0.1.20",
					ASN:      "65040",
					Addr:     "192.0.1.20",
					Incoming: frr.AllowedIn{
						All: false,
						PrefixesV4: []frr.IncomingFilter{
							{IPFamily: "ipv4", Prefix: "192.0.10.0/24"},
							{IPFamily: "ipv4", Prefix: "192.0.12.0/24"},
						},
						PrefixesV6: []frr.IncomingFilter{
							{IPFamily: "ipv6", Prefix: "2001:ee9::/64"},
						},
					},
					Outgoing: frr.AllowedOut{
						PrefixesV4:                 []string{},
						PrefixesV6:                 []string{},
						CommunityPrefixesModifiers: []frr.CommunityPrefixList{},
						LocalPrefPrefixesModifiers: []frr.LocalPrefPrefixList{},
					},
				},
			},
			toMerge: []*frr.NeighborConfig{
				{
					IPFamily: ipfamily.IPv4,
					Name:     "65040@192.0.1.20",
					ASN:      "65040",
					Addr:     "192.0.1.20",
					Incoming: frr.AllowedIn{
						All:        true,
						PrefixesV4: []frr.IncomingFilter{},
						PrefixesV6: []frr.IncomingFilter{},
					},
					Outgoing: frr.AllowedOut{
						PrefixesV4:                 []string{},
						PrefixesV6:                 []string{},
						CommunityPrefixesModifiers: []frr.CommunityPrefixList{},
						LocalPrefPrefixesModifiers: []frr.LocalPrefPrefixList{},
					},
				},
			},
			expected: []*frr.NeighborConfig{
				{
					IPFamily: ipfamily.IPv4,
					Name:     "65040@192.0.1.20",
					ASN:      "65040",
					Addr:     "192.0.1.20",
					Outgoing: frr.AllowedOut{
						PrefixesV4:                 []string{},
						PrefixesV6:                 []string{},
						CommunityPrefixesModifiers: []frr.CommunityPrefixList{},
						LocalPrefPrefixesModifiers: []frr.LocalPrefPrefixList{},
					},
					Incoming: frr.AllowedIn{
						All:        true,
						PrefixesV4: []frr.IncomingFilter{},
						PrefixesV6: []frr.IncomingFilter{},
					},
				},
			},
			err: nil,
		},
		{
			name: "Multiple localPrefs for a prefix",
			curr: []*frr.NeighborConfig{
				{
					IPFamily: ipfamily.IPv4,
					Name:     "65040@192.0.1.20",
					ASN:      "65040",
					Addr:     "192.0.1.20",
					Outgoing: frr.AllowedOut{
						PrefixesV4:                 []string{"192.0.2.0/24"},
						CommunityPrefixesModifiers: []frr.CommunityPrefixList{},
						LocalPrefPrefixesModifiers: []frr.LocalPrefPrefixList{
							localPrefPrefixListFor("65040@192.0.1.20", 100, "ip", []string{"192.0.2.0/24"}),
						},
					},
				},
			},
			toMerge: []*frr.NeighborConfig{
				{
					IPFamily: ipfamily.IPv4,
					Name:     "65040@192.0.1.20",
					ASN:      "65040",
					Addr:     "192.0.1.20",
					Outgoing: frr.AllowedOut{
						PrefixesV4:                 []string{"192.0.2.0/24"},
						CommunityPrefixesModifiers: []frr.CommunityPrefixList{},
						LocalPrefPrefixesModifiers: []frr.LocalPrefPrefixList{
							localPrefPrefixListFor("65040@192.0.1.20", 150, "ip", []string{"192.0.2.0/24"}),
						},
					},
				},
			},
			err: fmt.Errorf("multiple local prefs (%d != %d) specified for prefix %s", 100, 150, "192.0.2.0/24"),
		},
		{
			name: "Multiple next hops for a prefix family",
			curr: []*frr.NeighborConfig{
				{
					IPFamily: ipfamily.IPv4,
					Name:     "65040@192.0.1.20",
					ASN:      "65040",
					Addr:     "192.0.1.20",
					Outgoing: frr.AllowedOut{
						PrefixesV4: []string{"192.0.2.0/24"},
						NextHopV4:  "192.0.2.1",
					},
				},
			},
			toMerge: []*frr.NeighborConfig{
				{
					IPFamily: ipfamily.IPv4,
					Name:     "65040@192.0.1.20",
					ASN:      "65040",
					Addr:     "192.0.1.20",
					Outgoing: frr.AllowedOut{
						PrefixesV4: []string{"192.0.2.0/24"},
						NextHopV4:  "192.0.2.2",
					},
				},
			},
			err: fmt.Errorf("ipv4 next hop: multiple next hops (192.0.2.1 != 192.0.2.2) specified"),
		},
		{
			name: "Multiple ipv6 next hops for a prefix family",
			curr: []*frr.NeighborConfig{
				{
					IPFamily: ipfamily.IPv4,
					Name:     "65040@192.0.1.20",
					ASN:      "65040",
					Addr:     "192.0.1.20",
					Outgoing: frr.AllowedOut{
						PrefixesV6: []string{"2001:db8::/64"},
						NextHopV6:  "2001:db8::1",
					},
				},
			},
			toMerge: []*frr.NeighborConfig{
				{
					IPFamily: ipfamily.IPv4,
					Name:     "65040@192.0.1.20",
					ASN:      "65040",
					Addr:     "192.0.1.20",
					Outgoing: frr.AllowedOut{
						PrefixesV6: []string{"2001:db8::/64"},
						NextHopV6:  "2001:db8::2",
					},
				},
			},
			err: fmt.Errorf("ipv6 next hop: multiple next hops (2001:db8::1 != 2001:db8::2) specified"),
		},
		{
			name: "Next hop merged from one config",
			curr: []*frr.NeighborConfig{
				{
					IPFamily: ipfamily.IPv4,
					Name:     "65040@192.0.1.20",
					ASN:      "65040",
					Addr:     "192.0.1.20",
					Outgoing: frr.AllowedOut{
						PrefixesV4: []string{"192.0.2.0/24"},
						PrefixesV6: []string{"2001:db8::/64"},
					},
				},
			},
			toMerge: []*frr.NeighborConfig{
				{
					IPFamily: ipfamily.IPv4,
					Name:     "65040@192.0.1.20",
					ASN:      "65040",
					Addr:     "192.0.1.20",
					Outgoing: frr.AllowedOut{
						NextHopV4: "192.0.2.1",
						NextHopV6: "2001:db8::1",
					},
				},
			},
			expected: []*frr.NeighborConfig{
				{
					IPFamily: ipfamily.IPv4,
					Name:     "65040@192.0.1.20",
					ASN:      "65040",
					Addr:     "192.0.1.20",
					Outgoing: frr.AllowedOut{
						PrefixesV4: []string{"192.0.2.0/24"},
						PrefixesV6: []string{"2001:db8::/64"},
						NextHopV4:  "192.0.2.1",
						NextHopV6:  "2001:db8::1",
					},
				},
			},
			err: nil,
		},
		{
			name: "HoldTime / KeepAlive time, one nil, the other specifies the default",
			curr: []*frr.NeighborConfig{
				{
					IPFamily: ipfamily.IPv4,
					Name:     "65040@192.0.1.20",
					ASN:      "65040",
					Addr:     "192.0.1.20",
				},
			},
			toMerge: []*frr.NeighborConfig{
				{
					IPFamily:      ipfamily.IPv4,
					Name:          "65040@192.0.1.20",
					ASN:           "65040",
					Addr:          "192.0.1.20",
					HoldTime:      ptr.To(int64(180)),
					KeepaliveTime: ptr.To(int64(60)),
					ConnectTime:   ptr.To(int64(60)),
				},
			},
			expected: []*frr.NeighborConfig{
				{
					IPFamily: ipfamily.IPv4,
					Name:     "65040@192.0.1.20",
					ASN:      "65040",
					Addr:     "192.0.1.20",
					Outgoing: frr.AllowedOut{
						PrefixesV4:                 []string{},
						PrefixesV6:                 []string{},
						CommunityPrefixesModifiers: []frr.CommunityPrefixList{},
						LocalPrefPrefixesModifiers: []frr.LocalPrefPrefixList{},
					},
					Incoming: frr.AllowedIn{
						All:        false,
						PrefixesV4: []frr.IncomingFilter{},
						PrefixesV6: []frr.IncomingFilter{},
					},
				},
			},
			err: nil,
		},
		{
			name: "AddressFamilies: merge unicast and evpn",
			curr: []*frr.NeighborConfig{
				{
					IPFamily:        ipfamily.IPv4,
					Name:            "65040@192.0.1.20",
					ASN:             "65040",
					Addr:            "192.0.1.20",
					AddressFamilies: []string{"unicast"},
				},
			},
			toMerge: []*frr.NeighborConfig{
				{
					IPFamily:        ipfamily.IPv4,
					Name:            "65040@192.0.1.20",
					ASN:             "65040",
					Addr:            "192.0.1.20",
					AddressFamilies: []string{"evpn"},
				},
			},
			expected: []*frr.NeighborConfig{
				{
					IPFamily:        ipfamily.IPv4,
					Name:            "65040@192.0.1.20",
					ASN:             "65040",
					Addr:            "192.0.1.20",
					AddressFamilies: []string{"evpn", "unicast"},
					Outgoing: frr.AllowedOut{
						PrefixesV4:                 []string{},
						PrefixesV6:                 []string{},
						CommunityPrefixesModifiers: []frr.CommunityPrefixList{},
						LocalPrefPrefixesModifiers: []frr.LocalPrefPrefixList{},
					},
					Incoming: frr.AllowedIn{
						All:        false,
						PrefixesV4: []frr.IncomingFilter{},
						PrefixesV6: []frr.IncomingFilter{},
					},
				},
			},
			err: nil,
		},
		{
			name: "AddressFamilies: both have same families, no duplicates",
			curr: []*frr.NeighborConfig{
				{
					IPFamily:        ipfamily.IPv4,
					Name:            "65040@192.0.1.20",
					ASN:             "65040",
					Addr:            "192.0.1.20",
					AddressFamilies: []string{"unicast", "evpn"},
				},
			},
			toMerge: []*frr.NeighborConfig{
				{
					IPFamily:        ipfamily.IPv4,
					Name:            "65040@192.0.1.20",
					ASN:             "65040",
					Addr:            "192.0.1.20",
					AddressFamilies: []string{"unicast", "evpn"},
				},
			},
			expected: []*frr.NeighborConfig{
				{
					IPFamily:        ipfamily.IPv4,
					Name:            "65040@192.0.1.20",
					ASN:             "65040",
					Addr:            "192.0.1.20",
					AddressFamilies: []string{"evpn", "unicast"},
					Outgoing: frr.AllowedOut{
						PrefixesV4:                 []string{},
						PrefixesV6:                 []string{},
						CommunityPrefixesModifiers: []frr.CommunityPrefixList{},
						LocalPrefPrefixesModifiers: []frr.LocalPrefPrefixList{},
					},
					Incoming: frr.AllowedIn{
						All:        false,
						PrefixesV4: []frr.IncomingFilter{},
						PrefixesV6: []frr.IncomingFilter{},
					},
				},
			},
			err: nil,
		},
		{
			// This test is similar to the previous, to ensure conversion stability
			name: "HoldTime / KeepAlive time, one set to the default, the other set to nil",
			curr: []*frr.NeighborConfig{
				{
					IPFamily:      ipfamily.IPv4,
					Name:          "65040@192.0.1.20",
					ASN:           "65040",
					Addr:          "192.0.1.20",
					HoldTime:      ptr.To(int64(180)),
					KeepaliveTime: ptr.To(int64(60)),
					ConnectTime:   ptr.To(int64(60)),
				},
			},
			toMerge: []*frr.NeighborConfig{
				{
					IPFamily: ipfamily.IPv4,
					Name:     "65040@192.0.1.20",
					ASN:      "65040",
					Addr:     "192.0.1.20",
				},
			},
			expected: []*frr.NeighborConfig{
				{
					IPFamily: ipfamily.IPv4,
					Name:     "65040@192.0.1.20",
					ASN:      "65040",
					Addr:     "192.0.1.20",
				},
			},
			err: nil,
		},
		{
			name: "BFDProfile, one empty, the other specifies a value",
			curr: []*frr.NeighborConfig{
				{
					IPFamily: ipfamily.IPv4,
					Name:     "65040@192.0.1.20",
					ASN:      "65040",
					Addr:     "192.0.1.20",
				},
			},
			toMerge: []*frr.NeighborConfig{
				{
					IPFamily:   ipfamily.IPv4,
					Name:       "65040@192.0.1.20",
					ASN:        "65040",
					Addr:       "192.0.1.20",
					BFDProfile: "value",
				},
			},
			expected: []*frr.NeighborConfig{
				{
					IPFamily:   ipfamily.IPv4,
					Name:       "65040@192.0.1.20",
					ASN:        "65040",
					Addr:       "192.0.1.20",
					BFDProfile: "value",
					Outgoing: frr.AllowedOut{
						PrefixesV4:                 []string{},
						PrefixesV6:                 []string{},
						CommunityPrefixesModifiers: []frr.CommunityPrefixList{},
						LocalPrefPrefixesModifiers: []frr.LocalPrefPrefixList{},
					},
					Incoming: frr.AllowedIn{
						All:        false,
						PrefixesV4: []frr.IncomingFilter{},
						PrefixesV6: []frr.IncomingFilter{},
					},
				},
			},
		},
		{
			name: "BFDProfile, one specifies the value, the other is empty",
			curr: []*frr.NeighborConfig{
				{
					IPFamily:   ipfamily.IPv4,
					Name:       "65040@192.0.1.20",
					ASN:        "65040",
					Addr:       "192.0.1.20",
					BFDProfile: "value",
				},
			},
			toMerge: []*frr.NeighborConfig{
				{
					IPFamily:   ipfamily.IPv4,
					Name:       "65040@192.0.1.20",
					ASN:        "65040",
					Addr:       "192.0.1.20",
					BFDProfile: "",
				},
			},
			expected: []*frr.NeighborConfig{
				{
					IPFamily:   ipfamily.IPv4,
					Name:       "65040@192.0.1.20",
					ASN:        "65040",
					Addr:       "192.0.1.20",
					BFDProfile: "value",
					Outgoing: frr.AllowedOut{
						PrefixesV4:                 []string{},
						PrefixesV6:                 []string{},
						CommunityPrefixesModifiers: []frr.CommunityPrefixList{},
						LocalPrefPrefixesModifiers: []frr.LocalPrefPrefixList{},
					},
					Incoming: frr.AllowedIn{
						All:        false,
						PrefixesV4: []frr.IncomingFilter{},
						PrefixesV6: []frr.IncomingFilter{},
					},
				},
			},
		},
		{
			name: "BFDProfile, both specify the same value",
			curr: []*frr.NeighborConfig{
				{
					IPFamily:   ipfamily.IPv4,
					Name:       "65040@192.0.1.20",
					ASN:        "65040",
					Addr:       "192.0.1.20",
					BFDProfile: "value",
				},
			},
			toMerge: []*frr.NeighborConfig{
				{
					IPFamily:   ipfamily.IPv4,
					Name:       "65040@192.0.1.20",
					ASN:        "65040",
					Addr:       "192.0.1.20",
					BFDProfile: "value",
				},
			},
			expected: []*frr.NeighborConfig{
				{
					IPFamily:   ipfamily.IPv4,
					Name:       "65040@192.0.1.20",
					ASN:        "65040",
					Addr:       "192.0.1.20",
					BFDProfile: "value",
					Outgoing: frr.AllowedOut{
						PrefixesV4:                 []string{},
						PrefixesV6:                 []string{},
						CommunityPrefixesModifiers: []frr.CommunityPrefixList{},
						LocalPrefPrefixesModifiers: []frr.LocalPrefPrefixList{},
					},
					Incoming: frr.AllowedIn{
						All:        false,
						PrefixesV4: []frr.IncomingFilter{},
						PrefixesV6: []frr.IncomingFilter{},
					},
				},
			},
		},
		{
			name: "BFDProfile, both specify different values",
			curr: []*frr.NeighborConfig{
				{
					IPFamily:   ipfamily.IPv4,
					Name:       "65040@192.0.1.20",
					ASN:        "65040",
					Addr:       "192.0.1.20",
					BFDProfile: "value1",
				},
			},
			toMerge: []*frr.NeighborConfig{
				{
					IPFamily:   ipfamily.IPv4,
					Name:       "65040@192.0.1.20",
					ASN:        "65040",
					Addr:       "192.0.1.20",
					BFDProfile: "value2",
				},
			},
			err: fmt.Errorf("multiple bfd profiles specified for %s", "192.0.1.20"),
		},
		{
			name: "LocalASN, both specify same value",
			curr: []*frr.NeighborConfig{
				{
					IPFamily: ipfamily.IPv4,
					Name:     "65040@192.0.1.20",
					ASN:      "65040",
					Addr:     "192.0.1.20",
					LocalASN: 64520,
				},
			},
			toMerge: []*frr.NeighborConfig{
				{
					IPFamily: ipfamily.IPv4,
					Name:     "65040@192.0.1.20",
					ASN:      "65040",
					Addr:     "192.0.1.20",
					LocalASN: 64520,
				},
			},
			expected: []*frr.NeighborConfig{
				{
					IPFamily: ipfamily.IPv4,
					Name:     "65040@192.0.1.20",
					ASN:      "65040",
					Addr:     "192.0.1.20",
					LocalASN: 64520,
					Outgoing: frr.AllowedOut{},
					Incoming: frr.AllowedIn{},
				},
			},
		},
		{
			name: "LocalASN, both specify different values",
			curr: []*frr.NeighborConfig{
				{
					IPFamily: ipfamily.IPv4,
					Name:     "65040@192.0.1.20",
					ASN:      "65040",
					Addr:     "192.0.1.20",
					LocalASN: 64520,
				},
			},
			toMerge: []*frr.NeighborConfig{
				{
					IPFamily: ipfamily.IPv4,
					Name:     "65040@192.0.1.20",
					ASN:      "65040",
					Addr:     "192.0.1.20",
					LocalASN: 64521,
				},
			},
			err: fmt.Errorf("multiple localASNs specified for %s", "192.0.1.20"),
		},
		{
			name: "AsPathPrependPrefixes - different prefixes with same AsPathPrepend count",
			curr: []*frr.NeighborConfig{
				{
					IPFamily: ipfamily.IPv4,
					Name:     "65040@192.0.1.20",
					ASN:      "65040",
					Addr:     "192.0.1.20",
					Outgoing: frr.AllowedOut{
						PrefixesV4: []string{"192.0.2.0/24", "192.0.3.0/24"},
						AsPathPrependPrefixesModifiers: []frr.AsPathPrependPrefixList{
							asPathPrependPrefixListFor("65040@192.0.1.20", "65000", 1, "ip", []string{"192.0.2.0/24"}),
						},
					},
				},
			},
			toMerge: []*frr.NeighborConfig{
				{
					IPFamily: ipfamily.IPv4,
					Name:     "65040@192.0.1.20",
					ASN:      "65040",
					Addr:     "192.0.1.20",
					Outgoing: frr.AllowedOut{
						PrefixesV4: []string{"192.0.4.0/24"},
						AsPathPrependPrefixesModifiers: []frr.AsPathPrependPrefixList{
							asPathPrependPrefixListFor("65040@192.0.1.20", "65000", 1, "ip", []string{"192.0.4.0/24"}),
						},
					},
				},
			},
			expected: []*frr.NeighborConfig{
				{
					IPFamily: ipfamily.IPv4,
					Name:     "65040@192.0.1.20",
					ASN:      "65040",
					Addr:     "192.0.1.20",
					Outgoing: frr.AllowedOut{
						PrefixesV4: []string{"192.0.2.0/24", "192.0.3.0/24", "192.0.4.0/24"},
						AsPathPrependPrefixesModifiers: []frr.AsPathPrependPrefixList{
							asPathPrependPrefixListFor("65040@192.0.1.20", "65000", 1, "ip", []string{"192.0.2.0/24", "192.0.4.0/24"}),
						},
					},
				},
			},
			err: nil,
		},
		{
			name: "AsPathPrependPrefixes - different prefixes with different AsPathPrepend count",
			curr: []*frr.NeighborConfig{
				{
					IPFamily: ipfamily.IPv4,
					Name:     "65040@192.0.1.20",
					ASN:      "65040",
					Addr:     "192.0.1.20",
					Outgoing: frr.AllowedOut{
						PrefixesV4: []string{"192.0.2.0/24", "192.0.3.0/24"},
						AsPathPrependPrefixesModifiers: []frr.AsPathPrependPrefixList{
							asPathPrependPrefixListFor("65040@192.0.1.20", "65000", 1, "ip", []string{"192.0.2.0/24"}),
						},
					},
				},
			},
			toMerge: []*frr.NeighborConfig{
				{
					IPFamily: ipfamily.IPv4,
					Name:     "65040@192.0.1.20",
					ASN:      "65040",
					Addr:     "192.0.1.20",
					Outgoing: frr.AllowedOut{
						PrefixesV4: []string{"192.0.4.0/24"},
						AsPathPrependPrefixesModifiers: []frr.AsPathPrependPrefixList{
							asPathPrependPrefixListFor("65040@192.0.1.20", "65000", 2, "ip", []string{"192.0.4.0/24"}),
						},
					},
				},
			},
			expected: []*frr.NeighborConfig{
				{
					IPFamily: ipfamily.IPv4,
					Name:     "65040@192.0.1.20",
					ASN:      "65040",
					Addr:     "192.0.1.20",
					Outgoing: frr.AllowedOut{
						PrefixesV4: []string{"192.0.2.0/24", "192.0.3.0/24", "192.0.4.0/24"},
						AsPathPrependPrefixesModifiers: []frr.AsPathPrependPrefixList{
							asPathPrependPrefixListFor("65040@192.0.1.20", "65000", 1, "ip", []string{"192.0.2.0/24"}),
							asPathPrependPrefixListFor("65040@192.0.1.20", "65000", 2, "ip", []string{"192.0.4.0/24"}),
						},
					},
				},
			},
			err: nil,
		},
		{
			name: "AsPathPrependPrefixes - same prefixes with same AsPathPrepend count",
			curr: []*frr.NeighborConfig{
				{
					IPFamily: ipfamily.IPv4,
					Name:     "65040@192.0.1.20",
					ASN:      "65040",
					Addr:     "192.0.1.20",
					Outgoing: frr.AllowedOut{
						PrefixesV4: []string{"192.0.2.0/24", "192.0.3.0/24"},
						AsPathPrependPrefixesModifiers: []frr.AsPathPrependPrefixList{
							asPathPrependPrefixListFor("65040@192.0.1.20", "65000", 1, "ip", []string{"192.0.2.0/24"}),
						},
					},
				},
			},
			toMerge: []*frr.NeighborConfig{
				{
					IPFamily: ipfamily.IPv4,
					Name:     "65040@192.0.1.20",
					ASN:      "65040",
					Addr:     "192.0.1.20",
					Outgoing: frr.AllowedOut{
						PrefixesV4: []string{"192.0.2.0/24"},
						AsPathPrependPrefixesModifiers: []frr.AsPathPrependPrefixList{
							asPathPrependPrefixListFor("65040@192.0.1.20", "65000", 1, "ip", []string{"192.0.2.0/24"}),
						},
					},
				},
			},
			expected: []*frr.NeighborConfig{
				{
					IPFamily: ipfamily.IPv4,
					Name:     "65040@192.0.1.20",
					ASN:      "65040",
					Addr:     "192.0.1.20",
					Outgoing: frr.AllowedOut{
						PrefixesV4: []string{"192.0.2.0/24", "192.0.3.0/24"},
						AsPathPrependPrefixesModifiers: []frr.AsPathPrependPrefixList{
							asPathPrependPrefixListFor("65040@192.0.1.20", "65000", 1, "ip", []string{"192.0.2.0/24"}),
						},
					},
				},
			},
			err: nil,
		},
		{
			name: "AsPathPrependPrefixes - same prefixes with different AsPathPrepend count",
			curr: []*frr.NeighborConfig{
				{
					IPFamily: ipfamily.IPv4,
					Name:     "65040@192.0.1.20",
					ASN:      "65040",
					Addr:     "192.0.1.20",
					Outgoing: frr.AllowedOut{
						PrefixesV4: []string{"192.0.2.0/24", "192.0.3.0/24"},
						AsPathPrependPrefixesModifiers: []frr.AsPathPrependPrefixList{
							asPathPrependPrefixListFor("65040@192.0.1.20", "65000", 1, "ip", []string{"192.0.2.0/24"}),
						},
					},
				},
			},
			toMerge: []*frr.NeighborConfig{
				{
					IPFamily: ipfamily.IPv4,
					Name:     "65040@192.0.1.20",
					ASN:      "65040",
					Addr:     "192.0.1.20",
					Outgoing: frr.AllowedOut{
						PrefixesV4: []string{"192.0.2.0/24"},
						AsPathPrependPrefixesModifiers: []frr.AsPathPrependPrefixList{
							asPathPrependPrefixListFor("65040@192.0.1.20", "65000", 2, "ip", []string{"192.0.2.0/24"}),
						},
					},
				},
			},
			expected: nil,
			err:      fmt.Errorf("could not merge outgoing for neighbor 192.0.1.20 vrf , err: multiple as-path prepends (%s != %s) specified for prefix %s", "65000-1-ip", "65000-2-ip", "192.0.2.0/24"),
		},
		{
			name: "AllowAsIn: empty merges with numeric",
			curr: []*frr.NeighborConfig{
				{
					IPFamily: ipfamily.IPv4,
					Name:     "65040@192.0.1.20",
					ASN:      "65040",
					Addr:     "192.0.1.20",
				},
			},
			toMerge: []*frr.NeighborConfig{
				{
					IPFamily:  ipfamily.IPv4,
					Name:      "65040@192.0.1.20",
					ASN:       "65040",
					Addr:      "192.0.1.20",
					AllowAsIn: "3",
				},
			},
			expected: []*frr.NeighborConfig{
				{
					IPFamily:  ipfamily.IPv4,
					Name:      "65040@192.0.1.20",
					ASN:       "65040",
					Addr:      "192.0.1.20",
					AllowAsIn: "3",
					Outgoing:  frr.AllowedOut{},
					Incoming:  frr.AllowedIn{},
				},
			},
		},
		{
			name: "AllowAsIn: both same numeric",
			curr: []*frr.NeighborConfig{
				{
					IPFamily:  ipfamily.IPv4,
					Name:      "65040@192.0.1.20",
					ASN:       "65040",
					Addr:      "192.0.1.20",
					AllowAsIn: "3",
				},
			},
			toMerge: []*frr.NeighborConfig{
				{
					IPFamily:  ipfamily.IPv4,
					Name:      "65040@192.0.1.20",
					ASN:       "65040",
					Addr:      "192.0.1.20",
					AllowAsIn: "3",
				},
			},
			expected: []*frr.NeighborConfig{
				{
					IPFamily:  ipfamily.IPv4,
					Name:      "65040@192.0.1.20",
					ASN:       "65040",
					Addr:      "192.0.1.20",
					AllowAsIn: "3",
					Outgoing:  frr.AllowedOut{},
					Incoming:  frr.AllowedIn{},
				},
			},
		},
		{
			name: "AllowAsIn: different numerics merge to least restrictive",
			curr: []*frr.NeighborConfig{
				{
					IPFamily:  ipfamily.IPv4,
					Name:      "65040@192.0.1.20",
					ASN:       "65040",
					Addr:      "192.0.1.20",
					AllowAsIn: "3",
				},
			},
			toMerge: []*frr.NeighborConfig{
				{
					IPFamily:  ipfamily.IPv4,
					Name:      "65040@192.0.1.20",
					ASN:       "65040",
					Addr:      "192.0.1.20",
					AllowAsIn: "7",
				},
			},
			expected: []*frr.NeighborConfig{
				{
					IPFamily:  ipfamily.IPv4,
					Name:      "65040@192.0.1.20",
					ASN:       "65040",
					Addr:      "192.0.1.20",
					AllowAsIn: "7",
					Outgoing:  frr.AllowedOut{},
					Incoming:  frr.AllowedIn{},
				},
			},
		},
		{
			name: "AllowAsIn: origin and numeric merge to numeric",
			curr: []*frr.NeighborConfig{
				{
					IPFamily:  ipfamily.IPv4,
					Name:      "65040@192.0.1.20",
					ASN:       "65040",
					Addr:      "192.0.1.20",
					AllowAsIn: "origin",
				},
			},
			toMerge: []*frr.NeighborConfig{
				{
					IPFamily:  ipfamily.IPv4,
					Name:      "65040@192.0.1.20",
					ASN:       "65040",
					Addr:      "192.0.1.20",
					AllowAsIn: "3",
				},
			},
			expected: []*frr.NeighborConfig{
				{
					IPFamily:  ipfamily.IPv4,
					Name:      "65040@192.0.1.20",
					ASN:       "65040",
					Addr:      "192.0.1.20",
					AllowAsIn: "3",
					Outgoing:  frr.AllowedOut{},
					Incoming:  frr.AllowedIn{},
				},
			},
		},
		{
			name: "AllowAsIn: none merges with empty",
			curr: []*frr.NeighborConfig{
				{
					IPFamily:  ipfamily.IPv4,
					Name:      "65040@192.0.1.20",
					ASN:       "65040",
					Addr:      "192.0.1.20",
					AllowAsIn: "none",
				},
			},
			toMerge: []*frr.NeighborConfig{
				{
					IPFamily: ipfamily.IPv4,
					Name:     "65040@192.0.1.20",
					ASN:      "65040",
					Addr:     "192.0.1.20",
				},
			},
			expected: []*frr.NeighborConfig{
				{
					IPFamily:  ipfamily.IPv4,
					Name:      "65040@192.0.1.20",
					ASN:       "65040",
					Addr:      "192.0.1.20",
					AllowAsIn: "none",
					Outgoing:  frr.AllowedOut{},
					Incoming:  frr.AllowedIn{},
				},
			},
		},
		{
			name: "AllowAsIn: both none",
			curr: []*frr.NeighborConfig{
				{
					IPFamily:  ipfamily.IPv4,
					Name:      "65040@192.0.1.20",
					ASN:       "65040",
					Addr:      "192.0.1.20",
					AllowAsIn: "none",
				},
			},
			toMerge: []*frr.NeighborConfig{
				{
					IPFamily:  ipfamily.IPv4,
					Name:      "65040@192.0.1.20",
					ASN:       "65040",
					Addr:      "192.0.1.20",
					AllowAsIn: "none",
				},
			},
			expected: []*frr.NeighborConfig{
				{
					IPFamily:  ipfamily.IPv4,
					Name:      "65040@192.0.1.20",
					ASN:       "65040",
					Addr:      "192.0.1.20",
					AllowAsIn: "none",
					Outgoing:  frr.AllowedOut{},
					Incoming:  frr.AllowedIn{},
				},
			},
		},
		{
			name: "AllowAsIn: none and numeric are incompatible",
			curr: []*frr.NeighborConfig{
				{
					IPFamily:  ipfamily.IPv4,
					Name:      "65040@192.0.1.20",
					ASN:       "65040",
					Addr:      "192.0.1.20",
					AllowAsIn: "none",
				},
			},
			toMerge: []*frr.NeighborConfig{
				{
					IPFamily:  ipfamily.IPv4,
					Name:      "65040@192.0.1.20",
					ASN:       "65040",
					Addr:      "192.0.1.20",
					AllowAsIn: "3",
				},
			},
			err: fmt.Errorf("conflicting allowAsIn values: %q and %q are incompatible", "none", "3"),
		},
		{
			name: "AllowAsIn: none and origin are incompatible",
			curr: []*frr.NeighborConfig{
				{
					IPFamily:  ipfamily.IPv4,
					Name:      "65040@192.0.1.20",
					ASN:       "65040",
					Addr:      "192.0.1.20",
					AllowAsIn: "none",
				},
			},
			toMerge: []*frr.NeighborConfig{
				{
					IPFamily:  ipfamily.IPv4,
					Name:      "65040@192.0.1.20",
					ASN:       "65040",
					Addr:      "192.0.1.20",
					AllowAsIn: "origin",
				},
			},
			err: fmt.Errorf("conflicting allowAsIn values: %q and %q are incompatible", "none", "origin"),
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			merged, err := mergeNeighborsLists(test.curr, test.toMerge)
			if test.err != nil && err == nil {
				t.Fatalf("expected error, got nil")
			}
			if test.err == nil && err != nil {
				t.Fatalf("expected no error, got %v", err)
			}
			if test.err != nil && err != nil && !strings.Contains(err.Error(), test.err.Error()) {
				t.Fatalf("expected error containing %q, got %q", test.err.Error(), err.Error())
			}
			if diff := cmp.Diff(merged, test.expected,
				cmpopts.EquateEmpty(), cmp.Comparer(communityComparer),
				cmpopts.SortSlices(communityPrefixListSorter),
				cmpopts.SortSlices(localPrefPrefixListSorter),
				cmpopts.SortSlices(asPathPrependPrefixListSorter),
			); diff != "" {
				t.Fatalf("config different from expected: %s", diff)
			}
		})
	}
}

func TestMergeEVPNConfigs(t *testing.T) {
	tests := []struct {
		name     string
		a        *frr.EVPNConfig
		b        *frr.EVPNConfig
		expected *frr.EVPNConfig
		err      error
	}{
		{
			name:     "Both nil",
			a:        nil,
			b:        nil,
			expected: nil,
		},
		{
			name: "First nil, second non-nil",
			a:    nil,
			b: &frr.EVPNConfig{
				AdvertiseVNIs: ptr.To("All"),
			},
			expected: &frr.EVPNConfig{
				AdvertiseVNIs: ptr.To("All"),
			},
		},
		{
			name: "First non-nil, second nil",
			a: &frr.EVPNConfig{
				AdvertiseVNIs: ptr.To("All"),
			},
			b: nil,
			expected: &frr.EVPNConfig{
				AdvertiseVNIs: ptr.To("All"),
			},
		},
		{
			name: "Same advertiseVNIs",
			a: &frr.EVPNConfig{
				AdvertiseVNIs: ptr.To("All"),
			},
			b: &frr.EVPNConfig{
				AdvertiseVNIs: ptr.To("All"),
			},
			expected: &frr.EVPNConfig{
				AdvertiseVNIs: ptr.To("All"),
			},
		},
		{
			name: "One sets advertiseVNIs to Disabled explicitly, other leaves nil",
			a: &frr.EVPNConfig{
				AdvertiseVNIs: ptr.To("Disabled"),
			},
			b:        &frr.EVPNConfig{},
			expected: &frr.EVPNConfig{AdvertiseVNIs: ptr.To("Disabled")},
		},
		{
			name: "One sets advertiseVNIs to All, other leaves nil - conflict",
			a: &frr.EVPNConfig{
				AdvertiseVNIs: ptr.To("All"),
			},
			b:   &frr.EVPNConfig{},
			err: fmt.Errorf("different advertiseVNIs"),
		},
		{
			name: "Conflicting advertiseVNIs",
			a: &frr.EVPNConfig{
				AdvertiseVNIs: ptr.To("All"),
			},
			b: &frr.EVPNConfig{
				AdvertiseVNIs: ptr.To("Disabled"),
			},
			err: fmt.Errorf("different advertiseVNIs"),
		},
		{
			name: "Conflicting advertiseSVI",
			a: &frr.EVPNConfig{
				AdvertiseSVI: true,
			},
			b: &frr.EVPNConfig{
				AdvertiseSVI: false,
			},
			err: fmt.Errorf("different advertiseSVI"),
		},
		{
			name: "Merge L2VNIs - disjoint",
			a: &frr.EVPNConfig{
				L2VNIs: []frr.L2VNI{
					{VNI: 100, VNIProperties: frr.VNIProperties{RD: "65000:100", ExportRTs: []string{"65000:100"}, ImportRTs: []string{"65000:100"}}},
				},
			},
			b: &frr.EVPNConfig{
				L2VNIs: []frr.L2VNI{
					{VNI: 200, VNIProperties: frr.VNIProperties{RD: "65000:200", ExportRTs: []string{"65000:200"}, ImportRTs: []string{"65000:200"}}},
				},
			},
			expected: &frr.EVPNConfig{
				L2VNIs: []frr.L2VNI{
					{VNI: 100, VNIProperties: frr.VNIProperties{RD: "65000:100", ExportRTs: []string{"65000:100"}, ImportRTs: []string{"65000:100"}}},
					{VNI: 200, VNIProperties: frr.VNIProperties{RD: "65000:200", ExportRTs: []string{"65000:200"}, ImportRTs: []string{"65000:200"}}},
				},
			},
		},
		{
			name: "Merge L2VNIs - same VNI, merge RTs",
			a: &frr.EVPNConfig{
				L2VNIs: []frr.L2VNI{
					{VNI: 100, VNIProperties: frr.VNIProperties{RD: "65000:100", ImportRTs: []string{"65000:100"}, ExportRTs: []string{"65000:100"}}},
				},
			},
			b: &frr.EVPNConfig{
				L2VNIs: []frr.L2VNI{
					{VNI: 100, VNIProperties: frr.VNIProperties{RD: "65000:100", ImportRTs: []string{"65001:100"}, ExportRTs: []string{"65001:100"}}},
				},
			},
			expected: &frr.EVPNConfig{
				L2VNIs: []frr.L2VNI{
					{VNI: 100, VNIProperties: frr.VNIProperties{RD: "65000:100", ImportRTs: []string{"65000:100", "65001:100"}, ExportRTs: []string{"65000:100", "65001:100"}}},
				},
			},
		},
		{
			name: "Merge L2VNIs - same VNI, one omits RD",
			a: &frr.EVPNConfig{
				L2VNIs: []frr.L2VNI{
					{VNI: 100, VNIProperties: frr.VNIProperties{RD: "65000:100", ImportRTs: []string{"65000:100"}, ExportRTs: []string{"65000:100"}}},
				},
			},
			b: &frr.EVPNConfig{
				L2VNIs: []frr.L2VNI{
					{VNI: 100, VNIProperties: frr.VNIProperties{ImportRTs: []string{"65001:100"}, ExportRTs: []string{"65001:100"}}},
				},
			},
			expected: &frr.EVPNConfig{
				L2VNIs: []frr.L2VNI{
					{VNI: 100, VNIProperties: frr.VNIProperties{RD: "65000:100", ImportRTs: []string{"65000:100", "65001:100"}, ExportRTs: []string{"65000:100", "65001:100"}}},
				},
			},
		},
		{
			name: "Merge L2VNIs - same VNI, conflicting RD",
			a: &frr.EVPNConfig{
				L2VNIs: []frr.L2VNI{
					{VNI: 100, VNIProperties: frr.VNIProperties{RD: "65000:100"}},
				},
			},
			b: &frr.EVPNConfig{
				L2VNIs: []frr.L2VNI{
					{VNI: 100, VNIProperties: frr.VNIProperties{RD: "65001:100"}},
				},
			},
			err: fmt.Errorf("could not merge l2vni 100, err: different RD values (65000:100 != 65001:100)"),
		},
		{
			name: "Merge L2VNIs - same VNI, mixing implicit and explicit import RTs",
			a: &frr.EVPNConfig{
				L2VNIs: []frr.L2VNI{
					{VNI: 100, VNIProperties: frr.VNIProperties{ImportRTs: []string{"65000:100"}}},
				},
			},
			b: &frr.EVPNConfig{
				L2VNIs: []frr.L2VNI{
					{VNI: 100},
				},
			},
			err: fmt.Errorf("conflicting import route targets"),
		},
		{
			name: "Merge L3VNIs - one nil",
			a: &frr.EVPNConfig{
				L3VNI: &frr.L3VNI{
					VNI:               500,
					VNIProperties:     frr.VNIProperties{RD: "65000:500"},
					AdvertisePrefixes: []string{"unicast"},
				},
			},
			b: &frr.EVPNConfig{},
			expected: &frr.EVPNConfig{
				L3VNI: &frr.L3VNI{
					VNI:               500,
					VNIProperties:     frr.VNIProperties{RD: "65000:500"},
					AdvertisePrefixes: []string{"unicast"},
				},
			},
		},
		{
			name: "Merge L3VNIs - same VNI, merge RTs",
			a: &frr.EVPNConfig{
				L3VNI: &frr.L3VNI{
					VNI:               500,
					VNIProperties:     frr.VNIProperties{RD: "65000:500", ImportRTs: []string{"65000:500"}, ExportRTs: []string{"65000:500"}},
					AdvertisePrefixes: []string{"unicast"},
				},
			},
			b: &frr.EVPNConfig{
				L3VNI: &frr.L3VNI{
					VNI:               500,
					VNIProperties:     frr.VNIProperties{ImportRTs: []string{"65001:500"}, ExportRTs: []string{"65001:500"}},
					AdvertisePrefixes: []string{"unicast"},
				},
			},
			expected: &frr.EVPNConfig{
				L3VNI: &frr.L3VNI{
					VNI:               500,
					VNIProperties:     frr.VNIProperties{RD: "65000:500", ImportRTs: []string{"65000:500", "65001:500"}, ExportRTs: []string{"65000:500", "65001:500"}},
					AdvertisePrefixes: []string{"unicast"},
				},
			},
		},
		{
			name: "Merge L3VNIs - different VNI numbers",
			a: &frr.EVPNConfig{
				L3VNI: &frr.L3VNI{VNI: 500, AdvertisePrefixes: []string{"unicast"}},
			},
			b: &frr.EVPNConfig{
				L3VNI: &frr.L3VNI{VNI: 600, AdvertisePrefixes: []string{"unicast"}},
			},
			err: fmt.Errorf("different l3vni numbers"),
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			merged, err := mergeEVPNConfigs(test.a, test.b)
			if test.err != nil && err == nil {
				t.Fatalf("expected error, got nil")
			}
			if test.err == nil && err != nil {
				t.Fatalf("expected no error, got %v", err)
			}
			if test.err != nil && err != nil && !strings.Contains(err.Error(), test.err.Error()) {
				t.Fatalf("expected error containing %q, got %q", test.err.Error(), err.Error())
			}
			if diff := cmp.Diff(merged, test.expected); diff != "" {
				t.Fatalf("result different from expected: %s", diff)
			}
		})
	}
}

func communityPrefixListFor(neigID, comm string, ipFamily string, prefixes []string) frr.CommunityPrefixList {
	community, err := community.New(comm)
	if err != nil {
		panic(err)
	}
	return frr.CommunityPrefixList{
		PrefixList: frr.PrefixList{
			Name:     communityPrefixListName(neigID, community, ipFamily),
			Prefixes: sets.New(prefixes...),
			IPFamily: ipFamily,
		},
		Community: community,
	}
}

func localPrefPrefixListFor(neigID string, localPref int, ipFamily string, prefixes []string) frr.LocalPrefPrefixList {
	return frr.LocalPrefPrefixList{
		PrefixList: frr.PrefixList{
			Name:     localPrefPrefixListName(neigID, uint32(localPref), ipFamily),
			Prefixes: sets.New(prefixes...),
			IPFamily: ipFamily,
		},
		LocalPref: uint32(localPref),
	}
}

func asPathPrependPrefixListFor(neigID string, asnToPrepend string, prependCount uint8, ipFamily string, prefixes []string) frr.AsPathPrependPrefixList {
	return frr.AsPathPrependPrefixList{
		PrefixList: frr.PrefixList{
			Name:     asPathPrependPrefixListName(neigID, asnToPrepend, prependCount, ipFamily),
			Prefixes: sets.New(prefixes...),
			IPFamily: ipFamily,
		},
		PrependASN:   asnToPrepend,
		PrependCount: prependCount,
	}
}

func communityComparer(a, b community.BGPCommunity) bool {
	if a != nil && b != nil {
		return a.String() == b.String()
	}
	return false
}

func communityPrefixListSorter(a, b frr.CommunityPrefixList) bool {
	if a.Name == "" || b.Name == "" {
		panic("empty name")
	}

	if communityPrefixListKey(a.Community, a.IPFamily) < communityPrefixListKey(b.Community, b.IPFamily) {
		return false
	}
	return true
}

func localPrefPrefixListSorter(a, b frr.LocalPrefPrefixList) bool {
	if a.Name == "" || b.Name == "" {
		panic("empty name")
	}

	if localPrefPrefixListKey(a.LocalPref, a.IPFamily) < localPrefPrefixListKey(b.LocalPref, b.IPFamily) {
		return false
	}
	return true
}

func asPathPrependPrefixListSorter(a, b frr.AsPathPrependPrefixList) bool {
	if a.Name == "" || b.Name == "" {
		panic("empty name")
	}

	return asPathPrependPrefixListKey(a.PrependASN, a.PrependCount, a.IPFamily) <
		asPathPrependPrefixListKey(b.PrependASN, b.PrependCount, b.IPFamily)
}

// TestFoldManyConfigsIntoOneRouter covers the invariant apiToFRR relies on:
// accumulateRouterConfig appends to the prefix lists without ordering or
// deduplicating them, and finalizeRouterConfig settles them once at the end.
// Folding more than two configurations is what distinguishes that from the
// pairwise merge the other tests exercise.
func TestFoldManyConfigsIntoOneRouter(t *testing.T) {
	const (
		asn  = 64512
		vrf  = ""
		peer = "192.168.255.1"
	)

	// Every configuration contributes one unique prefix and one unique VRF to
	// import, and repeats a shared one of each, so a missing deduplication
	// shows up as repeats and a missing sort shows up as creation order.
	configs := make([]v1beta1.FRRConfiguration, 0, 5)
	for i := range 5 {
		unique := fmt.Sprintf("10.0.%d.0/24", 9-i) // descending, so sorted != appended
		uniqueVRF := fmt.Sprintf("vrf%d", 9-i)
		configs = append(configs, v1beta1.FRRConfiguration{
			ObjectMeta: metav1.ObjectMeta{Name: fmt.Sprintf("cfg-%d", i)},
			Spec: v1beta1.FRRConfigurationSpec{
				BGP: v1beta1.BGPConfig{
					Routers: []v1beta1.Router{
						{
							ASN:      asn,
							VRF:      vrf,
							Prefixes: []string{unique, "10.0.255.0/24"},
							Imports:  []v1beta1.Import{{VRF: uniqueVRF}, {VRF: "shared"}},
							Neighbors: []v1beta1.Neighbor{
								{
									ASN:     64513,
									Address: peer,
									ToAdvertise: v1beta1.Advertise{
										Allowed: v1beta1.AllowedOutPrefixes{
											Prefixes: []string{unique, "10.0.255.0/24"},
											Mode:     v1beta1.AllowRestricted,
										},
									},
								},
							},
						},
						// An imported VRF has to be defined by the same configuration.
						{ASN: asn, VRF: uniqueVRF},
						{ASN: asn, VRF: "shared"},
					},
				},
			},
		})
	}

	got, err := apiToFRR(ClusterResources{FRRConfigs: configs}, []net.IPNet{})
	if err != nil {
		t.Fatalf("apiToFRR: %v", err)
	}

	// The default VRF router, the shared VRF's and one per unique VRF.
	if len(got.Routers) != 7 {
		t.Fatalf("expected the configurations to fold into 7 routers, got %d", len(got.Routers))
	}
	router := got.Routers[0]
	if router.VRF != vrf {
		t.Fatalf("expected the default VRF router first, got the one of VRF %q", router.VRF)
	}

	want := []string{
		"10.0.255.0/24", "10.0.5.0/24", "10.0.6.0/24", "10.0.7.0/24", "10.0.8.0/24", "10.0.9.0/24",
	}
	slices.Sort(want)

	if diff := cmp.Diff(want, router.IPV4Prefixes); diff != "" {
		t.Errorf("router prefixes are not sorted and deduplicated (-want +got):\n%s", diff)
	}

	wantImports := []string{"shared", "vrf5", "vrf6", "vrf7", "vrf8", "vrf9"}
	if diff := cmp.Diff(wantImports, router.ImportVRFs); diff != "" {
		t.Errorf("imported VRFs are not sorted and deduplicated (-want +got):\n%s", diff)
	}

	if len(router.Neighbors) != 1 {
		t.Fatalf("expected the neighbor to fold into one, got %d", len(router.Neighbors))
	}
	if diff := cmp.Diff(want, router.Neighbors[0].Outgoing.PrefixesV4); diff != "" {
		t.Errorf("advertised prefixes are not sorted and deduplicated (-want +got):\n%s", diff)
	}
}
