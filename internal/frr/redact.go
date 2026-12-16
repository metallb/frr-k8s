// SPDX-License-Identifier:Apache-2.0

package frr

import "regexp"

const redactedPassword = "<retracted>"

// secretRegex matches, case insensitively, the FRR statements that carry a
// secret ("password ..." and the "key-string ..." of a key chain) from the
// keyword up to the end of the line. The keyword must be a whole word followed
// by a value, so that names merely containing it are left alone. The lowercase
// forms are what FRR renders in its running configuration. The other casings
// are rejected by FRR but can still show up in a user provided raw
// configuration and in the errors FRR reports for it.
//
// Those errors are reported by frr-reload.py as the representation of a Python
// bytes object, where a tab, a newline or a non ASCII byte is an escape
// sequence (\t, \n, \xc3) that ends with a letter or a digit. Such a sequence
// is accepted before the keyword, and \t or \r between the keyword and its
// value: like a blank, a tab and a carriage return separate two words for FRR.
// Keep in sync with redact_secrets in cmd/reloader/frr-reloader.sh.
var secretRegex = regexp.MustCompile(`(?i)(\b|\\[nrt]|\\x[0-9a-f]{2})(password|key-string)(?:[ \t\r]|\\[rt])+[^ \t\r\n].*`)

// RedactSecrets replaces the secrets found in a raw FRR configuration, or in
// any FRR output quoting it, with a placeholder.
func RedactSecrets(raw string) string {
	return secretRegex.ReplaceAllString(raw, "${1}${2} "+redactedPassword)
}

// Redacted returns a shallow copy of the config intended for logging only:
// every neighbor password is replaced with a placeholder and any secret in
// ExtraConfig is scrubbed. The input config is left untouched,
// but nested fields other than Routers and Neighbors are shared with it, so
// the result must not be modified.
func Redacted(c *Config) *Config {
	if c == nil {
		return nil
	}
	res := *c
	res.ExtraConfig = RedactSecrets(c.ExtraConfig)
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
