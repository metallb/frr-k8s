// SPDX-License-Identifier:Apache-2.0

package controller

import (
	"bytes"
	"cmp"
	"fmt"
	"maps"
	"net"
	"reflect"
	"slices"
	"sort"
	"strconv"
	"time"

	v1beta1 "github.com/metallb/frr-k8s/api/v1beta1"
	"github.com/metallb/frr-k8s/internal/community"
	"github.com/metallb/frr-k8s/internal/frr"
	"github.com/metallb/frr-k8s/internal/ipfamily"
	"github.com/metallb/frr-k8s/internal/safeconvert"
	corev1 "k8s.io/api/core/v1"
	v1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/sets"
	"k8s.io/utils/ptr"
)

type ClusterResources struct {
	FRRConfigs      []v1beta1.FRRConfiguration
	PasswordSecrets map[string]corev1.Secret
}

type namedRawConfig struct {
	v1beta1.RawConfig
	configName string
}

func apiToFRR(resources ClusterResources, alwaysBlock []net.IPNet) (*frr.Config, error) {
	res := &frr.Config{
		Routers:     make([]*frr.RouterConfig, 0),
		BFDProfiles: make([]frr.BFDProfile, 0),
	}

	rawConfigs := make([]namedRawConfig, 0)
	routersForVRF := map[string]*frr.RouterConfig{}
	bfdProfilesAllConfigs := map[string]*frr.BFDProfile{}
	for _, cfg := range resources.FRRConfigs {
		bfdProfiles := map[string]*frr.BFDProfile{}
		if cfg.Spec.Raw.Config != "" {
			raw := namedRawConfig{RawConfig: cfg.Spec.Raw, configName: cfg.Name}
			rawConfigs = append(rawConfigs, raw)
		}

		for _, b := range cfg.Spec.BGP.BFDProfiles {
			frrBFDProfile := bfdProfileToFRR(b)
			// Handling profiles local to the current config
			if _, found := bfdProfiles[frrBFDProfile.Name]; found {
				return nil, fmt.Errorf("duplicate bfd profile name %s in config %s", frrBFDProfile.Name, cfg.Name)
			}
			bfdProfiles[frrBFDProfile.Name] = frrBFDProfile

			// Checking that profiles named after the same name in different configs carry the same
			// values
			old, found := bfdProfilesAllConfigs[frrBFDProfile.Name]
			if found && !reflect.DeepEqual(old, frrBFDProfile) {
				return nil, fmt.Errorf("duplicate bfd profile name %s with different values for config %s", frrBFDProfile.Name, cfg.Name)
			}

			if !found {
				bfdProfilesAllConfigs[frrBFDProfile.Name] = frrBFDProfile
			}
		}

		alwaysBlockFRR := alwaysBlockToFRR(alwaysBlock)
		routersPrefixes := prefixesForVRFs(cfg.Spec.BGP.Routers)

		for _, r := range cfg.Spec.BGP.Routers {
			if err := validatePrefixes(r.Prefixes); err != nil {
				return nil, err
			}

			if err := validateImportVRFs(r, routersPrefixes); err != nil {
				return nil, err
			}

			allPrefixes := make([]string, len(r.Prefixes))
			copy(allPrefixes, r.Prefixes)

			importedPrefixes, err := importedPrefixes(r, routersPrefixes)
			if err != nil {
				return nil, err
			}
			allPrefixes = append(allPrefixes, importedPrefixes...)

			if err := validateOutgoingPrefixes(allPrefixes, r); err != nil {
				return nil, err
			}

			routerCfg, err := routerToFRRConfig(r, alwaysBlockFRR, resources.PasswordSecrets, bfdProfiles, allPrefixes)
			if err != nil {
				return nil, err
			}

			if err := validateRouterConfig(routerCfg); err != nil {
				return nil, err
			}

			curr, ok := routersForVRF[r.VRF]
			if !ok {
				routersForVRF[r.VRF] = routerCfg
				continue
			}

			curr, err = mergeRouterSettings(curr, routerCfg)
			if err != nil {
				return nil, err
			}

			curr.IPV4Prefixes = append(curr.IPV4Prefixes, routerCfg.IPV4Prefixes...)
			curr.IPV6Prefixes = append(curr.IPV6Prefixes, routerCfg.IPV6Prefixes...)
			curr.ImportVRFs = append(curr.ImportVRFs, routerCfg.ImportVRFs...)
			routersForVRF[r.VRF] = curr
		}
	}

	// Only the final router needs a sorted union of routes from all inputs.
	for _, r := range routersForVRF {
		slices.Sort(r.IPV4Prefixes)
		r.IPV4Prefixes = slices.Compact(r.IPV4Prefixes)
		slices.Sort(r.IPV6Prefixes)
		r.IPV6Prefixes = slices.Compact(r.IPV6Prefixes)
		slices.Sort(r.ImportVRFs)
		r.ImportVRFs = slices.Compact(r.ImportVRFs)
	}
	if err := validateEVPN(routersForVRF); err != nil {
		return nil, err
	}

	res.Routers = sortMap(routersForVRF)
	res.ExtraConfig = joinRawConfigs(rawConfigs)
	res.BFDProfiles = sortMapPtr(bfdProfilesAllConfigs)

	return res, nil
}

