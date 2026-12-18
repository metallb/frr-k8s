// SPDX-License-Identifier:Apache-2.0

package frr

import (
	"encoding/json"
	"fmt"
	"net"
	"sort"
	"strconv"

	"errors"
)

type Neighbor struct {
	ID             string
	VRF            string
	BGPState       string
	Connected      bool
	LocalAS        string
	RemoteAS       string
	PrefixSent     int
	PrefixReceived int
	Families       map[string]FamilyPrefixCounters
	Port           int
	RemoteRouterID string
	MsgStats       MessageStats
	BFDStatus      string
}

func (n Neighbor) MetricName() string {
	return n.ID
}

type Route struct {
	Destination *net.IPNet
	NextHops    []net.IP
	LocalPref   uint32
	Origin      string
}

const bgpConnected = "Established"

// FamilyPrefixCounters retains missing measurements separately from explicit zero.
type FamilyPrefixCounters struct {
	SentPrefixCounter     *int `json:"sentPrefixCounter"`
	AcceptedPrefixCounter *int `json:"acceptedPrefixCounter"`
}

type FRRNeighbor struct {
	BGPNeighborAddr string       `json:"bgpNeighborAddr"`
	RemoteAs        int          `json:"remoteAs"`
	LocalAs         int          `json:"localAs"`
	RemoteRouterID  string       `json:"remoteRouterId"`
	BgpVersion      int          `json:"bgpVersion"`
	BgpState        string       `json:"bgpState"`
	PortForeign     int          `json:"portForeign"`
	MsgStats        MessageStats `json:"messageStats"`
	VRFName         string       `json:"vrf"`

	AddressFamilyInfo map[string]FamilyPrefixCounters `json:"addressFamilyInfo"`

	BFDInfo PeerBFDInfo `json:"peerBfdInfo"`
}

type MessageStats struct {
	OpensSent          int `json:"opensSent"`
	OpensReceived      int `json:"opensRecv"`
	NotificationsSent  int `json:"notificationsSent"`
	UpdatesSent        int `json:"updatesSent"`
	UpdatesReceived    int `json:"updatesRecv"`
	KeepalivesSent     int `json:"keepalivesSent"`
	KeepalivesReceived int `json:"keepalivesRecv"`
	RouteRefreshSent   int `json:"routeRefreshSent"`
	TotalSent          int `json:"totalSent"`
	TotalReceived      int `json:"totalRecv"`
}

type PeerBFDInfo struct {
	Status string `json:"status"`
}

type IPInfo struct {
	Routes map[string][]FRRRoute `json:"routes"`
}

type FRRRoute struct {
	Valid     bool   `json:"valid"`
	PeerID    string `json:"peerId"`
	LocalPref uint32 `json:"locPrf"`
	Origin    string `json:"origin"`
	Nexthops  []struct {
		IP    string `json:"ip"`
		Scope string `json:"scope"`
	} `json:"nexthops"`
}

type BFDPeer struct {
	Multihop                  bool   `json:"multihop"`
	Peer                      string `json:"peer"`
	Local                     string `json:"local"`
	Vrf                       string `json:"vrf"`
	Interface                 string `json:"interface"`
	ID                        int    `json:"id"`
	RemoteID                  int64  `json:"remote-id"`
	PassiveMode               bool   `json:"passive-mode"`
	Status                    string `json:"status"`
	Uptime                    int    `json:"uptime"`
	Diagnostic                string `json:"diagnostic"`
	RemoteDiagnostic          string `json:"remote-diagnostic"`
	ReceiveInterval           int    `json:"receive-interval"`
	TransmitInterval          int    `json:"transmit-interval"`
	EchoReceiveInterval       int    `json:"echo-receive-interval"`
	EchoTransmitInterval      int    `json:"echo-transmit-interval"`
	DetectMultiplier          int    `json:"detect-multiplier"`
	RemoteReceiveInterval     int    `json:"remote-receive-interval"`
	RemoteTransmitInterval    int    `json:"remote-transmit-interval"`
	RemoteEchoInterval        int    `json:"remote-echo-interval"`
	RemoteEchoReceiveInterval int    `json:"remote-echo-receive-interval"`
	RemoteDetectMultiplier    int    `json:"remote-detect-multiplier"`
}

