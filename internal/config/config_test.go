package config

import (
	"os"
	"path/filepath"
	"testing"
)

func writeTemp(t *testing.T, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestLoadDefaultsWhenNoFile(t *testing.T) {
	t.Setenv("PC_API_TOKEN", "test-token-1234567890abcdef")
	cfg, err := Load(filepath.Join(t.TempDir(), "missing.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Instances) != 1 || cfg.Instances[0].ID != "moto" {
		t.Fatalf("expected default moto instance, got %+v", cfg.Instances)
	}
	if !cfg.Instances[0].HasToken {
		t.Fatal("expected token resolved from env")
	}
}

func TestLoadFileAndValidate(t *testing.T) {
	t.Setenv("PC_API_TOKEN_MOTO", "test-token-1234567890abcdef")
	t.Setenv("PC_API_TOKEN_PC2", "test-token-1234567890abcdef")
	p := writeTemp(t, `
server: {addr: "127.0.0.1:18081", log_level: "debug"}
instances:
  - {id: moto, name: moto, label: "Moto G8", api_url: "http://127.0.0.1:18080/api/v1", token_env: PC_API_TOKEN_MOTO, enabled: true}
  - {id: pc2, name: pc2, label: "PC 2", api_url: "http://192.168.1.50:18080/api/v1", token_env: PC_API_TOKEN_PC2, enabled: true}
defaults: {refresh_ms: 2000, log_limit: 100}
`)
	cfg, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if problems := cfg.Validate(); len(problems) != 0 {
		t.Fatalf("unexpected problems: %v", problems)
	}
	if len(cfg.Enabled()) != 2 {
		t.Fatalf("expected 2 enabled, got %d", len(cfg.Enabled()))
	}
}

func TestValidateRejectsBadURLAndDuplicates(t *testing.T) {
	cfg := Default()
	cfg.Instances = append(cfg.Instances, cfg.Instances[0])
	cfg.Instances[1].APIURL = "not-a-url"
	problems := cfg.Validate()
	if len(problems) == 0 {
		t.Fatal("expected validation problems")
	}
	found := false
	for _, p := range problems {
		if p == "instances[1].id is duplicated: moto" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected duplicate-id problem, got %v", problems)
	}
}

func TestMissingTokenIsWarningNotCrash(t *testing.T) {
	t.Setenv("PC_API_TOKEN", "")
	cfg := Default()
	// Unset in this process: Load with a missing file still resolves env.
	// Explicitly clear token resolution by re-resolving.
	cfg.Instances[0].Token = ""
	cfg.Instances[0].HasToken = false
	problems := cfg.Validate()
	if len(problems) == 0 {
		t.Fatal("expected token warning")
	}
}

func TestPrecedenceEnvOverFile(t *testing.T) {
	t.Setenv("PC_WEBUI_ADDR", "127.0.0.1:19999")
	t.Setenv("PC_API_TOKEN", "test-token-1234567890abcdef")
	p := writeTemp(t, "server: {addr: \"127.0.0.1:18081\"}\n")
	cfg, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Server.Addr != "127.0.0.1:19999" {
		t.Fatalf("env should win, got %s", cfg.Server.Addr)
	}
}

func TestDefaultInstance(t *testing.T) {
	cfg := Default()
	inst, ok := cfg.DefaultInstance()
	if !ok || inst.ID != "moto" {
		t.Fatalf("expected moto default, got %+v %v", inst, ok)
	}
}

func TestDefaultPathXDG(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", "/tmp/xdg-test")
	if got := DefaultPath(); got != "/tmp/xdg-test/process-compose-webui/config.yaml" {
		t.Fatalf("unexpected path: %s", got)
	}
}

func TestLoadParseError(t *testing.T) {
	p := writeTemp(t, "instances: [unclosed")
	if _, err := Load(p); err == nil {
		t.Fatal("expected parse error")
	}
}

func TestValidateEmpty(t *testing.T) {
	cfg := Config{}
	if problems := cfg.Validate(); len(problems) == 0 {
		t.Fatal("expected problems for empty config")
	}
}

func TestEnvAPIURLOverride(t *testing.T) {
	t.Setenv("PC_API_URL", "http://10.0.0.5:18080/api/v1")
	t.Setenv("PC_API_TOKEN", "test-token-1234567890abcdef")
	cfg, err := Load(filepath.Join(t.TempDir(), "missing.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Instances[0].APIURL != "http://10.0.0.5:18080/api/v1" {
		t.Fatalf("PC_API_URL override failed: %s", cfg.Instances[0].APIURL)
	}
}

func TestDisabledInstanceExcluded(t *testing.T) {
	cfg := Default()
	cfg.Instances[0].Enabled = false
	if len(cfg.Enabled()) != 0 {
		t.Fatal("disabled instance should be excluded")
	}
	if _, ok := cfg.DefaultInstance(); ok {
		t.Fatal("no default expected")
	}
}
