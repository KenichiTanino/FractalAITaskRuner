package config

import (
	"strings"
	"testing"
)

func TestParseEnvTOML_WorkProfileAndOverrides(t *testing.T) {
	input := `
profile = "work"
max_concurrency = 3
max_depth = 5
default_runtime = "local"

[network]
use_proxy = true
http_proxy = "http://proxy.corp.example.co.jp:8080"
https_proxy = "http://proxy.corp.example.co.jp:8080"
no_proxy = ["localhost", "127.0.0.1", ".corp.example.co.jp"]
ca_bundle_path = "/etc/pki/ca-trust/source/anchors/corp-root-ca.pem"

[runtimes.local]
enabled = true

[adapters.planner]
type = "codex"
cmd = ["codex", "--model", "enterprise-pro"]

[adapters.coding]
type = "agy"
cmd = ["agy"]
autopilot_cmd = ["agy", "run", "--non-interactive", "{{prompt}}"]
takeover_cmd = ["agy", "--tui"]
`
	cfg, err := ParseEnvTOML(input)
	if err != nil {
		t.Fatalf("ParseEnvTOML failed: %v", err)
	}

	if cfg.Profile != "work" || cfg.MaxConcurrency != 3 {
		t.Fatalf("unexpected top-level config: %+v", cfg)
	}
	if !cfg.Network.UseProxy || len(cfg.Network.NoProxy) != 3 {
		t.Fatalf("unexpected network config: %+v", cfg.Network)
	}
	coding := cfg.Adapters["coding"]
	if coding.Type != "agy" || len(coding.AutopilotCmd) != 4 || len(coding.TakeOverCmd) != 2 {
		t.Fatalf("unexpected coding adapter config: %+v", coding)
	}

	env := cfg.BuildEnv([]string{"PATH=/usr/bin"})
	joined := strings.Join(env, "\n")
	for _, expected := range []string{
		"HTTP_PROXY=http://proxy.corp.example.co.jp:8080",
		"HTTPS_PROXY=http://proxy.corp.example.co.jp:8080",
		"NO_PROXY=localhost,127.0.0.1,.corp.example.co.jp",
		"SSL_CERT_FILE=/etc/pki/ca-trust/source/anchors/corp-root-ca.pem",
		"NODE_EXTRA_CA_CERTS=/etc/pki/ca-trust/source/anchors/corp-root-ca.pem",
	} {
		if !strings.Contains(joined, expected) {
			t.Errorf("expected %q in built env:\n%s", expected, joined)
		}
	}
}