func routerToFRRConfig(r v1beta1.Router, alwaysBlock []frr.IncomingFilter, secrets map[string]corev1.Secret, bfdProfiles map[string]*frr.BFDProfile, routerPrefixes []string) (*frr.RouterConfig, error) {
	res := &frr.RouterConfig{
		MyASN:        r.ASN,
		RouterID:     r.ID,
		VRF:          r.VRF,
		Neighbors:    make([]*frr.NeighborConfig, 0),
		IPV4Prefixes: ipfamily.FilterPrefixes(r.Prefixes, ipfamily.IPv4),
		IPV6Prefixes: ipfamily.FilterPrefixes(r.Prefixes, ipfamily.IPv6),
		ImportVRFs:   make([]string, 0),
	}

	for _, n := range r.Neighbors {
		if n.LocalASN != 0 && n.ASN != 0 && n.ASN == r.ASN {
			return nil, fmt.Errorf("neighbor %s: localASN is not supported for iBGP sessions (neighbor ASN %d equals router ASN)", neighborName(n), n.ASN)
		}
		frrNeigh, err := neighborToFRR(n, routerPrefixes, alwaysBlock, r.VRF, secrets, bfdProfiles, r.ASN)
		if err != nil {
			return nil, fmt.Errorf("failed to process neighbor %s for router %d-%s: %w", neighborName(n), r.ASN, r.VRF, err)
		}
		res.Neighbors = append(res.Neighbors, frrNeigh)
	}

	for _, v := range r.Imports {
		res.ImportVRFs = append(res.ImportVRFs, v.VRF)
	}

	res.EVPN = evpnToFRR(r.EVPN)

	return res, nil
}

func neighborToFRR(n v1beta1.Neighbor, prefixesInRouter []string, alwaysBlock []frr.IncomingFilter, routerVRF string, passwordSecrets map[string]corev1.Secret, bfdProfiles map[string]*frr.BFDProfile, routerASN uint32) (*frr.NeighborConfig, error) {
	if n.Address == "" && n.Interface == "" {
		return nil, fmt.Errorf("neighbor with ASN %s has no address and no interface", asnFor(n))
	}

	if n.Address != "" && n.Interface != "" {
		return nil, fmt.Errorf("neighbor %s has both Address and Interface specified", neighborName(n))
	}

	if _, ok := bfdProfiles[n.BFDProfile]; n.BFDProfile != "" && !ok {
		return nil, fmt.Errorf("neighbor %s referencing non existing BFDProfile %s", neighborName(n), n.BFDProfile)
	}

	if n.ASN == 0 && n.DynamicASN == "" {
		return nil, fmt.Errorf("neighbor %s has no ASN or DynamicASN specified", neighborName(n))
	}

	if n.ASN != 0 && n.DynamicASN != "" {
		return nil, fmt.Errorf("neighbor %s has both ASN and DynamicASN specified", neighborName(n))
	}

	if n.DynamicASN != "" && n.DynamicASN != v1beta1.InternalASNMode && n.DynamicASN != v1beta1.ExternalASNMode {
		return nil, fmt.Errorf("neighbor %s has invalid DynamicASN %s specified, must be one of %s,%s", neighborName(n), n.DynamicASN, v1beta1.InternalASNMode, v1beta1.ExternalASNMode)
	}

	neighborFamily, err := addressFamilyForNeighbor(n)
	if err != nil {
		return nil, fmt.Errorf("failed to find ipfamily for neighbor %s, err: %w", neighborName(n), err)
	}
	res := &frr.NeighborConfig{
		Name:            neighborName(n),
		ASN:             asnFor(n),
		LocalASN:        n.LocalASN,
		SrcAddr:         n.SourceAddress,
		Addr:            n.Address,
		Iface:           n.Interface,
		Port:            n.Port,
		IPFamily:        neighborFamily,
		EBGPMultiHop:    n.EBGPMultiHop,
		BFDProfile:      n.BFDProfile,
		GracefulRestart: n.EnableGracefulRestart,
		VRFName:         routerVRF,
		AlwaysBlock:     alwaysBlock,
		AddressFamilies: toStringSlice(n.AddressFamilies),
		AllowAsIn:       string(n.AllowAsIn),
	}

	res.HoldTime, res.KeepaliveTime, err = parseTimers(n.HoldTime, n.KeepaliveTime)
	if err != nil {
		return nil, fmt.Errorf("invalid timers for neighbor %s, err: %w", neighborName(n), err)
	}

	if n.ConnectTime != nil {
		res.ConnectTime = ptr.To(int64(n.ConnectTime.Duration / time.Second))
	}

	res.Password, err = passwordForNeighbor(n, passwordSecrets)
	if err != nil {
		return nil, err
	}
	res.Outgoing, err = toAdvertiseToFRR(res, n.ToAdvertise, prefixesInRouter, routerASN)
	if err != nil {
		return nil, err
	}
	res.Incoming, err = toReceiveToFRR(n.ToReceive)
	if err != nil {
		return nil, err
	}
	return res, nil
}

