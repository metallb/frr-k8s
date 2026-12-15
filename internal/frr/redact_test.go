// SPDX-License-Identifier:Apache-2.0

package frr

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/metallb/frr-k8s/internal/logging"
)

const secretPassword = "s3cr3t-bgp-password"

func configWithPassword() *Config {
	return &Config{
		Routers: []*RouterConfig{
			{
				MyASN: 65000,
				Neighbors: []*NeighborConfig{
					{Name: "peer1", ASN: "65001", Addr: "10.0.0.1", Password: secretPassword, IPFamily: "ipv4"},
					{Name: "peer2", ASN: "65002", Addr: "10.0.0.2", IPFamily: "ipv4"},
				},
			},
		},
		ExtraConfig: "router bgp 65000\n neighbor 10.0.0.3 password " + secretPassword + "\n",
	}
}

func TestRedacted(t *testing.T) {
	cfg := configWithPassword()
	red := Redacted(cfg)

	for _, n := range red.Routers[0].Neighbors {
		if n.Password != redactedPassword {
			t.Fatalf("expected password of %s to be redacted, got %q", n.Name, n.Password)
		}
	}
	if strings.Contains(red.ExtraConfig, secretPassword) {
		t.Fatalf("expected ExtraConfig password to be redacted, got %q", red.ExtraConfig)
	}
	if !strings.Contains(red.ExtraConfig, "password "+redactedPassword) {
		t.Fatalf("expected ExtraConfig to contain the placeholder, got %q", red.ExtraConfig)
	}
	if cfg.Routers[0].Neighbors[0].Password != secretPassword || !strings.Contains(cfg.ExtraConfig, secretPassword) {
		t.Fatalf("original config must not be modified")
	}
	if Redacted(nil) != nil {
		t.Fatalf("expected nil for nil config")
	}
}

// TestReloadErrorLogsDoNotLeakPasswords exercises the template, writeConfig
// and reload error paths of generateAndReload and checks that the plaintext
// password never reaches the log output, while it still reaches the rendered
// config.
func TestReloadErrorLogsDoNotLeakPasswords(t *testing.T) {
	var logs bytes.Buffer
	if err := logging.InitWithWriter(&logs); err != nil {
		t.Fatalf("failed to init logger: %v", err)
	}
	t.Cleanup(func() { _ = logging.InitWithWriter(os.Stdout) })

	cfg := configWithPassword()
	failingReload := func() error { return errors.New("reloader not available") }

	// template failure
	failingRender := func(interface{}) (string, error) { return "", errors.New("template error") }
	if err := generateAndReload(cfg, failingRender, "/nonexistent-dir/frr.conf", failingReload); err == nil {
		t.Fatalf("expected template to fail")
	}

	// writeConfig failure
	if err := generateAndReload(cfg, templateConfig, "/nonexistent-dir/frr.conf", failingReload); err == nil {
		t.Fatalf("expected writeConfig to fail")
	}

	// reload failure
	configFile := filepath.Join(t.TempDir(), "frr.conf")
	if err := generateAndReload(cfg, templateConfig, configFile, failingReload); err == nil {
		t.Fatalf("expected reload to fail")
	}

	out := logs.String()
	for _, cause := range []string{"template", "writeConfig", "reload"} {
		if !strings.Contains(out, `"cause":"`+cause+`"`) {
			t.Fatalf("expected error path %q to be logged, got:\n%s", cause, out)
		}
	}
	if strings.Contains(out, secretPassword) {
		t.Fatalf("plaintext password leaked into logs:\n%s", out)
	}
	if !strings.Contains(out, redactedPassword) {
		t.Fatalf("expected redacted placeholder in logs, got:\n%s", out)
	}

	rendered, err := os.ReadFile(configFile)
	if err != nil {
		t.Fatalf("failed to read rendered config: %v", err)
	}
	if !strings.Contains(string(rendered), "password "+secretPassword) {
		t.Fatalf("rendered config must still carry the plaintext password, got:\n%s", rendered)
	}
}
