// Package config loads process-compose-webui configuration as code.
//
// Precedence: CLI flags > environment variables > config file > defaults.
// Token VALUES never live in config: a config entry names only the
// environment variable that holds the token (token_env). A missing token
// makes that instance unauthenticated, never a crash.
package config

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

// Server config.
type Server struct {
	Addr     string `yaml:"addr"`
	LogLevel string `yaml:"log_level"`
}

// UI config for branding and dashboard customization.
type UI struct {
	Title            string `yaml:"title" json:"title"`
	FooterNote       string `yaml:"footer_note" json:"footer_note,omitempty"`
	HighlightProcess string `yaml:"highlight_process" json:"highlight_process,omitempty"`
	HighlightLabel   string `yaml:"highlight_label" json:"highlight_label,omitempty"`
}

// Instance is one independent process-compose API to aggregate.
type Instance struct {
	ID       string `yaml:"id"`
	Name     string `yaml:"name"`
	Label    string `yaml:"label"`
	Color    string `yaml:"color"`
	APIURL   string `yaml:"api_url"`
	TokenEnv string `yaml:"token_env"`
	// TokenInline is a literal token from a private (untracked) config file.
	// Prefer token_env: the env var wins when both are set.
	TokenInline string   `yaml:"token,omitempty"`
	NoAuth      bool     `yaml:"no_auth"`
	HistoryPath string   `yaml:"history_path"`
	Enabled     bool     `yaml:"enabled"`
	Tags        []string `yaml:"tags"`

	// Token is resolved at load time from TokenEnv; never serialized.
	Token string `yaml:"-"`
	// HasToken reports whether a token was found for this instance.
	HasToken bool `yaml:"-"`
}

// HasAuth reports whether this instance is ready to send requests (token or explicit no_auth).
func (i Instance) HasAuth() bool {
	return i.NoAuth || i.HasToken
}

// Defaults for UI behaviour.
type Defaults struct {
	RefreshMS int `yaml:"refresh_ms"`
	LogLimit  int `yaml:"log_limit"`
}

// Config is the whole file.
type Config struct {
	Server    Server     `yaml:"server"`
	UI        UI         `yaml:"ui"`
	Instances []Instance `yaml:"instances"`
	Defaults  Defaults   `yaml:"defaults"`
}

// Default returns the built-in defaults (single Moto instance).
func Default() Config {
	return Config{
		Server: Server{Addr: "127.0.0.1:18081", LogLevel: "info"},
		UI:     UI{Title: "process-compose-webui"},
		Instances: []Instance{{
			ID: "moto", Name: "moto", Label: "Moto G8", Color: "#3fb97f",
			APIURL: "http://127.0.0.1:18080/api/v1", TokenEnv: "PC_API_TOKEN",
			HistoryPath: "history-moto.jsonl", Enabled: true,
		}},
		Defaults: Defaults{RefreshMS: 2000, LogLimit: 100},
	}
}

// DefaultPath returns the XDG config path.
func DefaultPath() string {
	if v := os.Getenv("XDG_CONFIG_HOME"); v != "" {
		return filepath.Join(v, "process-compose-webui", "config.yaml")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "config.yaml"
	}
	return filepath.Join(home, ".config", "process-compose-webui", "config.yaml")
}

// Load reads path (if it exists), then applies env overrides.
// Missing file is not an error: defaults apply.
func Load(path string) (Config, error) {
	cfg := Default()
	if path != "" {
		b, err := os.ReadFile(path)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				return resolveTokens(applyEnv(cfg)), nil
			}
			return Config{}, fmt.Errorf("read config %s: %w", path, err)
		}
		var fileCfg Config
		if err := yaml.Unmarshal(b, &fileCfg); err != nil {
			return Config{}, fmt.Errorf("parse config %s: %w", path, err)
		}
		cfg = merge(cfg, fileCfg)
	}
	return resolveTokens(applyEnv(cfg)), nil
}

func merge(base, file Config) Config {
	if file.Server.Addr != "" {
		base.Server.Addr = file.Server.Addr
	}
	if file.Server.LogLevel != "" {
		base.Server.LogLevel = file.Server.LogLevel
	}
	if file.UI.Title != "" {
		base.UI.Title = file.UI.Title
	}
	if file.UI.FooterNote != "" {
		base.UI.FooterNote = file.UI.FooterNote
	}
	if file.UI.HighlightProcess != "" {
		base.UI.HighlightProcess = file.UI.HighlightProcess
	}
	if file.UI.HighlightLabel != "" {
		base.UI.HighlightLabel = file.UI.HighlightLabel
	}
	if len(file.Instances) > 0 {
		base.Instances = file.Instances
	}
	if file.Defaults.RefreshMS != 0 {
		base.Defaults.RefreshMS = file.Defaults.RefreshMS
	}
	if file.Defaults.LogLimit != 0 {
		base.Defaults.LogLimit = file.Defaults.LogLimit
	}
	return base
}