func addressFamilyForNeighbor(n v1beta1.Neighbor) (ipfamily.Family, error) {
	neighborFamily := ipfamily.Unknown
	if n.Address != "" {
		f, err := ipfamily.ForAddresses(n.Address)
		if err != nil {
			return ipfamily.Unknown, fmt.Errorf("failed to find ipfamily for %s, %w", n.Address, err)
		}
		neighborFamily = f
	}
	if n.Interface != "" || n.DualStackAddressFamily {
		neighborFamily = ipfamily.DualStack
	}
	return neighborFamily, nil
}

func passwordForNeighbor(n v1beta1.Neighbor, passwordSecrets map[string]corev1.Secret) (string, error) {
	if n.Password != "" && n.PasswordSecret.Name != "" {
		return "", fmt.Errorf("neighbor %s specifies both cleartext password and secret ref", neighborName(n))
	}

	if n.Password != "" {
		return n.Password, nil
	}

	if n.PasswordSecret.Name == "" {
		return "", nil
	}

	secret, ok := passwordSecrets[n.PasswordSecret.Name]
	if !ok {
		return "", TransientError{Message: fmt.Sprintf("secret %s not found for neighbor %s", n.PasswordSecret.Name, neighborName(n))}
	}
	if secret.Type != corev1.SecretTypeBasicAuth {
		return "", fmt.Errorf("secret type mismatch on %q/%q, type %q is expected ", secret.Namespace,
			secret.Name, corev1.SecretTypeBasicAuth)
	}
	srcPass, ok := secret.Data["password"]
	if !ok {
		return "", fmt.Errorf("password field not specified in the secret %q/%q", secret.Namespace, secret.Name)
	}
	return string(srcPass), nil
}

func toAdvertiseToFRR(neighbor *frr.NeighborConfig, toAdvertise v1beta1.Advertise, prefixesInRouter []string, routerASN uint32) (frr.AllowedOut, error) {
	neighborIPFamilies := []ipfamily.Family{neighbor.IPFamily}
	if neighbor.IPFamily == ipfamily.DualStack {
		neighborIPFamilies = []ipfamily.Family{ipfamily.IPv4, ipfamily.IPv6}
	}
	prefixesForFamily := map[ipfamily.Family]sets.Set[string]{
		ipfamily.IPv4: prefixesToAdvertiseForFamily(toAdvertise, prefixesInRouter, ipfamily.IPv4),
		ipfamily.IPv6: prefixesToAdvertiseForFamily(toAdvertise, prefixesInRouter, ipfamily.IPv6),
	}

	res := frr.AllowedOut{
		PrefixesV4:                     make([]string, 0),
		PrefixesV6:                     make([]string, 0),
		LocalPrefPrefixesModifiers:     make([]frr.LocalPrefPrefixList, 0),
		CommunityPrefixesModifiers:     make([]frr.CommunityPrefixList, 0),
		AsPathPrependPrefixesModifiers: make([]frr.AsPathPrependPrefixList, 0),
	}

	if neighborHasIPFamily(neighbor, ipfamily.IPv4) {
		res.PrefixesV4 = sets.List(prefixesForFamily[ipfamily.IPv4])
	}
	if neighborHasIPFamily(neighbor, ipfamily.IPv6) {
		res.PrefixesV6 = sets.List(prefixesForFamily[ipfamily.IPv6])
	}
	var err error
	res.NextHopV4, res.NextHopV6, err = nextHopToFRR(neighbor, toAdvertise.NextHop)
	if err != nil {
		return frr.AllowedOut{}, err
	}

	// map per ip family per local preference
	localPreferencePrefixLists := map[string]frr.LocalPrefPrefixList{}
	// map per ip family per community
	communityPrefixLists := map[string]frr.CommunityPrefixList{}
	// map per ip family per AS path prepending
	asPathPrependPrefixLists := map[string]frr.AsPathPrependPrefixList{}

	for _, ipFamily := range neighborIPFamilies {
		var err error
		localPreferencePrefixLists, err = prefixesWithLocalPrefToFRR(localPreferencePrefixLists, neighbor, toAdvertise, ipFamily, prefixesForFamily[ipFamily])
		if err != nil {
			return frr.AllowedOut{}, fmt.Errorf("failed to process local pref for neighbor %s, err: %w", neighbor.Name, err)
		}
		communityPrefixLists, err = prefixesWithCommunityToFRR(communityPrefixLists, neighbor, toAdvertise, ipFamily, prefixesForFamily[ipFamily])
		if err != nil {
			return frr.AllowedOut{}, fmt.Errorf("failed to process local pref for neighbor %s, err: %w", neighbor.Name, err)
		}

		asPathPrependPrefixLists, err = prefixesWithAsPathPrependToFRR(asPathPrependPrefixLists, neighbor, toAdvertise, ipFamily, prefixesForFamily[ipFamily], routerASN)
		if err != nil {
			return frr.AllowedOut{}, fmt.Errorf("failed to process as-path prepend for neighbor %s, err: %w", neighbor.Name, err)
		}
	}
	res.LocalPrefPrefixesModifiers = sortMap(localPreferencePrefixLists)
	res.CommunityPrefixesModifiers = sortMap(communityPrefixLists)
	res.AsPathPrependPrefixesModifiers = sortMap(asPathPrependPrefixLists)

	return res, nil
}

