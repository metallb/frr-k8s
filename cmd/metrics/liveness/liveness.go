// SPDX-License-Identifier:Apache-2.0

package liveness

import (
	"context"
	"net/http"
	"strings"

	"github.com/go-kit/log"
	"github.com/go-kit/log/level"
	"k8s.io/apimachinery/pkg/util/sets"
)

func Handler(runWatchfrr func(context.Context, string) (string, error), logger log.Logger) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		res, err := runWatchfrr(r.Context(), "show watchfrr")
		if err != nil {
			http.Error(w, "failed to call show watchfrr", http.StatusInternalServerError)
			level.Error(logger).Log("msg", "failed to call show watchfrr", "error", err)
			return
		}
		// The command succeeds even when a monitored daemon is down.
		missing := sets.New("bfdd", "bgpd", "staticd", "zebra")
		for line := range strings.Lines(res) {
			fields := strings.Fields(line)
			if len(fields) == 2 && fields[1] == "Up" {
				missing.Delete(fields[0])
			}
		}
		if len(missing) > 0 {
			level.Error(logger).Log("msg", "FRR daemons not up", "daemons", strings.Join(sets.List(missing), ", "))
			http.NotFound(w, r)
		}
	})
}
