// SPDX-License-Identifier:Apache-2.0

package frr

import "hash/fnv"

// maxPrefixListSeq is the largest sequence number FRR accepts in a prefix-list.
const maxPrefixListSeq = 4294967295

// prefixListSeqs gives every entry of a prefix-list its sequence number.
//
// The number comes from the entry itself and not from its position in the
// list. FRR identifies an entry by its number, so with positions one added
// prefix renumbers every entry after it, and each of them is removed and
// added again on the next reload. A number derived from the entry stays the
// same whatever else the list holds.
//
// This relies on the order of the entries having no meaning: every list is
// either a set of permits or a single deny.
type prefixListSeqs struct {
	hash func(entry string) uint32
	// used holds the numbers taken so far, by list.
	used map[string]map[uint32]struct{}
}

func newPrefixListSeqs() *prefixListSeqs {
	return &prefixListSeqs{
		hash: func(entry string) uint32 {
			h := fnv.New32a()
			h.Write([]byte(entry))
			return h.Sum32()
		},
		used: map[string]map[uint32]struct{}{},
	}
}

// next returns the sequence number of the given entry of the list. The family
// is "ip" or "ipv6": FRR keeps the lists of the two apart, even under one name.
//
// Two entries of a list can hash to the same number. The one rendered later
// takes the next free number, which is stable too, because the entries are
// rendered in a fixed order.
func (p *prefixListSeqs) next(family, list, entry string) uint32 {
	key := family + " " + list
	taken, found := p.used[key]
	if !found {
		taken = map[uint32]struct{}{}
		p.used[key] = taken
	}

	seq := p.hash(entry)%maxPrefixListSeq + 1
	for {
		if _, inUse := taken[seq]; !inUse {
			break
		}
		seq = seq%maxPrefixListSeq + 1
	}
	taken[seq] = struct{}{}
	return seq
}