func nextHopToFRR(neighbor *frr.NeighborConfig, nextHop v1beta1.NextHop) (string, string, error) {
	if nextHop.IPv4 != "" {
		ip := net.ParseIP(nextHop.IPv4)
		if ip == nil || ip.To4() == nil {
			return "", "", fmt.Errorf("invalid ipv4 next hop %q for neighbor %s", nextHop.IPv4, neighbor.Name)
		}
		if !neighborHasIPFamily(neighbor, ipfamily.IPv4) {
			return "", "", fmt.Errorf("ipv4 next hop %q set for neighbor %s without an ipv4 address family",
				nextHop.IPv4, neighbor.Name)
		}
	}

	if nextHop.IPv6 != "" {
		ip := net.ParseIP(nextHop.IPv6)
		if ip == nil || ip.To4() != nil {
			return "", "", fmt.Errorf("invalid ipv6 next hop %q for neighbor %s", nextHop.IPv6, neighbor.Name)
		}
		if !neighborHasIPFamily(neighbor, ipfamily.IPv6) {
			return "", "", fmt.Errorf("ipv6 next hop %q set for neighbor %s without an ipv6 address family",
				nextHop.IPv6, neighbor.Name)
		}
	}

	return nextHop.IPv4, nextHop.IPv6, nil
}

func prefixesWithLocalPrefToFRR(toAdd map[string]frr.LocalPrefPrefixList, neighbor *frr.NeighborConfig, toAdvertise v1beta1.Advertise, ipFamily ipfamily.Family, routerPrefixes sets.Set[string]) (map[string]frr.LocalPrefPrefixList, error) {
	frrFamily := frrIPFamily(ipFamily)
	for _, prefixes := range toAdvertise.PrefixesWithLocalPref {
		key := localPrefPrefixListKey(prefixes.LocalPref, frrFamily)

		if _, ok := toAdd[key]; ok {
			return nil, fmt.Errorf("local preference %d is already defined", prefixes.LocalPref)
		}

		localPrefPrefixList := frr.LocalPrefPrefixList{
			PrefixList: frr.PrefixList{
				Name:     localPrefPrefixListName(neighbor.ID(), prefixes.LocalPref, frrFamily),
				IPFamily: frrFamily,
				Prefixes: sets.New[string](),
			},
			LocalPref: prefixes.LocalPref,
		}

		ipfamilyPrefixes := ipfamily.FilterPrefixes(prefixes.Prefixes, ipFamily)
		if len(ipfamilyPrefixes) == 0 {
			continue
		}
		for _, prefix := range ipfamilyPrefixes {
			if !routerPrefixes.Has(prefix) {
				return nil, fmt.Errorf("localPref %d associated to non existing prefix %s", prefixes.LocalPref, prefix)
			}
			if localPrefPrefixList.Prefixes.Has(prefix) {
				return nil, fmt.Errorf("prefix %s is already defined for local preference %d", prefix, prefixes.LocalPref)
			}

			localPrefPrefixList.Prefixes.Insert(prefix)
		}
		toAdd[key] = localPrefPrefixList
	}
	return toAdd, nil
}

func prefixesWithCommunityToFRR(toAdd map[string]frr.CommunityPrefixList, neighbor *frr.NeighborConfig, toAdvertise v1beta1.Advertise, ipFamily ipfamily.Family, routerPrefixes sets.Set[string]) (map[string]frr.CommunityPrefixList, error) {
	for _, prefixes := range toAdvertise.PrefixesWithCommunity {
		c, err := community.New(prefixes.Community)
		if err != nil {
			return nil, fmt.Errorf("invalid community %s, err: %w", prefixes.Community, err)
		}
		frrFamily := frrIPFamily(ipFamily)

		key := communityPrefixListKey(c, frrFamily)
		if _, ok := toAdd[key]; ok {
			return nil, fmt.Errorf("community %s is already defined", prefixes.Community)
		}

		communityPrefixList := frr.CommunityPrefixList{
			PrefixList: frr.PrefixList{
				Name:     communityPrefixListName(neighbor.ID(), c, frrFamily),
				IPFamily: frrFamily,
				Prefixes: sets.New[string](),
			},
			Community: c,
		}

		ipfamilyPrefixes := ipfamily.FilterPrefixes(prefixes.Prefixes, ipFamily)
		if len(ipfamilyPrefixes) == 0 {
			continue
		}
		for _, prefix := range ipfamilyPrefixes {
			if !routerPrefixes.Has(prefix) {
				return nil, fmt.Errorf("prefix %s is advertised for community %s but it's not in the advertisement list of the neighbor", prefix, c)
			}
			if communityPrefixList.Prefixes.Has(prefix) {
				return nil, fmt.Errorf("prefix %s is already defined for community %s", prefix, c)
			}
			communityPrefixList.Prefixes.Insert(prefix)
		}
		toAdd[key] = communityPrefixList
	}
	return toAdd, nil
}

