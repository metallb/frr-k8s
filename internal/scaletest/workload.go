// SPDX-License-Identifier:Apache-2.0

// Package scaletest builds synthetic cluster workloads for benchmarks.
//
// Every scale benchmark in this repository takes its objects from here, so that
// they all model the same topology and a correction to that model propagates to
// all of them at once.
//
// # The model
//
// A workload is a cluster in which a controller generates FRRConfigurations on
// behalf of its users instead of a person writing a handful of them: one object
// per (network, node), each selecting a single node through its
// kubernetes.io/hostname label. At 2000 networks over 120 nodes that is 240,000
// FRRConfigurations cluster-wide, of which any single daemon uses the 2000 that
// select it.
//
// Every object also carries a raw configuration stanza that sets one option on
// each neighbor it names, as a generator does for a setting it wants on every
// session.
//
// # Use cases
//
// The model covers two use cases. They differ in which router a network is
// advertised from, and Mode selects between them.
//
// Networks advertised from the default VRF (DefaultVRF). An example of what a
// user asks for:
//
//	A cluster of 120 nodes hosts 2000 isolated networks, each in its own VRF
//	on every node. Every node announces each network to the same pair of
//	routers, over the BGP sessions it already holds in the default VRF.
//
// What that requires of each object:
//
//   - a router in the default VRF that names the shared neighbors, lists the
//     network's prefix both as its own and as allowed towards each neighbor,
//     and imports the network's VRF;
//   - a second router in the network's VRF, without neighbors, that imports
//     the default VRF, so that routes leak in both directions.
//
// All of a node's objects name the same default VRF router and the same
// neighbors. Merged, they give one router holding 2000 prefixes and 2000
// imports, two neighbors each allowed 2000 prefixes, and 2000 more routers that
// only import: 2001 routers in total.
//
// Networks advertised from their own VRF (PerVRF). An example of what a user
// asks for:
//
//	The same cluster, but each network peers with the fabric inside its own
//	VRF over its own pair of sessions, and nothing leaks between VRFs.
//
// What that requires of each object: one router in the network's VRF with its
// own neighbors and the network's prefix. No two objects share a router, so
// they merge into 2000 routers and 4000 neighbors without anything being folded
// together.
//
// A change should be measured against both. The default VRF case is where many
// objects fold into one router and onto the same neighbors. The per-VRF case
// has the most sessions and the largest rendered configuration.
//
// # Sizes
//
// NetworkDensity, 120 nodes with 2000 networks each, is the reference.
// Workload.Scaled derives smaller clusters from it: benchmarks use an
// intermediate 60 nodes with the same 2000 networks, which halves the objects a
// daemon caches and leaves what it merges unchanged, and a ladder of small
// sizes that show how a cost grows.
//
// # What is assumed
//
// The neighbor count. A node usually peers with a pair of routers, so
// NeighborsPerNetwork is 2; NetworkDensitySinglePeer bounds how much that
// choice matters. To calibrate the model against a real cluster, compare with
// one of its generated objects:
//
//	kubectl get frrconfiguration -n frr-k8s-system <generated-name> -o yaml
//
// Relative numbers, before and after a code change at a fixed workload, are
// trustworthy regardless.
package scaletest

import (
	"fmt"
	"strings"

	v1beta1 "github.com/metallb/frr-k8s/api/v1beta1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/utils/ptr"
)

// Namespace is the namespace generated configurations live in.
const Namespace = "default"

// LocalASN and PeerASN are the two sides of the generated eBGP sessions.
const (
	LocalASN = 64512
	PeerASN  = 64513
)

// DefaultVRFImportName is how a router refers to the default VRF when
// importing it.
const DefaultVRFImportName = "default"

// Mode selects which router a network is advertised from. See the package
// comment for the use case behind each.
type Mode int

const (
	// PerVRF advertises every network from a router in its own VRF, over its
	// own sessions. The merged config has one router per network.
	PerVRF Mode = iota
	// DefaultVRF advertises every network from the default VRF router and
	// leaks routes between that router and one in the network's VRF. The merged
	// config has the default VRF router carrying every network's prefix and
	// import, plus one importing router per network.
	DefaultVRF
)

func (m Mode) String() string {
	if m == DefaultVRF {
		return "defaultvrf"
	}
	return "pervrf"
}

// Workload describes a synthetic cluster.
type Workload struct {
	// Nodes is the number of nodes the daemon set runs on.
	Nodes int
	// NetworksPerNode is the number of networks every node advertises, and so
	// the number of FRRConfigurations generated for each node.
	NetworksPerNode int
	// NeighborsPerNetwork is the number of BGP sessions each object names.
	NeighborsPerNetwork int
	// PrefixesPerNetwork is the number of prefixes each network advertises on a
	// node.
	PrefixesPerNetwork int
	// Mode decides which router a network is advertised from.
	Mode Mode
}

