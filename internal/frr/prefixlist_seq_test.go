// SPDX-License-Identifier:Apache-2.0

package frr

import (
	"fmt"
	"strings"
	"testing"

	"github.com/metallb/frr-k8s/internal/ipfamily"
)

func TestPrefixListSeqs(t *testing.T) {
	t.Run("an entry gets the same number whatever else is in the list", func(t *testing.T) {
		alone := newPrefixListSeqs()
		want := alone.next("ip", "list", "192.168.1.0/24")

		crowded := newPrefixListSeqs()
		for i := range 500 {
			crowded.next("ip", "list", fmt.Sprintf("10.%d.0.0/16", i))
		}
		if got := crowded.next("ip", "list", "192.168.1.0/24"); got != want {
			t.Errorf("expected %d, got %d", want, got)
		}
	})

	t.Run("numbers are unique in a list and valid for FRR", func(t *testing.T) {
		seqs := newPrefixListSeqs()
		seen := map[uint32]string{}
		for i := range 20000 {
			entry := fmt.Sprintf("10.%d.%d.0/24", i/256, i%256)
			seq := seqs.next("ip", "list", entry)
			if seq == 0 {
				t.Fatalf("%s got 0, FRR accepts 1 to 4294967295", entry)
			}
			if other, found := seen[seq]; found {
				t.Fatalf("%s and %s both got %d", other, entry, seq)
			}
			seen[seq] = entry
		}
	})

	t.Run("entries with the same hash get the next free number", func(t *testing.T) {
		seqs := newPrefixListSeqs()
		seqs.hash = func(string) uint32 { return 41 }

		if got := seqs.next("ip", "list", "a"); got != 42 {
			t.Errorf("expected 42, got %d", got)
		}
		if got := seqs.next("ip", "list", "b"); got != 43 {
			t.Errorf("expected 43, got %d", got)
		}
		// Lists of another name or family number on their own.
		if got := seqs.next("ip", "other", "a"); got != 42 {
			t.Errorf("expected 42 in another list, got %d", got)
		}
		if got := seqs.next("ipv6", "list", "a"); got != 42 {
			t.Errorf("expected 42 in the list of the other family, got %d", got)
		}
	})

	t.Run("the largest number wraps to the smallest", func(t *testing.T) {
		seqs := newPrefixListSeqs()
		seqs.hash = func(string) uint32 { return maxPrefixListSeq - 1 }

		if got := seqs.next("ip", "list", "a"); got != maxPrefixListSeq {
			t.Errorf("expected %d, got %d", uint32(maxPrefixListSeq), got)
		}
		if got := seqs.next("ip", "list", "b"); got != 1 {
			t.Errorf("expected 1, got %d", got)
		}
	})
}

// prefixListLines returns the prefix-list lines of a rendered configuration.
func prefixListLines(t *testing.T, config *Config) map[string]struct{} {
	t.Helper()
	rendered, err := templateConfig(config)
	if err != nil {
		t.Fatalf("failed to render: %v", err)
	}
	lines := map[string]struct{}{}
	for line := range strings.SplitSeq(rendered, "\n") {
		if strings.Contains(line, " prefix-list ") && strings.Contains(line, " seq ") {
			lines[line] = struct{}{}
		}
	}
	return lines
}

func TestAddingAPrefixKeepsThePrefixListEntries(t *testing.T) {
	configWith := func(prefixes []string) *Config {
		return &Config{
			Routers: []*RouterConfig{{
				MyASN:        65000,
				IPV4Prefixes: prefixes,
				Neighbors: []*NeighborConfig{{
					IPFamily: ipfamily.IPv4,
					ASN:      "65001",
					Addr:     "192.168.1.2",
					Outgoing: AllowedOut{PrefixesV4: prefixes},
				}},
			}},
		}
	}

	var prefixes []string
	for i := range 200 {
		prefixes = append(prefixes, fmt.Sprintf("10.%d.0.0/16", 20+i))
	}
	before := prefixListLines(t, configWith(prefixes))

	// Sorts before every other prefix, the position that moves all the others.
	grown := append([]string{"10.1.0.0/16"}, prefixes...)
	after := prefixListLines(t, configWith(grown))

	for line := range before {
		if _, found := after[line]; !found {
			t.Errorf("entry changed when a prefix was added: %s", line)
		}
	}
	added := 0
	for line := range after {
		if _, found := before[line]; !found {
			added++
			if !strings.Contains(line, "10.1.0.0/16") {
				t.Errorf("unexpected new entry: %s", line)
			}
		}
	}
	if added != 1 {
		t.Errorf("expected one new entry, got %d", added)
	}
}
