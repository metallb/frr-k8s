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
	"github.com/ory/dockertest/v3"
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
			name:     "carriage return separated value",
			raw:      " neighbor 10.0.0.1 password\rsupersecret\n neighbor 10.0.0.1 timers 3 9\n",
			expected: " neighbor 10.0.0.1 password <retracted>\n neighbor 10.0.0.1 timers 3 9\n",
		},
		{
			name:     "value at the end of a CRLF line",
			raw:      " neighbor 10.0.0.1 password supersecret\r\n neighbor 10.0.0.1 timers 3 9\r\n",
			expected: " neighbor 10.0.0.1 password <retracted>\n neighbor 10.0.0.1 timers 3 9\r\n",
		},
		{
			name:     "keyword without a value at the end of a CRLF line",
			raw:      " neighbor 10.0.0.1 password\r\n neighbor 10.0.0.1 remote-as 65001\r\n",
			expected: " neighbor 10.0.0.1 password\r\n neighbor 10.0.0.1 remote-as 65001\r\n",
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
		{
			// frr-reload.py logs the stderr of vtysh as a Python bytes
			// representation: a tab is the two characters \t.
			name:     "syntax error, tab before the keyword",
			raw:      `b"line 8: % Unknown command: \tkey-string supersecret\n\n"` + "\n",
			expected: `b"line 8: % Unknown command: \tkey-string <retracted>` + "\n",
		},
		{
			name:     "syntax error, tab between a word and the keyword",
			raw:      `b"line 8: % Unknown command: neighbor 10.0.0.1\tPassword supersecret\n\n"` + "\n",
			expected: `b"line 8: % Unknown command: neighbor 10.0.0.1\tPassword <retracted>` + "\n",
		},
		{
			name:     "syntax error, carriage return before the keyword",
			raw:      `b"line 8: % Unknown command: neighbor 10.0.0.1\rPassword supersecret\n\n"` + "\n",
			expected: `b"line 8: % Unknown command: neighbor 10.0.0.1\rPassword <retracted>` + "\n",
		},
		{
			name:     "syntax error, tab separated value",
			raw:      `b"line 8: % Unknown command: neighbor 10.0.0.1 Password\tsupersecret\n\n"` + "\n",
			expected: `b"line 8: % Unknown command: neighbor 10.0.0.1 Password <retracted>` + "\n",
		},
		{
			name:     "syntax error, carriage return separated value",
			raw:      `b"line 8: % Unknown command: neighbor 10.0.0.1 Password\rsupersecret\n\n"` + "\n",
			expected: `b"line 8: % Unknown command: neighbor 10.0.0.1 Password <retracted>` + "\n",
		},
		{
			name:     "syntax error, tabs and blanks before the value",
			raw:      `b"line 8: % Unknown command: Password \t\t supersecret\n\n"` + "\n",
			expected: `b"line 8: % Unknown command: Password <retracted>` + "\n",
		},
		{
			name:     "syntax error, non ASCII bytes before the keyword",
			raw:      `b"line 8: % Unknown command: \xc3\xa9password supersecret\n\n"` + "\n",
			expected: `b"line 8: % Unknown command: \xc3\xa9password <retracted>` + "\n",
		},
		{
			name:     "syntax error, keyword at the start of a line",
			raw:      `b"processing failure: 11\nkey-string supersecret\n\n"` + "\n",
			expected: `b"processing failure: 11\nkey-string <retracted>` + "\n",
		},
		{
			name:     "syntax error, names containing the keyword are left alone",
			raw:      `b"line 8: % Unknown command: \tneighbor xpassword peer-group\n\tservice password-encryption\n\n"` + "\n",
			expected: `b"line 8: % Unknown command: \tneighbor xpassword peer-group\n\tservice password-encryption\n\n"` + "\n",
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
		// The Python of the FRR image is not the one of the host.
		t.Run(tc.name+", reloader script, FRR image", func(t *testing.T) {
			redacted := reloaderScriptRedactInContainer(t, tc.raw)
			if redacted != tc.expected {
				t.Fatalf("expected %q got %q", tc.expected, redacted)
			}
		})
	}
}

// redactSecretsScript returns a bash script running the redact_secrets
// function of the reloader script.
func redactSecretsScript(t *testing.T) string {
	t.Helper()
	script, err := os.ReadFile(filepath.Join("..", "..", "cmd", "reloader", "frr-reloader.sh"))
	if err != nil {
		t.Fatalf("failed to read the reloader script: %v", err)
	}
	function := regexp.MustCompile(`(?ms)^redact_secrets\(\) \{.*?^\}$`).Find(script)
	if function == nil {
		t.Fatalf("redact_secrets not found in the reloader script")
	}
	return string(function) + "\nredact_secrets"
}