func prefixesWithAsPathPrependToFRR(toAdd map[string]frr.AsPathPrependPrefixList, neighbor *frr.NeighborConfig, toAdvertise v1beta1.Advertise, ipFamily ipfamily.Family, routerPrefixes sets.Set[string], routerASN uint32) (map[string]frr.AsPathPrependPrefixList, error) {
	frrFamily := frrIPFamily(ipFamily)
	for _, prefixes := range toAdvertise.PrefixesWithAsPathPrepend {
		prependCount := prefixes.AsPathPrepend
		if prependCount == 0 {
			return nil, fmt.Errorf("AsPathPrepend can't be zero")
		}

		ipfamilyPrefixes := ipfamily.FilterPrefixes(prefixes.Prefixes, ipFamily)
		if len(ipfamilyPrefixes) == 0 {
			continue
		}

		asnToPrepend := fmt.Sprintf("%d", routerASN)
		if neighbor.LocalASN > 0 {
			asnToPrepend = fmt.Sprintf("%d", neighbor.LocalASN)
		}

		key := asPathPrependPrefixListKey(asnToPrepend, prependCount, frrFamily)
		if _, ok := toAdd[key]; ok {
			return nil, fmt.Errorf("AS path prepending %d is already defined", prefixes.AsPathPrepend)
		}

		asPathPrependPrefixList := frr.AsPathPrependPrefixList{
			PrefixList: frr.PrefixList{
				Name:     asPathPrependPrefixListName(neighbor.ID(), asnToPrepend, prependCount, frrFamily),
				IPFamily: frrFamily,
				Prefixes: sets.New[string](),
			},
			PrependASN:   asnToPrepend,
			PrependCount: prependCount,
		}

		for _, prefix := range ipfamilyPrefixes {
			if !routerPrefixes.Has(prefix) {
				return nil, fmt.Errorf("AS path prepending %d associated to non existing prefix %s", prefixes.AsPathPrepend, prefix)
			}
			if asPathPrependPrefixList.Prefixes.Has(prefix) {
				return nil, fmt.Errorf("prefix %s is already defined for AS path prepending %d", prefix, prefixes.AsPathPrepend)
			}

			asPathPrependPrefixList.Prefixes.Insert(prefix)
		}
		toAdd[key] = asPathPrependPrefixList
	}
	return toAdd, nil
}

func neighborHasIPFamily(neighbor *frr.NeighborConfig, ipFamily ipfamily.Family) bool {
	if neighbor.IPFamily == ipfamily.DualStack {
		return true
	}
	return neighbor.IPFamily == ipFamily
}

func prefixesToAdvertiseForFamily(toAdvertise v1beta1.Advertise, prefixesInRouter []string, ipFamily ipfamily.Family) sets.Set[string] {
	res := sets.New[string]()
	prefixesForFamily := ipfamily.FilterPrefixes(prefixesInRouter, ipFamily)
	if toAdvertise.Allowed.Mode == v1beta1.AllowAll {
		for _, p := range prefixesForFamily {
			res.Insert(p)
		}
		return res
	}

	for _, p := range toAdvertise.Allowed.Prefixes {
		prefixFamily := ipfamily.ForCIDRString(p)
		if prefixFamily == ipFamily {
			res.Insert(p)
		}
	}
	return res
}

func frrIPFamily(ipFamily ipfamily.Family) string {
	if ipFamily == ipfamily.IPv6 {
		return "ipv6"
	}
	return "ip"
}

func localPrefPrefixListName(neighborID string, localPreference uint32, ipFamily string) string {
	return fmt.Sprintf("%s-%d-%s-localpref-prefixes", neighborID, localPreference, ipFamily)
}

func communityPrefixListName(neighborID string, comm community.BGPCommunity, ipFamily string) string {
	if community.IsLarge(comm) {
		return fmt.Sprintf("%s-large:%s-%s-community-prefixes", neighborID, comm, ipFamily)
	}
	return fmt.Sprintf("%s-%s-%s-community-prefixes", neighborID, comm, ipFamily)
}

func asPathPrependPrefixListName(neighborID string, asnToPrepend string, prependCount uint8, ipFamily string) string {
	return fmt.Sprintf("%s-%s-%d-%s-aspathprepend-prefixes", neighborID, asnToPrepend, prependCount, ipFamily)
}

func communityPrefixListKey(comm community.BGPCommunity, frrAddressFamily string) string {
	return fmt.Sprintf("%s-%s", comm, frrAddressFamily)
}

func localPrefPrefixListKey(localPref uint32, frrAddressFamily string) string {
	return fmt.Sprintf("%d-%s", localPref, frrAddressFamily)
}

func asPathPrependPrefixListKey(asnToPrepend string, prependCount uint8, frrAddressFamily string) string {
	return fmt.Sprintf("%s-%d-%s", asnToPrepend, prependCount, frrAddressFamily)
}

