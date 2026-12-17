// SPDX-License-Identifier:Apache-2.0

package vtysh

import (
	"encoding/json"
	"fmt"

	"github.com/metallb/frr-k8s/internal/frr"
)

// GetBGPNeighbors fetches neighbors in one bulk query for the VRFs in the inventory.
func GetBGPNeighbors(frrCli Cli) (map[string][]*frr.Neighbor, error) {
	vrfs, err := VRFs(frrCli)
	if err != nil {
		return nil, err
	}
	neighbors := make(map[string][]*frr.Neighbor, len(vrfs))
	if len(vrfs) == 0 {
		return neighbors, nil
	}

	response, err := frrCli("show bgp vrf all neighbors json")
	if err != nil {
		return nil, err
	}

	var rawByVRF map[string]json.RawMessage
	if err := json.Unmarshal([]byte(response), &rawByVRF); err != nil {
		return nil, fmt.Errorf("parsing BGP neighbors by VRF: %w", err)
	}

	// The status controller treats missing peers as deleted. Reject an
	// incomplete snapshot instead of reporting an omitted VRF as empty.
	for _, vrf := range vrfs {
		rawPeers, ok := rawByVRF[vrf]
		if !ok {
			return nil, fmt.Errorf("BGP neighbors missing VRF %q", vrf)
		}
		peers, err := frr.ParseNeighbours(string(rawPeers))
		if err != nil {
			return nil, fmt.Errorf("parsing BGP neighbors for VRF %q: %w", vrf, err)
		}
		neighbors[vrf] = peers
	}
	return neighbors, nil
}
