// SPDX-License-Identifier:Apache-2.0

package frr

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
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
		ExtraConfig: "router bgp 65000\n neighbor 10.0.0.3 password " + secretPassword + "\n" +
			"key chain kc1\n key 1\n  key-string " + secretPassword + "\n",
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
	for _, expected := range []string{"neighbor 10.0.0.3 password " + redactedPassword, "key-string " + redactedPassword} {
		if !strings.Contains(red.ExtraConfig, expected) {
			t.Fatalf("expected ExtraConfig to contain %q, got %q", expected, red.ExtraConfig)
		}
	}
	if cfg.Routers[0].Neighbors[0].Password != secretPassword || !strings.Contains(cfg.ExtraConfig, secretPassword) {
		t.Fatalf("original config must not be modified")
	}
	if Redacted(nil) != nil {
		t.Fatalf("expected nil for nil config")
	}
}

func TestRedactSecrets(t *testing.T) {
	tests := []struct {
		name     string
		raw      string
		expected string
	}{
		{
			name:     "password",
			raw:      "foo\n password supersecret\n",
			expected: "foo\n password <retracted>\n",
		},
		{
			name:     "neighbor password keeps the rest of the config",
			raw:      " neighbor 10.0.0.1 remote-as 65001\n neighbor 10.0.0.1 password supersecret\n neighbor 10.0.0.1 timers 3 9\n",
			expected: " neighbor 10.0.0.1 remote-as 65001\n neighbor 10.0.0.1 password <retracted>\n neighbor 10.0.0.1 timers 3 9\n",
		},
		{
			name:     "mixed case keyword, as quoted back by an FRR error",
			raw:      "% Unknown command: neighbor 10.0.0.1 Password supersecret\n",
			expected: "% Unknown command: neighbor 10.0.0.1 Password <retracted>\n",
		},
		{
			name:     "key chain",
			raw:      "key chain kc1\n key 1\n  key-string supersecret\n exit\n",
			expected: "key chain kc1\n key 1\n  key-string <retracted>\n exit\n",
		},
		{
			name:     "names containing the keyword are left alone",
			raw:      " neighbor PASSWORD-PEERS peer-group\n neighbor PASSWORD-PEERS remote-as 65001\nservice password-encryption\n",
			expected: " neighbor PASSWORD-PEERS peer-group\n neighbor PASSWORD-PEERS remote-as 65001\nservice password-encryption\n",
		},
		{
			name:     "keyword without a value does not swallow the next line",
			raw:      " neighbor 10.0.0.1 password\n neighbor 10.0.0.1 password \n neighbor 10.0.0.1 remote-as 65001\n",
			expected: " neighbor 10.0.0.1 password\n neighbor 10.0.0.1 password \n neighbor 10.0.0.1 remote-as 65001\n",
		},
		{
			name:     "tab separated value",
			raw:      " neighbor 10.0.0.1 password\tsupersecret\n",
			expected: " neighbor 10.0.0.1 password <retracted>\n",
		},
		{
			name:     "only blanks separate the keyword from its value",
			raw:      " neighbor 10.0.0.1 password\fsupersecret\n",
			expected: " neighbor 10.0.0.1 password\fsupersecret\n",
		},
		{
			name:     "non ASCII character before the keyword",
			raw:      " neighbor \u00e9password supersecret\n",
			expected: " neighbor \u00e9password <retracted>\n",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			redacted := RedactSecrets(tc.raw)
			if redacted != tc.expected {
				t.Fatalf("expected %q got %q", tc.expected, redacted)
			}
		})
		// The reloader script carries its own copy of the pattern, which
		// must behave the same.
		t.Run(tc.name+", reloader script", func(t *testing.T) {
			redacted := reloaderScriptRedact(t, tc.raw)
			if redacted != tc.expected {
				t.Fatalf("expected %q got %q", tc.expected, redacted)
			}
		})
	}
}

// reloaderScriptRedact runs raw through the redact_secrets function of the
// reloader script.
func reloaderScriptRedact(t *testing.T, raw string) string {
	t.Helper()
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash not available")
	}
	script, err := os.ReadFile(filepath.Join("..", "..", "cmd", "reloader", "frr-reloader.sh"))
	if err != nil {
		t.Fatalf("failed to read the reloader script: %v", err)
	}
	function := regexp.MustCompile(`(?ms)^redact_secrets\(\) \{.*?^\}$`).Find(script)
	if function == nil {
		t.Fatalf("redact_secrets not found in the reloader script")
	}
	cmd := exec.Command(bash, "-c", string(function)+"\nredact_secrets")
	cmd.Stdin = strings.NewReader(raw)
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("failed to run redact_secrets: %v", err)
	}
	return string(out)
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