func toReceiveToFRR(toReceive v1beta1.Receive) (frr.AllowedIn, error) {
	res := frr.AllowedIn{
		PrefixesV4: make([]frr.IncomingFilter, 0),
		PrefixesV6: make([]frr.IncomingFilter, 0),
	}
	if toReceive.Allowed.Mode == v1beta1.AllowAll {
		res.All = true
		return res, nil
	}
	for _, s := range toReceive.Allowed.Prefixes {
		filter, err := filterForSelector(s)
		if err != nil {
			return frr.AllowedIn{}, err
		}
		if filter.IPFamily == ipfamily.IPv4 {
			res.PrefixesV4 = append(res.PrefixesV4, filter)
			continue
		}
		res.PrefixesV6 = append(res.PrefixesV6, filter)
	}
	sort.Slice(res.PrefixesV4, func(i, j int) bool {
		return res.PrefixesV4[i].LessThan(res.PrefixesV4[j])
	})
	sort.Slice(res.PrefixesV6, func(i, j int) bool {
		return res.PrefixesV6[i].LessThan(res.PrefixesV6[j])
	})
	return res, nil
}

func filterForSelector(selector v1beta1.PrefixSelector) (frr.IncomingFilter, error) {
	_, cidr, err := net.ParseCIDR(selector.Prefix)
	if err != nil {
		return frr.IncomingFilter{}, fmt.Errorf("failed to parse prefix %s: %w", selector.Prefix, err)
	}
	maskLen, _ := cidr.Mask.Size()
	maskLenUint, err := safeconvert.IntToUInt32(maskLen)
	if err != nil {
		return frr.IncomingFilter{}, fmt.Errorf("failed to convert maskLen from CIDR %s to uint32: %w", cidr, err)
	}
	err = validateSelectorLengths(maskLenUint, selector.LE, selector.GE)
	if err != nil {
		return frr.IncomingFilter{}, err
	}

	family := ipfamily.ForCIDRString(selector.Prefix)

	return frr.IncomingFilter{
		Prefix:   selector.Prefix,
		IPFamily: family,
		GE:       selector.GE,
		LE:       selector.LE,
	}, nil
}

// validateSelectorLengths checks the lengths respect the following
// condition: mask length <= ge <= le
func validateSelectorLengths(mask, le, ge uint32) error {
	if ge == 0 && le == 0 {
		return nil
	}
	if le > 0 && ge > le {
		return fmt.Errorf("invalid selector lengths: ge %d is bigger than le %d", ge, le)
	}
	if le > 0 && mask > le {
		return fmt.Errorf("invalid selector lengths: cidr mask %d is bigger than le %d", mask, le)
	}
	if ge > 0 && mask > ge {
		return fmt.Errorf("invalid selector lengths: cidr mask %d is bigger than ge %d", mask, ge)
	}
	return nil
}

func validateImportVRFs(r v1beta1.Router, allVRFs map[string][]string) error {
	for _, i := range r.Imports {
		if i.VRF == "default" {
			continue
		}
		if _, ok := allVRFs[i.VRF]; !ok {
			return fmt.Errorf("router %d-%s imports vrf %s which is not defined", r.ASN, r.VRF, i.VRF)
		}
	}
	return nil
}

func validateOutgoingPrefixes(prefixesInRouter []string, routerConfig v1beta1.Router) error {
	prefixesSet := sets.New(prefixesInRouter...)
	for _, n := range routerConfig.Neighbors {
		neighborFamily, err := addressFamilyForNeighbor(n)
		if err != nil {
			return fmt.Errorf("failed to find ipfamily for neighbor %s, err: %w", neighborName(n), err)
		}

		localPrefForPrefix := map[string]uint32{}
		for _, prefixes := range n.ToAdvertise.PrefixesWithLocalPref {
			if err := validatePrefixesForNeighborFamily(prefixes.Prefixes, neighborFamily); err != nil {
				return fmt.Errorf("invalid prefixes %s for localpref %d for neighbor %s, err: %w", prefixes.Prefixes, prefixes.LocalPref, neighborName(n), err)
			}

			for _, p := range prefixes.Prefixes { // check for multiple local prefs on the same prefix
				if existing, ok := localPrefForPrefix[p]; ok && existing != prefixes.LocalPref {
					return fmt.Errorf("prefix %s is configured with both local preference %d and %d", prefixes.Prefixes, existing, prefixes.LocalPref)
				}
				localPrefForPrefix[p] = prefixes.LocalPref
			}
		}

		asPathPrependForPrefix := map[string]uint8{}
		for _, prefixes := range n.ToAdvertise.PrefixesWithAsPathPrepend {
			if err := validatePrefixesForNeighborFamily(prefixes.Prefixes, neighborFamily); err != nil {
				return fmt.Errorf("invalid prefixes %s for asPathPrepend %d for neighbor %s, err: %w", prefixes.Prefixes, prefixes.AsPathPrepend, neighborName(n), err)
			}

			for _, p := range prefixes.Prefixes { // check for multiple as path prepend on the same prefix
				if existing, ok := asPathPrependForPrefix[p]; ok && existing != prefixes.AsPathPrepend {
					return fmt.Errorf("prefix %s is configured with both as path prepend %d and %d", prefixes.Prefixes, existing, prefixes.AsPathPrepend)
				}
				asPathPrependForPrefix[p] = prefixes.AsPathPrepend
			}
		}

		for _, prefixes := range n.ToAdvertise.PrefixesWithCommunity {
			if err := validatePrefixesForNeighborFamily(prefixes.Prefixes, neighborFamily); err != nil {
				return fmt.Errorf("invalid prefixes %s for community %s for neighbor %s, err: %w", prefixes.Prefixes, prefixes.Community, neighborName(n), err)
			}
		}

		if n.ToAdvertise.Allowed.Mode == v1beta1.AllowAll {
			continue
		}

		if err := validatePrefixesForNeighborFamily(n.ToAdvertise.Allowed.Prefixes, neighborFamily); err != nil {
			return fmt.Errorf("invalid allowed prefixes %s for neighbor %s, err: %w", n.ToAdvertise.Allowed.Prefixes, neighborName(n), err)
		}
		for _, p := range n.ToAdvertise.Allowed.Prefixes {
			if !prefixesSet.Has(p) {
				return fmt.Errorf("trying to advertise non configured prefix %s to neighbor %s, vrf %s", p, neighborName(n), routerConfig.VRF)
			}
		}
	}
	return nil
}