// reloaderScriptRedactInContainer runs raw through the redact_secrets function
// of the reloader script inside the FRR container, where the reloader runs.
func reloaderScriptRedactInContainer(t *testing.T, raw string) string {
	t.Helper()
	if testing.Short() {
		t.Skip("FRR container not available")
	}
	var out, stderr bytes.Buffer
	code, err := containerHandle.Exec([]string{"bash", "-c", redactSecretsScript(t)},
		dockertest.ExecOptions{StdIn: strings.NewReader(raw), StdOut: &out, StdErr: &stderr})
	if err != nil || code != 0 {
		t.Fatalf("failed to run redact_secrets in the FRR container: code %d, err %v, stderr %s", code, err, stderr.String())
	}
	return out.String()
}

// reloaderScriptRedact runs raw through the redact_secrets function of the
// reloader script.
func reloaderScriptRedact(t *testing.T, raw string) string {
	t.Helper()
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash not available")
	}
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 not available")
	}
	cmd := exec.Command(bash, "-c", redactSecretsScript(t))
	cmd.Stdin = strings.NewReader(raw)
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("failed to run redact_secrets: %v", err)
	}
	return string(out)
}

// TestReloaderScriptRedactsWrappedSecrets checks the redaction of the
// statements that frr-reload.py logs before applying them. They are formatted
// with pprint, which wraps a long statement over several lines and leaves the
// secret, or part of it, on a line of its own.
func TestReloaderScriptRedactsWrappedSecrets(t *testing.T) {
	tests := []struct {
		name     string
		raw      string
		expected string
	}{
		{
			name: "statements fitting on a line",
			raw: `/var/run/frr/reload-ABC123.txt content
['router bgp 65000\n neighbor 10.0.0.1 remote-as 65001\n',
 'router bgp 65000\n neighbor 10.0.0.1 password s3cr3t\n',
 'router bgp 65000\n neighbor 10.0.0.1 timers 3 9\n']
`,
			expected: `/var/run/frr/reload-ABC123.txt content
['router bgp 65000\n neighbor 10.0.0.1 remote-as 65001\n',
 'router bgp 65000\n neighbor 10.0.0.1 password <retracted>
 'router bgp 65000\n neighbor 10.0.0.1 timers 3 9\n']
`,
		},
		{
			name: "password wrapped to the next line",
			raw: `['router bgp 65000\n'
 ' neighbor 2001:db8:85a3::8a2e:370:7334 password '
 'Zx9qLm4Tn7Vb2Kc8Hd3Jf6Gs1Pw5Ry0U\n',
 'router bgp 65000\n neighbor 10.0.0.1 timers 3 9\n']
`,
			expected: `['router bgp 65000\n'
 ' neighbor 2001:db8:85a3::8a2e:370:7334 password <retracted>
 'router bgp 65000\n neighbor 10.0.0.1 timers 3 9\n']
`,
		},
		{
			name: "wrapped password followed by the exit of its context",
			raw: `['router bgp 65000\n neighbor 10.0.0.1 remote-as 65001\nexit\n',
 'router bgp 65000\n'
 ' neighbor 2001:db8:85a3::8a2e:370:7334 password '
 'Zx9qLm4Tn7Vb2Kc8Hd3Jf6Gs1Pw5Ry0U\n'
 'exit\n',
 'router bgp 65000\n neighbor 10.0.0.1 timers 3 9\nexit\n']
`,
			expected: `['router bgp 65000\n neighbor 10.0.0.1 remote-as 65001\nexit\n',
 'router bgp 65000\n'
 ' neighbor 2001:db8:85a3::8a2e:370:7334 password <retracted>
 'exit\n',
 'router bgp 65000\n neighbor 10.0.0.1 timers 3 9\nexit\n']
`,
		},
		{
			name: "wrapped key-string followed by the exits of its contexts",
			raw: `['key chain kc1\n'
 ' key 1\n'
 '  key-string '
 'KKKKKKKKKKKKKKKKKKKKKKKKKKKKKKKKKKKKKKKKKKKKKKKKKKKKKKKKKKKKKKKKKKKKKKKKKKKKKKKK\n'
 ' exit\n'
 'exit\n']
`,
			expected: `['key chain kc1\n'
 ' key 1\n'
 '  key-string <retracted>
 ' exit\n'
 'exit\n']
`,
		},
		{
			name: "wrapped password in a nested or further indented list",
			raw: `{'lines': ['router bgp 65000\n'
           ' neighbor 2001:db8:85a3::8a2e:370:7334 password '
           'Zx9qLm4Tn7Vb2Kc8Hd3Jf6Gs1Pw5Ry0U\n'
           'exit\n']}
[ 'router bgp 65000\n'
  ' neighbor 2001:db8:85a3::8a2e:370:7334 password '
  'Zx9qLm4Tn7Vb2Kc8Hd3Jf6Gs1Pw5Ry0U\n'
  'exit\n']
`,
			expected: `{'lines': ['router bgp 65000\n'
           ' neighbor 2001:db8:85a3::8a2e:370:7334 password <retracted>
           'exit\n']}
[ 'router bgp 65000\n'
  ' neighbor 2001:db8:85a3::8a2e:370:7334 password <retracted>
  'exit\n']
`,
		},
		{
			name: "wrapped password ending the list",
			raw: `['router bgp 65000\n'
 ' neighbor 2001:db8:85a3::8a2e:370:7334 password '
 'Zx9qLm4Tn7Vb2Kc8Hd3Jf6Gs1Pw5Ry0U\n']
2026-11-16 10:00:00,000  INFO: done
`,
			expected: `['router bgp 65000\n'
 ' neighbor 2001:db8:85a3::8a2e:370:7334 password <retracted>
2026-11-16 10:00:00,000  INFO: done
`,
		},
		{
			name: "password with spaces wrapped over several lines",
			raw: `['router bgp 65000\n'
 ' neighbor 2001:db8:85a3::8a2e:370:7334 password one two three four five six '
 'seven eight nine ten eleven twelve thirteen fourteen fifteen sixteen '
 'seventeen eighteen nineteen twenty twentyone twentytwo twentythree\n',
 'router bgp 65000\n neighbor 10.0.0.1 timers 3 9\n']
`,
			expected: `['router bgp 65000\n'
 ' neighbor 2001:db8:85a3::8a2e:370:7334 password <retracted>
 'router bgp 65000\n neighbor 10.0.0.1 timers 3 9\n']
`,
		},
		{
			name: "password with quotes and backslashes",
			raw: `['router bgp 65000\n'
 ' neighbor 10.0.0.1 password it\'s "q" '
 'xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx y\\n '
 "zzzz'zzzz\n",
 'router bgp 65000\n neighbor 10.0.0.1 timers 3 9\n']
`,
			expected: `['router bgp 65000\n'
 ' neighbor 10.0.0.1 password <retracted>
 'router bgp 65000\n neighbor 10.0.0.1 timers 3 9\n']
`,
		},
		{
			name: "wrapped key-string",
			raw: `['key chain kc1\n'
 ' key 1\n'
 '  key-string '
 'KKKKKKKKKKKKKKKKKKKKKKKKKKKKKKKKKKKKKKKKKKKKKKKKKKKKKKKKKKKKKKKKKKKKKKKKKKKKKKKK\n',
 'router bgp 65000\n neighbor 10.0.0.1 timers 3 9\n']
`,
			expected: `['key chain kc1\n'
 ' key 1\n'
 '  key-string <retracted>
 'router bgp 65000\n neighbor 10.0.0.1 timers 3 9\n']
`,
		},
		{
			name: "lines following a secret outside of a wrapped statement are kept",
			raw: `% Unknown command: neighbor 10.0.0.1 Password s3cr3t
 'not a continuation\n'
line = neighbor 10.0.0.1 password s3cr3t
 neighbor 10.0.0.1 timers 3 9
`,
			expected: `% Unknown command: neighbor 10.0.0.1 Password <retracted>
 'not a continuation\n'
line = neighbor 10.0.0.1 password <retracted>
 neighbor 10.0.0.1 timers 3 9
`,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			redacted := reloaderScriptRedact(t, tc.raw)
			if redacted != tc.expected {
				t.Fatalf("expected:\n%s\ngot:\n%s", tc.expected, redacted)
			}
		})
		// The Python of the FRR image is not the one of the host.
		t.Run(tc.name+", FRR image", func(t *testing.T) {
			redacted := reloaderScriptRedactInContainer(t, tc.raw)
			if redacted != tc.expected {
				t.Fatalf("expected:\n%s\ngot:\n%s", tc.expected, redacted)
			}
		})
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