// NetworkDensity is the reference workload: 120 nodes that each advertise 2000
// networks from the default VRF to a pair of routers, 240,000 objects in all.
var NetworkDensity = Workload{
	Nodes:               120,
	NetworksPerNode:     2000,
	NeighborsPerNetwork: 2,
	PrefixesPerNetwork:  1,
	Mode:                DefaultVRF,
}

// NetworkDensityPerVRF is the same density with every network advertised from
// its own VRF. It stresses the merge, the template and the config size
// differently, and a change should not improve one use case by regressing the
// other.
var NetworkDensityPerVRF = NetworkDensity.InMode(PerVRF)

// NetworkDensitySinglePeer is NetworkDensity with one neighbor instead of a
// pair.
var NetworkDensitySinglePeer = Workload{
	Nodes:               120,
	NetworksPerNode:     2000,
	NeighborsPerNetwork: 1,
	PrefixesPerNetwork:  1,
	Mode:                DefaultVRF,
}

// InMode returns w switched to the given mode.
func (w Workload) InMode(m Mode) Workload {
	w.Mode = m
	return w
}

// Scaled returns w with its node and network counts replaced, keeping the
// per-object shape. Use it to build a ladder of sizes from one calibrated model.
func (w Workload) Scaled(nodes, networksPerNode int) Workload {
	w.Nodes = nodes
	w.NetworksPerNode = networksPerNode
	return w
}

// Configurations is the total number of FRRConfigurations the workload
// generates, which is what every daemon caches today.
func (w Workload) Configurations() int { return w.Nodes * w.NetworksPerNode }

// RoutersPerNode is how many routers a node's configurations merge into.
func (w Workload) RoutersPerNode() int {
	if w.Mode == DefaultVRF {
		// The default VRF router, plus the importing router of every network.
		return w.NetworksPerNode + 1
	}
	return w.NetworksPerNode
}

func (w Workload) String() string {
	return fmt.Sprintf("%s/nodes=%d,networks=%d,peers=%d,objects=%d",
		w.Mode, w.Nodes, w.NetworksPerNode, w.NeighborsPerNetwork, w.Configurations())
}

// NodeName is the name of the node with the given index.
func NodeName(index int) string { return fmt.Sprintf("worker-%d", index) }

// NodeLabels are the labels generated configurations select on.
func NodeLabels(index int) map[string]string {
	return map[string]string{corev1.LabelHostname: NodeName(index)}
}

// Nodes builds count nodes, labeled the way FRRConfigurations selects them.
func Nodes(count int) []corev1.Node {
	nodes := make([]corev1.Node, count)
	for i := range count {
		nodes[i] = corev1.Node{
			ObjectMeta: metav1.ObjectMeta{
				Name:   NodeName(i),
				Labels: NodeLabels(i),
			},
		}
	}
	return nodes
}

// FRRConfigurations builds every configuration the workload generates, in the
// order a rollout would create them.
func FRRConfigurations(w Workload) []v1beta1.FRRConfiguration {
	configs := make([]v1beta1.FRRConfiguration, 0, w.Configurations())
	for node := range w.Nodes {
		configs = append(configs, FRRConfigurationsForNode(w, node)...)
	}
	return configs
}

// FRRConfigurationsForNode builds the configurations targeting one node, which
// is the set that node's daemon merges and renders.
func FRRConfigurationsForNode(w Workload, node int) []v1beta1.FRRConfiguration {
	configs := make([]v1beta1.FRRConfiguration, 0, w.NetworksPerNode)
	for network := range w.NetworksPerNode {
		configs = append(configs, FRRConfiguration(w, node, network))
	}
	return configs
}

// FRRConfiguration builds the configuration generated for one network on one
// node.
func FRRConfiguration(w Workload, node, network int) v1beta1.FRRConfiguration {
	networkName := NetworkName(network)
	return v1beta1.FRRConfiguration{
		ObjectMeta: metav1.ObjectMeta{
			Name:        fmt.Sprintf("generated-%s-%s", networkName, NodeName(node)),
			Namespace:   Namespace,
			Labels:      map[string]string{GeneratedForKey: networkName},
			Annotations: map[string]string{GeneratedForKey: networkName + "/base/" + NodeName(node)},
		},
		Spec: v1beta1.FRRConfigurationSpec{
			NodeSelector: metav1.LabelSelector{MatchLabels: NodeLabels(node)},
			BGP:          v1beta1.BGPConfig{Routers: routers(w, node, network)},
			Raw: v1beta1.RawConfig{
				Priority: RawConfigPriority,
				Config:   RawConfig(w, network),
			},
		},
	}
}