func asnFor(n v1beta1.Neighbor) string {
	asn := strconv.FormatUint(uint64(n.ASN), 10)
	if n.DynamicASN != "" {
		asn = string(n.DynamicASN)
	}

	return asn
}

func neighborName(n v1beta1.Neighbor) string {
	if n.Address == "" {
		return fmt.Sprintf("%s@%s", asnFor(n), n.Interface)
	}
	return fmt.Sprintf("%s@%s", asnFor(n), n.Address)
}

func bfdProfileToFRR(bfdProfile v1beta1.BFDProfile) *frr.BFDProfile {
	res := &frr.BFDProfile{
		Name:             bfdProfile.Name,
		ReceiveInterval:  bfdProfile.ReceiveInterval,
		TransmitInterval: bfdProfile.TransmitInterval,
		DetectMultiplier: bfdProfile.DetectMultiplier,
		EchoInterval:     bfdProfile.EchoInterval,
		MinimumTTL:       bfdProfile.MinimumTTL,
	}

	if bfdProfile.EchoMode != nil {
		res.EchoMode = *bfdProfile.EchoMode
	}
	if bfdProfile.PassiveMode != nil {
		res.PassiveMode = *bfdProfile.PassiveMode
	}

	return res
}

func sortMapPtr[K cmp.Ordered, T any](toSort map[K]*T) []T {
	keys := slices.Sorted(maps.Keys(toSort))
	res := make([]T, 0, len(keys))
	for _, k := range keys {
		res = append(res, *toSort[k])
	}
	return res
}

func sortMap[K cmp.Ordered, T any](toSort map[K]T) []T {
	keys := slices.Sorted(maps.Keys(toSort))
	res := make([]T, 0, len(keys))
	for _, k := range keys {
		res = append(res, toSort[k])
	}
	return res
}

func joinRawConfigs(raw []namedRawConfig) string {
	sort.Slice(raw, func(i, j int) bool {
		if raw[i].Priority == raw[j].Priority {
			return raw[i].configName < raw[j].configName
		}
		return raw[i].Priority < raw[j].Priority
	})
	res := bytes.Buffer{}
	for _, r := range raw {
		res.Write([]byte(r.Config))
		res.WriteString("\n")
	}
	return res.String()
}

func alwaysBlockToFRR(cidrs []net.IPNet) []frr.IncomingFilter {
	res := make([]frr.IncomingFilter, 0, len(cidrs))
	for _, c := range cidrs {
		filter := frr.IncomingFilter{IPFamily: ipfamily.ForCIDR(&c), Prefix: c.String()}
		filter.LE = uint32(32)
		if filter.IPFamily == ipfamily.IPv6 {
			filter.LE = uint32(128)
		}
		res = append(res, filter)
	}
	return res
}

func parseTimers(ht, ka *v1.Duration) (*int64, *int64, error) {
	if ht == nil && ka != nil || ht != nil && ka == nil {
		return nil, nil, fmt.Errorf("one of KeepaliveTime/HoldTime specified, both must be set or none")
	}

	if ht == nil && ka == nil {
		return nil, nil, nil
	}

	holdTime := ht.Duration
	keepaliveTime := ka.Duration

	rounded := time.Duration(int(ht.Seconds())) * time.Second
	if rounded != 0 && rounded < 3*time.Second {
		return nil, nil, fmt.Errorf("invalid hold time %q: must be 0 or >=3s", ht)
	}

	if keepaliveTime > holdTime {
		return nil, nil, fmt.Errorf("invalid keepaliveTime %q, must be lower than holdTime %q", ka, ht)
	}

	htSeconds := int64(holdTime / time.Second)
	kaSeconds := int64(keepaliveTime / time.Second)

	return &htSeconds, &kaSeconds, nil
}

func validatePrefixes(prefixes []string) error {
	for _, p := range prefixes {
		if ipfamily.ForCIDRString(p) == ipfamily.Unknown {
			return fmt.Errorf("unknown ipfamily for %s", p)
		}
	}
	return nil
}

func validatePrefixesForNeighborFamily(prefixes []string, family ipfamily.Family) error {
	for _, p := range prefixes {
		if ipfamily.ForCIDRString(p) == ipfamily.Unknown {
			return fmt.Errorf("unknown ipfamily for %s", p)
		}
		if !ipfamily.MatchesPrefix(family, p) {
			return fmt.Errorf("prefix %s is not compatible with the ipfamily %s", p, family)
		}
	}
	return nil
}

