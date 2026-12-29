// SPDX-License-Identifier:Apache-2.0

package frr

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/prometheus/client_golang/prometheus/testutil"
)

func TestConfigMetrics(t *testing.T) {
	stubReload := func(t *testing.T, err error) {
		t.Helper()
		original := reloadConfig
		reloadConfig = func() error { return err }
		t.Cleanup(func() { reloadConfig = original })
	}

	t.Run("a written config reports its size and one reload request", func(t *testing.T) {
		file := filepath.Join(t.TempDir(), "frr.conf")
		t.Setenv("FRR_CONFIG_FILE", file)
		stubReload(t, nil)
		requests := testutil.ToFloat64(reloadRequests)

		config := &Config{Routers: []*RouterConfig{{MyASN: 65000, RouterID: "192.0.2.1"}}}
		if err := generateAndReloadConfigFile(config); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		written, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if got := testutil.ToFloat64(configSizeBytes); got != float64(len(written)) {
			t.Errorf("expected the size of the file, %d bytes, got %v", len(written), got)
		}
		if got := testutil.ToFloat64(reloadRequests) - requests; got != 1 {
			t.Errorf("expected one reload request, got %v", got)
		}
	})

	t.Run("an empty config still reports the size of what is written", func(t *testing.T) {
		file := filepath.Join(t.TempDir(), "frr.conf")
		t.Setenv("FRR_CONFIG_FILE", file)
		stubReload(t, nil)

		if err := generateAndReloadConfigFile(&Config{}); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		written, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if len(written) == 0 {
			t.Fatal("expected the empty config to render the fixed part of the file")
		}
		if got := testutil.ToFloat64(configSizeBytes); got != float64(len(written)) {
			t.Errorf("expected %d bytes, got %v", len(written), got)
		}
	})

	t.Run("a reload that cannot be requested is not counted", func(t *testing.T) {
		t.Setenv("FRR_CONFIG_FILE", filepath.Join(t.TempDir(), "frr.conf"))
		stubReload(t, errors.New("no reloader"))
		requests := testutil.ToFloat64(reloadRequests)

		if err := generateAndReloadConfigFile(&Config{}); err == nil {
			t.Fatal("expected an error")
		}

		if got := testutil.ToFloat64(reloadRequests) - requests; got != 0 {
			t.Errorf("expected no reload request, got %v", got)
		}
	})
}
