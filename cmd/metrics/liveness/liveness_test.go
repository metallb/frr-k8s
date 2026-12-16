// SPDX-License-Identifier:Apache-2.0

package liveness

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/metallb/frr-k8s/internal/logging"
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

	if err := logging.InitWithWriter(os.Stdout); err != nil {
		t.Fatalf("failed to create logger %v", err)
	}
	logger := logging.GetLogger()
	logger.SetLogLevel(logging.LevelError)
	req := httptest.NewRequest(http.MethodGet, "/livez", nil)
	for _, test := range tests {
		t.Run(test.desc, func(t *testing.T) {
			w := httptest.NewRecorder()
			vtysh := func(args string) (string, error) {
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

func TestLoopbackOnly(t *testing.T) {
	tests := []struct {
		desc               string
		remoteAddr         string
		expectedStatusCode int
	}{
		{
			desc:               "ipv4 loopback",
			remoteAddr:         "127.0.0.1:41234",
			expectedStatusCode: http.StatusOK,
		},
		{
			desc:               "ipv4 loopback, not .1",
			remoteAddr:         "127.10.20.30:41234",
			expectedStatusCode: http.StatusOK,
		},
		{
			desc:               "ipv6 loopback",
			remoteAddr:         "[::1]:41234",
			expectedStatusCode: http.StatusOK,
		},
		{
			desc:               "ipv4-mapped ipv6 loopback",
			remoteAddr:         "[::ffff:127.0.0.1]:41234",
			expectedStatusCode: http.StatusOK,
		},
		{
			desc:               "ipv4 node address",
			remoteAddr:         "192.168.1.10:41234",
			expectedStatusCode: http.StatusForbidden,
		},
		{
			desc:               "ipv6 node address",
			remoteAddr:         "[fd00::10]:41234",
			expectedStatusCode: http.StatusForbidden,
		},
		{
			desc:               "ipv4-mapped ipv6 node address",
			remoteAddr:         "[::ffff:192.168.1.10]:41234",
			expectedStatusCode: http.StatusForbidden,
		},
		{
			desc:               "ipv6 link local with zone",
			remoteAddr:         "[fe80::1%eth0]:41234",
			expectedStatusCode: http.StatusForbidden,
		},
		{
			desc:               "no port",
			remoteAddr:         "127.0.0.1",
			expectedStatusCode: http.StatusForbidden,
		},
		{
			desc:               "not an address",
			remoteAddr:         "localhost:41234",
			expectedStatusCode: http.StatusForbidden,
		},
		{
			desc:               "empty",
			remoteAddr:         "",
			expectedStatusCode: http.StatusForbidden,
		},
	}

	for _, test := range tests {
		t.Run(test.desc, func(t *testing.T) {
			called := false
			next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				called = true
			})
			req := httptest.NewRequest(http.MethodGet, "/livez", nil)
			req.RemoteAddr = test.remoteAddr
			w := httptest.NewRecorder()
			LoopbackOnly(next).ServeHTTP(w, req)
			res := w.Result()
			defer res.Body.Close()
			if res.StatusCode != test.expectedStatusCode {
				t.Errorf("status code %d different from expected %d", res.StatusCode, test.expectedStatusCode)
			}
			if expected := test.expectedStatusCode == http.StatusOK; called != expected {
				t.Errorf("wrapped handler called: %t, expected %t", called, expected)
			}
		})
	}
}
