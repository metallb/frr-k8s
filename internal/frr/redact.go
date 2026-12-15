// SPDX-License-Identifier:Apache-2.0

package frr

import "regexp"

const redactedPassword = "<retracted>"

// passwordRegex matches a "password ..." statement up to the end of the line
// in a raw FRR configuration, mirroring the policy used for FRRNodeState.
var passwordRegex = regexp.MustCompile(`password.*`)

// Redacted returns a shallow copy of the config intended for logging only:
// every neighbor password is replaced with a placeholder and any password
// statement in ExtraConfig is scrubbed. The input config is left untouched,
// but nested fields other than Routers and Neighbors are shared with it, so
// the result must not be modified.
func Redacted(c *Config) *Config {
	if c == nil {
		return nil
	}
	res := *c
	res.ExtraConfig = passwordRegex.ReplaceAllString(c.ExtraConfig, "password "+redactedPassword)
	res.Routers = make([]*RouterConfig, 0, len(c.Routers))
	for _, r := range c.Routers {
		r1 := *r
		r1.Neighbors = make([]*NeighborConfig, 0, len(r.Neighbors))
		for _, n := range r.Neighbors {
			n1 := *n
			n1.Password = redactedPassword
			r1.Neighbors = append(r1.Neighbors, &n1)
		}
		res.Routers = append(res.Routers, &r1)
	}
	return &res
}
