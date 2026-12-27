package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

// EnvConfig represents ~/.fractal-runner/env.toml.
type EnvConfig struct {
	Profile        string                   `toml:"profile"`
	MaxConcurrency int                      `toml:"max_concurrency"`
	MaxDepth       int                      `toml:"max_depth"`
	DefaultRuntime string                   `toml:"default_runtime"`
	Network        NetworkConfig            `toml:"network"`
	Runtimes       map[string]RuntimeConfig `toml:"runtimes"`
	Adapters       map[string]AdapterConfig `toml:"adapters"`
}

// NetworkConfig defines proxy and custom CA certificate settings.
type NetworkConfig struct {
	UseProxy     bool     `toml:"use_proxy"`
	HTTPProxy    string   `toml:"http_proxy"`
	HTTPSProxy   string   `toml:"https_proxy"`
	NoProxy      []string `toml:"no_proxy"`
	CABundlePath string   `toml:"ca_bundle_path"`
}

// RuntimeConfig defines whether a console runtime driver is enabled.
type RuntimeConfig struct {
	Enabled bool `toml:"enabled"`
}

// AdapterConfig defines a role-to-CLI adapter mapping and optional mode overrides.
type AdapterConfig struct {
	Type         string   `toml:"type"`
	Cmd          []string `toml:"cmd"`
	AutopilotCmd []string `toml:"autopilot_cmd"`
	TakeOverCmd  []string `toml:"takeover_cmd"`
	ExtraArgs    []string `toml:"extra_args"`
	Model        string   `toml:"model"`
}

// DefaultEnvConfig returns baseline defaults when fields are omitted.
func DefaultEnvConfig() *EnvConfig {
	return &EnvConfig{
		Profile:        "default",
		MaxConcurrency: 2,
		MaxDepth:       5,
		DefaultRuntime: "local",
		Runtimes: map[string]RuntimeConfig{
			"local": {Enabled: true},
		},
		Adapters: map[string]AdapterConfig{},
	}
}

// LoadEnvFile reads and parses env.toml from disk.
func LoadEnvFile(path string) (*EnvConfig, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read env config %s: %w", path, err)
	}
	return ParseEnvTOML(string(data))
}

// BuildEnv merges network proxy and CA bundle variables onto baseEnv.
func (c *EnvConfig) BuildEnv(baseEnv []string) []string {
	envMap := make(map[string]string, len(baseEnv)+8)
	order := make([]string, 0, len(baseEnv)+8)

	setVar := func(k, v string) {
		if _, exists := envMap[k]; !exists {
			order = append(order, k)
		}
		envMap[k] = v
	}

	for _, entry := range baseEnv {
		if k, v, ok := strings.Cut(entry, "="); ok {
			setVar(k, v)
		}
	}

	if c.Network.UseProxy {
		if c.Network.HTTPProxy != "" {
			setVar("HTTP_PROXY", c.Network.HTTPProxy)
			setVar("http_proxy", c.Network.HTTPProxy)
		}
		if c.Network.HTTPSProxy != "" {
			setVar("HTTPS_PROXY", c.Network.HTTPSProxy)
			setVar("https_proxy", c.Network.HTTPSProxy)
		}
		if len(c.Network.NoProxy) > 0 {
			joined := strings.Join(c.Network.NoProxy, ",")
			setVar("NO_PROXY", joined)
			setVar("no_proxy", joined)
		}
	}

	if c.Network.CABundlePath != "" {
		setVar("SSL_CERT_FILE", c.Network.CABundlePath)
		setVar("REQUESTS_CA_BUNDLE", c.Network.CABundlePath)
		setVar("NODE_EXTRA_CA_CERTS", c.Network.CABundlePath)
	}

	out := make([]string, 0, len(order))
	for _, k := range order {
		out = append(out, k+"="+envMap[k])
	}
	return out
}

// ParseEnvTOML parses the subset of TOML used by env.toml without external dependencies.
func ParseEnvTOML(content string) (*EnvConfig, error) {
	cfg := DefaultEnvConfig()
	section := ""

	lines := strings.Split(content, "\n")
	for i := 0; i < len(lines); i++ {
		line := stripTOMLComment(lines[i])
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}

		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			section = strings.TrimSpace(line[1 : len(line)-1])
			continue
		}

		key, rawVal, ok := strings.Cut(line, "=")
		if !ok {
			return nil, fmt.Errorf("line %d: expected key = value, got %q", i+1, line)
		}
		key = strings.TrimSpace(key)
		rawVal = strings.TrimSpace(rawVal)

		// Support multiline arrays like no_proxy = [\n "a",\n "b"\n]
		for strings.HasPrefix(rawVal, "[") && !isBalancedBrackets(rawVal) {
			i++
			if i >= len(lines) {
				return nil, fmt.Errorf("unterminated array for key %q", key)
			}
			next := strings.TrimSpace(stripTOMLComment(lines[i]))
			if next != "" {
				rawVal += " " + next
			}
		}

		if err := applyTOMLField(cfg, section, key, rawVal); err != nil {
			return nil, fmt.Errorf("line %d (%s.%s): %w", i+1, section, key, err)
		}
	}

	return cfg, nil
}