// routers builds the routers one object carries. See the package comment for
// why the two modes differ.
func routers(w Workload, node, network int) []v1beta1.Router {
	prefixes := prefixes(network, w.PrefixesPerNetwork)

	neighbors := make([]v1beta1.Neighbor, 0, w.NeighborsPerNetwork)
	for peer := range w.NeighborsPerNetwork {
		neighbors = append(neighbors, v1beta1.Neighbor{
			ASN:     PeerASN,
			Address: PeerAddress(w, network, peer),
			Port:    ptr.To[uint16](179),
			ToAdvertise: v1beta1.Advertise{
				Allowed: v1beta1.AllowedOutPrefixes{
					Prefixes: prefixes,
					Mode:     v1beta1.AllowRestricted,
				},
			},
		})
	}

	advertising := v1beta1.Router{
		ASN:       LocalASN,
		ID:        routerID(node),
		Neighbors: neighbors,
		Prefixes:  prefixes,
	}

	if w.Mode == PerVRF {
		advertising.VRF = VRFName(network)
		return []v1beta1.Router{advertising}
	}

	// The network is advertised from the default VRF, so its routes have to
	// leak both ways: the default VRF router imports the network's VRF, and a
	// router in that VRF imports the default one.
	advertising.Imports = []v1beta1.Import{{VRF: VRFName(network)}}
	importing := v1beta1.Router{
		ASN:     LocalASN,
		ID:      routerID(node),
		VRF:     VRFName(network),
		Imports: []v1beta1.Import{{VRF: DefaultVRFImportName}},
	}
	return []v1beta1.Router{advertising, importing}
}

// GeneratedForKey is the label and annotation a generating controller stamps on
// its objects to find them again. They are part of what a daemon caches.
const GeneratedForKey = "scaletest.frrk8s.metallb.io/generated-for"

// RawConfigPriority is the priority of the generated raw config.
const RawConfigPriority = 10

// RawConfig is the raw stanza attached to every generated configuration. It
// sets "allowas-in origin" on each neighbor of the advertising router.
//
// In DefaultVRF mode this string is identical for all of a node's
// configurations, and frr-k8s concatenates raw configs without deduplicating
// them (joinRawConfigs in internal/controller/api_to_config.go), so the merged
// config carries one copy per network.
func RawConfig(w Workload, network int) string {
	var b strings.Builder
	if w.Mode == DefaultVRF {
		fmt.Fprintf(&b, "router bgp %d\n", LocalASN)
	} else {
		fmt.Fprintf(&b, "router bgp %d vrf %s\n", LocalASN, VRFName(network))
	}
	b.WriteString(" address-family ipv4 unicast\n")
	for peer := range w.NeighborsPerNetwork {
		fmt.Fprintf(&b, "  neighbor %s allowas-in origin\n", PeerAddress(w, network, peer))
	}
	b.WriteString(" exit-address-family\nexit\n!\n")
	return b.String()
}

// NetworkName is the name of the network with the given index.
func NetworkName(network int) string { return fmt.Sprintf("net-%d", network) }

// VRFName is the Linux VRF device a network maps to. Kept under IFNAMSIZ.
func VRFName(network int) string { return fmt.Sprintf("vrf-%d", network) }

func routerID(node int) string { return fmt.Sprintf("10.255.%d.%d", node/256, node%256) }

// prefixes gives every network its own subnets, so that the prefix lists the
// template renders per neighbor differ between networks as they would in a real
// cluster. They depend on the network and not on the node, as for a network
// that spans every node.
func prefixes(network, count int) []string {
	res := make([]string, 0, count)
	for i := range count {
		n := network*count + i
		res = append(res, fmt.Sprintf("10.%d.%d.0/24", n/256, n%256))
	}
	return res
}

// PeerAddress is the neighbor address for one (network, peer) pair.
//
// In DefaultVRF mode every object names the same peers, so the merge collapses
// them into one neighbor per peer whose ToAdvertise list accumulates every
// network's prefix. In PerVRF mode each VRF needs its own path to the fabric
// and so its own peers.
func PeerAddress(w Workload, network, peer int) string {
	if w.Mode == DefaultVRF {
		return fmt.Sprintf("192.168.255.%d", peer+1)
	}
	n := network*w.NeighborsPerNetwork + peer
	return fmt.Sprintf("192.168.%d.%d", n/254, n%254+1)
}
