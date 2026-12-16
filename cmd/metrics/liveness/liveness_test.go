// SPDX-License-Identifier:Apache-2.0

package liveness

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-kit/log"
)

func TestLiveness(t *testing.T) {
	const withoutBGP = `watchfrr global phase: Idle
 Reading Configuration: no
  mgmtd                Up
  zebra                Up
  bfdd                 Up
  staticd              Up
`
	tests := []struct {
		desc               string
		vtyshRes           string
		vtyshError         error
		expectedStatusCode int
	}{
		{
			desc:               "regular",
			vtyshRes:           withoutBGP + "  bgpd                 Up\n",
			expectedStatusCode: http.StatusOK,
		},
		{
			desc:               "returns error",
			vtyshError:         fmt.Errorf("failed to run"),
			expectedStatusCode: http.StatusInternalServerError,
		},
		{
			desc:               "missing daemon",
			vtyshRes:           withoutBGP,
			expectedStatusCode: http.StatusNotFound,
		},
		{
			desc:               "daemon down",
			vtyshRes:           withoutBGP + "  bgpd Down\n",
			expectedStatusCode: http.StatusNotFound,
		},
		{
			desc:               "daemon unresponsive",
			vtyshRes:           withoutBGP + "  bgpd Unresponsive\n      restart running, pid 283\n",
			expectedStatusCode: http.StatusNotFound,
		},
	}

	logger := log.NewNopLogger()
	req := httptest.NewRequest(http.MethodGet, "/livez", nil)
	for _, test := range tests {
		t.Run(test.desc, func(t *testing.T) {
			w := httptest.NewRecorder()
			vtysh := func(_ context.Context, args string) (string, error) {
				if args != "show watchfrr" {
					t.Fatalf("unexpected command %q", args)
				}
				return test.vtyshRes, test.vtyshError
			}
			handler := Handler(vtysh, logger)
			handler.ServeHTTP(w, req)
			res := w.Result()
			defer res.Body.Close()
			if res.StatusCode != test.expectedStatusCode {
				t.Errorf("status code %d different from expected %d", res.StatusCode, test.expectedStatusCode)
			}
		})
	}
}

func TestProbeCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	req := httptest.NewRequestWithContext(ctx, http.MethodGet, "/livez", nil)
	run := func(ctx context.Context, _ string) (string, error) {
		cancel()
		if ctx.Err() != context.Canceled {
			t.Fatal("request cancellation did not reach vtysh")
		}
		return "", ctx.Err()
	}
	w := httptest.NewRecorder()
	Handler(run, log.NewNopLogger()).ServeHTTP(w, req)
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("canceled probe returned %d", w.Code)
	}
}
