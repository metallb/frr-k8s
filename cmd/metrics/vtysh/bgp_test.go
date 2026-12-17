// SPDX-License-Identifier:Apache-2.0

package vtysh

import (
	"slices"
	"testing"
)

func TestGetBGPNeighborsUsesVRFInventory(t *testing.T) {
	t.Parallel()

	var calls []string
	neighbors, err := GetBGPNeighbors(func(command string) (string, error) {
		calls = append(calls, command)
		switch command {
		case "show bgp vrfs json":
			return `{"vrfs":{"default":{},"red":{}}}`, nil
		case "show bgp vrf all neighbors json":
			return `{
				"default": {"192.0.2.1":{"bgpState":"Established"}},
				"red": {"vrfId":3,"vrfName":"red"},
				"blue": {"net1":{"bgpState":"Idle"}}
			}`, nil
		default:
			t.Fatalf("unexpected command %q", command)
			return "", nil
		}
	})
	if err != nil {
		t.Fatal(err)
	}

	wantCalls := []string{"show bgp vrfs json", "show bgp vrf all neighbors json"}
	if !slices.Equal(calls, wantCalls) {
		t.Fatalf("got calls %v, want %v", calls, wantCalls)
	}
	if peers, ok := neighbors["red"]; !ok || len(peers) != 0 {
		t.Fatalf("expected red to be present with no peers, got %v", neighbors)
	}
	if _, ok := neighbors["blue"]; ok {
		t.Fatal("unexpected peers from blue, which was absent from the VRF inventory")
	}
}

func TestGetBGPNeighborsRejectsIncompleteSnapshot(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name string
		data string
	}{
		{"invalid JSON", `{"default":`},
		{"missing VRF", `{"default":{}}`},
		{"null VRF", `{"default":{},"red":null}`},
		{"null peer", `{"default":{},"red":{"net1":null}}`},
		{"invalid peer", `{"default":{},"red":{"net1":"invalid"}}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			neighbors, err := GetBGPNeighbors(func(command string) (string, error) {
				switch command {
				case "show bgp vrfs json":
					return `{"vrfs":{"default":{},"red":{}}}`, nil
				case "show bgp vrf all neighbors json":
					return tc.data, nil
				default:
					t.Fatalf("unexpected command %q", command)
					return "", nil
				}
			})
			if err == nil || neighbors != nil {
				t.Fatalf("expected an error and no partial results, got %v, %v", neighbors, err)
			}
		})
	}
}
