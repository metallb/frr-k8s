// SPDX-License-Identifier:Apache-2.0

package liveness

import (
	"net/http"
	"net/netip"
	"strings"

	"github.com/go-kit/log"
	"github.com/metallb/frr-k8s/cmd/metrics/vtysh"
)

func Handler(frrCli vtysh.Cli, logger log.Logger) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		res, err := frrCli("show daemons")
		if err != nil {
			http.Error(w, "failed to call show daemons", http.StatusInternalServerError)
			logger.Log("failed to call show daemons", err)
			return
		}
		expected := map[string]struct{}{
			"bfdd":     {},
			"bgpd":     {},
			"staticd":  {},
			"watchfrr": {},
			"zebra":    {},
		}

		runningDaemons := strings.Split(strings.TrimSuffix(res, "\n"), " ")
		for _, d := range runningDaemons {
			delete(expected, d)
		}
		if len(expected) > 0 {
			logger.Log("daemons not running. got: ", res, "missing: ", expected)
			http.NotFound(w, r)
		}
	})
}

// LoopbackOnly wraps next so that it only serves requests whose TCP peer
// is a loopback address, replying 403 to anything else. The liveness
// endpoint must stay unauthenticated because the kubelet cannot present
// credentials when probing, so this is how it is kept off the network
// when it shares a listener bound to a non-loopback address.
func LoopbackOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !isLoopback(r.RemoteAddr) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func isLoopback(remoteAddr string) bool {
	peer, err := netip.ParseAddrPort(remoteAddr)
	return err == nil && peer.Addr().Unmap().IsLoopback()
}