type BFDPeerCounters struct {
	Vrf                 string `json:"vrf"`
	Peer                string `json:"peer"`
	ControlPacketInput  int    `json:"control-packet-input"`
	ControlPacketOutput int    `json:"control-packet-output"`
	EchoPacketInput     int    `json:"echo-packet-input"`
	EchoPacketOutput    int    `json:"echo-packet-output"`
	SessionUpEvents     int    `json:"session-up"`
	SessionDownEvents   int    `json:"session-down"`
	ZebraNotifications  int    `json:"zebra-notifications"`
}

type EVPNVNI struct {
	VNI       uint32
	Type      string
	Interface string
	VRF       string
	// FRR reuses these counts across VNI types: host MACs and ARP/ND entries for
	// L2 VNIs, router MACs and next hops for L3 VNIs.
	MACs        *uint64
	Neighbors   *uint64
	RemoteVTEPs *uint64
}

type FRREVPNVNI struct {
	VNI       uint32  `json:"vni"`
	Type      string  `json:"type"`
	Interface string  `json:"vxlanIf"`
	VRF       string  `json:"tenantVrf"`
	MACs      *uint64 `json:"numMacs"`
	Neighbors *uint64 `json:"numArpNd"`
	// L3 VNIs report "n/a" instead of a numeric remote-VTEP count.
	RemoteVTEPs json.RawMessage `json:"numRemoteVteps"`
}

// parseNeighbour takes the result of a show bgp neighbor x.y.w.z
// and parses the informations related to the neighbour.
func ParseNeighbour(vtyshRes string) (*Neighbor, error) {
	res := map[string]FRRNeighbor{}
	err := json.Unmarshal([]byte(vtyshRes), &res)
	if err != nil {
		return nil, errors.Join(err, errors.New("failed to parse vtysh response"))
	}
	if len(res) > 1 {
		return nil, errors.New("more than one peer were returned")
	}
	if len(res) == 0 {
		return nil, errors.New("no peers were returned")
	}
	for k, n := range res {
		connected := true
		if n.BgpState != bgpConnected {
			connected = false
		}
		prefixSent := 0
		prefixReceived := 0
		for _, s := range n.AddressFamilyInfo {
			if s.SentPrefixCounter != nil {
				prefixSent += *s.SentPrefixCounter
			}
			if s.AcceptedPrefixCounter != nil {
				prefixReceived += *s.AcceptedPrefixCounter
			}
		}
		return &Neighbor{
			ID:             k,
			BGPState:       n.BgpState,
			Connected:      connected,
			LocalAS:        strconv.Itoa(n.LocalAs),
			RemoteAS:       strconv.Itoa(n.RemoteAs),
			PrefixSent:     prefixSent,
			PrefixReceived: prefixReceived,
			Families:       n.AddressFamilyInfo,
			Port:           n.PortForeign,
			RemoteRouterID: n.RemoteRouterID,
			MsgStats:       n.MsgStats,
			BFDStatus:      n.BFDInfo.Status,
		}, nil
	}
	return nil, errors.New("no peers were returned")
}

// ParseNeighbours parses the peers in one VRF of "show bgp vrf all neighbors json".
func ParseNeighbours(vtyshRes string) ([]*Neighbor, error) {
	var entries map[string]json.RawMessage
	if err := json.Unmarshal([]byte(vtyshRes), &entries); err != nil {
		return nil, fmt.Errorf("parsing BGP neighbors: %w", err)
	}
	if entries == nil {
		return nil, errors.New("null BGP neighbor list")
	}

	// FRR puts VRF metadata alongside IP and interface peer keys.
	delete(entries, "vrfId")
	delete(entries, "vrfName")

	neighbors := make([]*Neighbor, 0, len(entries))
	for peerID, raw := range entries {
		var peer *FRRNeighbor
		if err := json.Unmarshal(raw, &peer); err != nil {
			return nil, fmt.Errorf("parsing neighbor %q: %w", peerID, err)
		}
		if peer == nil {
			return nil, fmt.Errorf("null neighbor %q", peerID)
		}

		var prefixSent, prefixReceived int
		for _, family := range peer.AddressFamilyInfo {
			if family.SentPrefixCounter != nil {
				prefixSent += *family.SentPrefixCounter
			}
			if family.AcceptedPrefixCounter != nil {
				prefixReceived += *family.AcceptedPrefixCounter
			}
		}
		neighbors = append(neighbors, &Neighbor{
			ID:             peerID,
			BGPState:       peer.BgpState,
			Connected:      peer.BgpState == bgpConnected,
			LocalAS:        strconv.Itoa(peer.LocalAs),
			RemoteAS:       strconv.Itoa(peer.RemoteAs),
			PrefixSent:     prefixSent,
			PrefixReceived: prefixReceived,
			Families:       peer.AddressFamilyInfo,
			Port:           peer.PortForeign,
			RemoteRouterID: peer.RemoteRouterID,
			MsgStats:       peer.MsgStats,
			BFDStatus:      peer.BFDInfo.Status,
		})
	}
	return neighbors, nil
}