func applyTOMLField(cfg *EnvConfig, section, key, rawVal string) error {
	switch {
	case section == "":
		switch key {
		case "profile":
			v, err := parseTOMLString(rawVal)
			if err != nil {
				return err
			}
			cfg.Profile = v
		case "max_concurrency":
			v, err := strconv.Atoi(rawVal)
			if err != nil {
				return err
			}
			cfg.MaxConcurrency = v
		case "max_depth":
			v, err := strconv.Atoi(rawVal)
			if err != nil {
				return err
			}
			cfg.MaxDepth = v
		case "default_runtime":
			v, err := parseTOMLString(rawVal)
			if err != nil {
				return err
			}
			cfg.DefaultRuntime = v
		}
	case section == "network":
		switch key {
		case "use_proxy":
			v, err := strconv.ParseBool(rawVal)
			if err != nil {
				return err
			}
			cfg.Network.UseProxy = v
		case "http_proxy":
			v, err := parseTOMLString(rawVal)
			if err != nil {
				return err
			}
			cfg.Network.HTTPProxy = v
		case "https_proxy":
			v, err := parseTOMLString(rawVal)
			if err != nil {
				return err
			}
			cfg.Network.HTTPSProxy = v
		case "no_proxy":
			v, err := parseTOMLStringArray(rawVal)
			if err != nil {
				return err
			}
			cfg.Network.NoProxy = v
		case "ca_bundle_path":
			v, err := parseTOMLString(rawVal)
			if err != nil {
				return err
			}
			cfg.Network.CABundlePath = v
		}
	case strings.HasPrefix(section, "runtimes."):
		name := strings.TrimPrefix(section, "runtimes.")
		rt := cfg.Runtimes[name]
		if key == "enabled" {
			v, err := strconv.ParseBool(rawVal)
			if err != nil {
				return err
			}
			rt.Enabled = v
		}
		cfg.Runtimes[name] = rt
	case strings.HasPrefix(section, "adapters."):
		role := strings.TrimPrefix(section, "adapters.")
		ad := cfg.Adapters[role]
		switch key {
		case "type":
			v, err := parseTOMLString(rawVal)
			if err != nil {
				return err
			}
			ad.Type = v
		case "cmd":
			v, err := parseTOMLStringArray(rawVal)
			if err != nil {
				return err
			}
			ad.Cmd = v
		case "autopilot_cmd":
			v, err := parseTOMLStringArray(rawVal)
			if err != nil {
				return err
			}
			ad.AutopilotCmd = v
		case "takeover_cmd":
			v, err := parseTOMLStringArray(rawVal)
			if err != nil {
				return err
			}
			ad.TakeOverCmd = v
		case "extra_args":
			v, err := parseTOMLStringArray(rawVal)
			if err != nil {
				return err
			}
			ad.ExtraArgs = v
		case "model":
			v, err := parseTOMLString(rawVal)
			if err != nil {
				return err
			}
			ad.Model = v
		}
		cfg.Adapters[role] = ad
	}
	return nil
}

func stripTOMLComment(line string) string {
	inSingle := false
	inDouble := false
	escaped := false
	for i, r := range line {
		if escaped {
			escaped = false
			continue
		}
		if r == '\\' && inDouble {
			escaped = true
			continue
		}
		if r == '"' && !inSingle {
			inDouble = !inDouble
		} else if r == '\'' && !inDouble {
			inSingle = !inSingle
		} else if r == '#' && !inSingle && !inDouble {
			return line[:i]
		}
	}
	return line
}

func isBalancedBrackets(s string) bool {
	depth := 0
	inSingle := false
	inDouble := false
	escaped := false
	for _, r := range s {
		if escaped {
			escaped = false
			continue
		}
		if r == '\\' && inDouble {
			escaped = true
			continue
		}
		if r == '"' && !inSingle {
			inDouble = !inDouble
		} else if r == '\'' && !inDouble {
			inSingle = !inSingle
		} else if !inSingle && !inDouble {
			if r == '[' {
				depth++
			} else if r == ']' {
				depth--
			}
		}
	}
	return depth <= 0
}

func parseTOMLString(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if len(raw) >= 2 && raw[0] == '"' && raw[len(raw)-1] == '"' {
		return strconv.Unquote(raw)
	}
	if len(raw) >= 2 && raw[0] == '\'' && raw[len(raw)-1] == '\'' {
		return raw[1 : len(raw)-1], nil
	}
	return "", fmt.Errorf("invalid string literal %q", raw)
}

func parseTOMLStringArray(raw string) ([]string, error) {
	raw = strings.TrimSpace(raw)
	if !strings.HasPrefix(raw, "[") || !strings.HasSuffix(raw, "]") {
		return nil, fmt.Errorf("expected array, got %q", raw)
	}
	inner := strings.TrimSpace(raw[1 : len(raw)-1])
	if inner == "" {
		return nil, nil
	}

	var items []string
	var cur strings.Builder
	inSingle := false
	inDouble := false
	escaped := false

	flush := func() error {
		token := strings.TrimSpace(cur.String())
		cur.Reset()
		if token == "" {
			return nil
		}
		val, err := parseTOMLString(token)
		if err != nil {
			return err
		}
		items = append(items, val)
		return nil
	}

	for _, r := range inner {
		if escaped {
			cur.WriteRune(r)
			escaped = false
			continue
		}
		if r == '\\' && inDouble {
			cur.WriteRune(r)
			escaped = true
			continue
		}
		if r == '"' && !inSingle {
			inDouble = !inDouble
			cur.WriteRune(r)
		} else if r == '\'' && !inDouble {
			inSingle = !inSingle
			cur.WriteRune(r)
		} else if r == ',' && !inSingle && !inDouble {
			if err := flush(); err != nil {
				return nil, err
			}
		} else {
			cur.WriteRune(r)
		}
	}
	if err := flush(); err != nil {
		return nil, err
	}
	return items, nil
}