// applyEnv applies documented env overrides.
func applyEnv(cfg Config) Config {
	if v := os.Getenv("PC_WEBUI_ADDR"); v != "" {
		cfg.Server.Addr = v
	}
	if v := os.Getenv("PC_LOG_LEVEL"); v != "" {
		cfg.Server.LogLevel = v
	}
	if v := os.Getenv("PC_API_URL"); v != "" && len(cfg.Instances) > 0 {
		cfg.Instances[0].APIURL = v
	}
	if v := os.Getenv("PC_UI_TITLE"); v != "" {
		cfg.UI.Title = v
	}
	if v := os.Getenv("PC_UI_FOOTER_NOTE"); v != "" {
		cfg.UI.FooterNote = v
	}
	return cfg
}

func resolveTokens(cfg Config) Config {
	for i := range cfg.Instances {
		inst := &cfg.Instances[i]
		if !inst.NoAuth && inst.TokenEnv == "" && inst.TokenInline == "" {
			inst.TokenEnv = "PC_API_TOKEN"
		}
		if inst.TokenEnv != "" {
			if v := os.Getenv(inst.TokenEnv); v != "" {
				inst.Token = v
				inst.HasToken = true
			}
		}
		// Literal token from the config file: used only when the env var is unset.
		if !inst.HasToken && inst.TokenInline != "" {
			inst.Token = inst.TokenInline
			inst.HasToken = true
		}
		if inst.HistoryPath == "" {
			inst.HistoryPath = "history-" + inst.ID + ".jsonl"
		}
		if inst.Label == "" {
			inst.Label = inst.Name
		}
		if inst.Name == "" {
			inst.Name = inst.ID
		}
	}
	return cfg
}

// Validate checks the config and returns every problem found.
func (c Config) Validate() []string {
	var problems []string
	if c.Server.Addr == "" {
		problems = append(problems, "server.addr must not be empty")
	}
	if c.Defaults.RefreshMS < 200 || c.Defaults.RefreshMS > 60000 {
		problems = append(problems, "defaults.refresh_ms must be between 200 and 60000")
	}
	if c.Defaults.LogLimit < 1 || c.Defaults.LogLimit > 1000 {
		problems = append(problems, "defaults.log_limit must be between 1 and 1000")
	}
	switch strings.ToLower(c.Server.LogLevel) {
	case "", "silent", "error", "warn", "info", "debug", "trace":
	default:
		problems = append(problems, "server.log_level must be silent|error|warn|info|debug|trace")
	}
	if len(c.Instances) == 0 {
		problems = append(problems, "instances must contain at least one instance")
	}
	seen := map[string]bool{}
	for i, inst := range c.Instances {
		p := fmt.Sprintf("instances[%d]", i)
		if inst.ID == "" {
			problems = append(problems, p+".id must not be empty")
			continue
		}
		if seen[inst.ID] {
			problems = append(problems, p+".id is duplicated: "+inst.ID)
		}
		seen[inst.ID] = true
		if inst.APIURL == "" {
			problems = append(problems, p+".api_url must not be empty")
			continue
		}
		u, err := url.Parse(inst.APIURL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			problems = append(problems, p+".api_url is not a valid http(s) URL: "+inst.APIURL)
		}
		if !inst.Enabled {
			continue
		}
		if !inst.NoAuth && !inst.HasToken {
			problems = append(problems, p+".token_env "+inst.TokenEnv+" is not set (instance will be unauthenticated)")
		}
	}
	return problems
}

// Enabled returns only enabled instances.
func (c Config) Enabled() []Instance {
	var out []Instance
	for _, inst := range c.Instances {
		if inst.Enabled {
			out = append(out, inst)
		}
	}
	return out
}

// DefaultInstance returns the first enabled instance (backward compat).
func (c Config) DefaultInstance() (Instance, bool) {
	for _, inst := range c.Instances {
		if inst.Enabled {
			return inst, true
		}
	}
	return Instance{}, false
}