// parseRoute takes the result of a show bgp ipv4 / ipv6
// and parses the informations related to all the routes.
func ParseRoutes(vtyshRes string) (map[string]Route, error) {
	toParse := IPInfo{}
	err := json.Unmarshal([]byte(vtyshRes), &toParse)
	if err != nil {
		return nil, errors.Join(err, errors.New("failed to parse vtysh response"))
	}

	res := make(map[string]Route)
	for k, frrRoutes := range toParse.Routes {
		destIP, dest, err := net.ParseCIDR(k)
		if err != nil {
			return nil, errors.Join(err, fmt.Errorf("failed to parse cidr for %s", k))
		}

		r := Route{
			Destination: dest,
			NextHops:    make([]net.IP, 0),
		}
		for _, n := range frrRoutes {
			r.LocalPref = n.LocalPref
			r.Origin = n.Origin
		out:
			for _, h := range n.Nexthops {
				ip := net.ParseIP(h.IP)
				if ip == nil {
					return nil, fmt.Errorf("failed to parse ip %s", h.IP)
				}
				if ip.To4() == nil && h.Scope == "link-local" {
					continue
				}
				for _, current := range r.NextHops {
					if ip.Equal(current) {
						continue out
					}
				}
				r.NextHops = append(r.NextHops, ip)
			}
		}
		res[destIP.String()] = r
	}
	return res, nil
}

func ParseBFDPeers(vtyshRes string) ([]BFDPeer, error) {
	parseRes := []BFDPeer{}
	err := json.Unmarshal([]byte(vtyshRes), &parseRes)
	if err != nil {
		return nil, errors.Join(err, errors.New("failed to parse vtysh response"))
	}
	return parseRes, nil
}

func ParseVRFs(vtyshRes string) ([]string, error) {
	vrfs := struct {
		VRFs map[string]json.RawMessage `json:"vrfs"`
	}{}
	err := json.Unmarshal([]byte(vtyshRes), &vrfs)
	if err != nil {
		return nil, errors.Join(err, errors.New("parseVRFs: failed to parse vtysh response"))
	}
	res := make([]string, 0)
	for v := range vrfs.VRFs {
		res = append(res, v)
	}
	sort.Strings(res)
	return res, nil
}

// ParseEVPNVNIs takes the result of a show evpn vni json.
// An empty object is valid when EVPN is disabled or has no VNIs.
func ParseEVPNVNIs(vtyshRes string) ([]EVPNVNI, error) {
	toParse := map[string]FRREVPNVNI{}
	err := json.Unmarshal([]byte(vtyshRes), &toParse)
	if err != nil {
		return nil, errors.Join(err, errors.New("failed to parse vtysh response"))
	}
	res := make([]EVPNVNI, 0)
	for key, v := range toParse {
		if v.Type != "L2" && v.Type != "L3" {
			return nil, fmt.Errorf("unknown type %q for EVPN VNI %s", v.Type, key)
		}
		var remote *uint64
		if v.Type == "L2" && len(v.RemoteVTEPs) != 0 {
			if err := json.Unmarshal(v.RemoteVTEPs, &remote); err != nil {
				return nil, errors.Join(err, fmt.Errorf("failed to parse remote VTEP count for VNI %s", key))
			}
		}
		res = append(res, EVPNVNI{
			VNI:         v.VNI,
			Type:        v.Type,
			Interface:   v.Interface,
			VRF:         v.VRF,
			MACs:        v.MACs,
			Neighbors:   v.Neighbors,
			RemoteVTEPs: remote,
		})
	}
	return res, nil
}