func prefixesForVRFs(routers []v1beta1.Router) map[string][]string {
	res := map[string][]string{}
	for _, r := range routers {
		res[r.VRF] = r.Prefixes
	}
	return res
}

func importedPrefixes(r v1beta1.Router, prefixesInRouter map[string][]string) ([]string, error) {
	res := []string{}
	for _, i := range r.Imports {
		vrf := i.VRF
		if i.VRF == "default" { // we use default when importing, but leave empty when declaring
			vrf = ""
		}
		imported, ok := prefixesInRouter[vrf]
		if !ok {
			return nil, fmt.Errorf("vrf %s not found in prefixes in router", vrf)
		}
		res = append(res, imported...)
	}
	return res, nil
}

func validateRouterConfig(r *frr.RouterConfig) error {
	// merging with itself to validate neighbor list
	_, err := mergeRouterConfigs(r, r)
	return err
}

func evpnToFRR(e *v1beta1.EVPNConfig) *frr.EVPNConfig {
	if e == nil {
		return nil
	}

	res := &frr.EVPNConfig{
		AdvertiseSVI: e.AdvertiseSVI,
	}

	if e.AdvertiseVNIs != nil {
		res.AdvertiseVNIs = ptr.To(string(*e.AdvertiseVNIs))
	}

	for _, l2 := range e.L2VNIs {
		res.L2VNIs = append(res.L2VNIs, frr.L2VNI{
			VNI:           l2.VNI,
			VNIProperties: vniPropertiesToFRR(l2.VNIProperties),
		})
	}

	if e.L3VNI != nil {
		res.L3VNI = &frr.L3VNI{
			VNI:               e.L3VNI.VNI,
			VNIProperties:     vniPropertiesToFRR(e.L3VNI.VNIProperties),
			AdvertisePrefixes: toStringSlice(e.L3VNI.AdvertisePrefixes),
		}
	}

	return res
}

func vniPropertiesToFRR(v v1beta1.VNIProperties) frr.VNIProperties {
	return frr.VNIProperties{
		RD:        string(v.RD),
		ImportRTs: toStringSlice(v.ImportRTs),
		ExportRTs: toStringSlice(v.ExportRTs),
	}
}

func toStringSlice[T ~string](src []T) []string {
	if src == nil {
		return nil
	}
	res := make([]string, len(src))
	for i, v := range src {
		res[i] = string(v)
	}
	return res
}

func validateEVPN(routersForVRF map[string]*frr.RouterConfig) error {
	for vrf, r := range routersForVRF {
		if err := validateEVPNConfig(r); err != nil {
			return fmt.Errorf("invalid EVPN configuration for vrf %q: %w", vrf, err)
		}
	}
	return validateUniqueVNIs(routersForVRF)
}

func validateEVPNConfig(r *frr.RouterConfig) error {
	if r.EVPN == nil {
		return nil
	}

	hasEVPNNeighbor := false
	for _, n := range r.Neighbors {
		if slices.Contains(n.AddressFamilies, string(v1beta1.AddressFamilyEVPN)) {
			hasEVPNNeighbor = true
			break
		}
	}

	if evpnNeedsNeighbor(r.EVPN) && !hasEVPNNeighbor {
		return fmt.Errorf("advertiseVNIs=All, advertiseSVI and l2vnis require at least one neighbor with evpn address family")
	}

	if r.EVPN.L3VNI != nil && len(r.Neighbors) > 0 {
		return fmt.Errorf("l3vni can only be configured on routers with no neighbors")
	}

	return nil
}

func evpnNeedsNeighbor(evpn *frr.EVPNConfig) bool {
	hasAdvertiseAll := evpn.AdvertiseVNIs != nil && *evpn.AdvertiseVNIs == string(v1beta1.VNIAdvertisementAll)
	return hasAdvertiseAll || evpn.AdvertiseSVI || len(evpn.L2VNIs) > 0
}

func validateUniqueVNIs(routersForVRF map[string]*frr.RouterConfig) error {
	type vniLocation struct {
		vrf     string
		vniType string // "l2vni" or "l3vni"
	}

	seen := map[uint32]vniLocation{}
	for vrf, r := range routersForVRF {
		if r.EVPN == nil {
			continue
		}
		for _, l2 := range r.EVPN.L2VNIs {
			if existing, found := seen[l2.VNI]; found {
				return fmt.Errorf("duplicate VNI %d: configured as %s in vrf %q and as l2vni in vrf %q", l2.VNI, existing.vniType, existing.vrf, vrf)
			}
			seen[l2.VNI] = vniLocation{vrf: vrf, vniType: "l2vni"}
		}
		if r.EVPN.L3VNI != nil {
			if existing, found := seen[r.EVPN.L3VNI.VNI]; found {
				return fmt.Errorf("duplicate VNI %d: configured as %s in vrf %q and as l3vni in vrf %q", r.EVPN.L3VNI.VNI, existing.vniType, existing.vrf, vrf)
			}
			seen[r.EVPN.L3VNI.VNI] = vniLocation{vrf: vrf, vniType: "l3vni"}
		}
	}
	return nil
}
