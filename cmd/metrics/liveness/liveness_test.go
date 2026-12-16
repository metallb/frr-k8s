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
	tests := []struct {
		desc               string
		vtyshRes           string
		vtyshError         error
		expectedStatusCode int
	}{
		{
			desc:               "regular",
			vtyshRes:           " zebra bgpd watchfrr staticd bfdd\n",
			expectedStatusCode: http.StatusOK,
		},
		{
			desc:               "returns error",
			vtyshError:         fmt.Errorf("failed to run"),
			expectedStatusCode: http.StatusInternalServerError,
		},
		{
			desc:               "less daemons",
			vtyshRes:           " zebra bgpd staticd bfdd\n",
			expectedStatusCode: http.StatusNotFound,
		},
	}

	logger := log.NewNopLogger()
	req := httptest.NewRequest(http.MethodGet, "/livez", nil)
	for _, test := range tests {
		t.Run(test.desc, func(t *testing.T) {
			w := httptest.NewRecorder()
			vtysh := func(_ context.Context, args string) (string, error) {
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
