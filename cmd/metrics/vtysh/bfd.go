// SPDX-License-Identifier:Apache-2.0

package vtysh

import (
	"encoding/json"

	"github.com/metallb/frr-k8s/internal/frr"
)

// Without a VRF filter, FRR returns sessions across all VRFs, including
// those without a BGP instance. Both responses identify the VRF per peer.
func GetBFDPeers(frrCli Cli) ([]frr.BFDPeer, error) {
	peersJSON, err := frrCli("show bfd peers json")
	if err != nil {
		return nil, err
	}
	return frr.ParseBFDPeers(peersJSON)
}

func GetBFDPeersCounters(frrCli Cli) ([]frr.BFDPeerCounters, error) {
	countersJSON, err := frrCli("show bfd peers counters json")
	if err != nil {
		return nil, err
	}
	var counters []frr.BFDPeerCounters
	if err := json.Unmarshal([]byte(countersJSON), &counters); err != nil {
		return nil, err
	}
	return counters, nil
}
