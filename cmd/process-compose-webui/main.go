// Command process-compose-webui is the Go BFF + embedded Svelte frontend for
// process-compose, aggregating N independent instances ("cluster").
//
// Usage:
//
//	process-compose-webui [--config file] [--addr 127.0.0.1:18081] [--log-level info]
//	process-compose-webui config validate [--config file] [--dry-run]
//	process-compose-webui --version [--json]
//	process-compose-webui --help
//
// Tokens live in env vars named by config (token_env); they never reach
// the browser and are never accepted as CLI flags.
package main

import (
	"context"
	"embed"
	"encoding/json"
	"flag"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/rodvieirasilva/process-compose-webui/internal/api"
	"github.com/rodvieirasilva/process-compose-webui/internal/config"
	"github.com/rodvieirasilva/process-compose-webui/internal/logging"
	"github.com/rodvieirasilva/process-compose-webui/internal/mcp"
	"github.com/rodvieirasilva/process-compose-webui/internal/version"
)

//go:embed all:dist
var frontend embed.FS

const helpText = `process-compose-webui — web UI for process-compose (multi-instance cluster)

Usage:
  process-compose-webui [--config FILE] [--addr ADDR] [--log-level LEVEL]
  process-compose-webui mcp [--config FILE]
  process-compose-webui config validate [--config FILE] [--dry-run]
  process-compose-webui --version [--json]
  process-compose-webui --help | -h

Flags:
  --config FILE     config.yaml path (default: $XDG_CONFIG_HOME/process-compose-webui/config.yaml, else ./config.yaml)
  --addr ADDR       listen address (default 127.0.0.1:18081)
  --log-level LEVEL silent|error|warn|info|debug|trace (default info)
  --version, -V     print version
  --json            with --version: print version as JSON
  --dry-run         with config validate: validate only, do not start

Environment:
  PC_API_URL        legacy single-instance API base (default instance)
  PC_API_TOKEN      legacy single-instance token (min 20 chars)
  PC_API_TOKEN_<ID> per-instance tokens, named by config token_env
  PC_WEBUI_ADDR     listen address (flag wins)
  PC_LOG_LEVEL      log level (flag wins)

Open http://<tailscale-ip>:18081 from a device on the Tailscale network.
`

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	if len(args) > 0 && args[0] == "config" {
		return runConfig(args[1:])
	}
	if len(args) > 0 && args[0] == "mcp" {
		return runMCP(args[1:])
	}
	fset := flag.NewFlagSet("process-compose-webui", flag.ContinueOnError)
	fset.SetOutput(os.Stderr)
	var cfgPath, addr, logLevel string
	var showVersion, showHelp, jsonOut bool
	fset.StringVar(&cfgPath, "config", "", "config.yaml path")
	fset.StringVar(&addr, "addr", "", "listen address")
	fset.StringVar(&logLevel, "log-level", "", "log level")
	fset.BoolVar(&showVersion, "version", false, "print version")
	fset.BoolVar(&showVersion, "V", false, "print version")
	fset.BoolVar(&showHelp, "help", false, "show usage")
	fset.BoolVar(&showHelp, "h", false, "show usage")
	fset.BoolVar(&jsonOut, "json", false, "JSON output (with --version)")
	if err := fset.Parse(args); err != nil {
		return 2
	}
	if showHelp {
		fmt.Fprint(os.Stdout, helpText)
		return 0
	}
	if showVersion {
		info := version.Current()
		if jsonOut {
			_ = json.NewEncoder(os.Stdout).Encode(info)
		} else {
			fmt.Fprintf(os.Stdout, "process-compose-webui %s\ncommit: %s\nbuilt: %s\nrelease: %s\n",
				info.Version, info.Commit, info.BuiltAtUTC, info.ReleaseURL)
		}
		return 0
	}
	if fset.NArg() > 0 {
		fmt.Fprintf(os.Stderr, "unknown argument: %s\n%s", fset.Arg(0), helpText)
		return 2
	}

	cfg, err := loadConfig(cfgPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "config: %v\n", err)
		return 2
	}
	if addr != "" {
		cfg.Server.Addr = addr
	}
	if logLevel != "" {
		cfg.Server.LogLevel = logLevel
	}
	log := logging.New(logging.ParseLevel(cfg.Server.LogLevel))

	// Fail fast on schema problems, but a missing token only warns:
	// that instance is shown unauthenticated, never a crash.
	for _, p := range cfg.Validate() {
		if strings.Contains(p, "token_env") {
			log.Warn("config warning", map[string]any{"problem": p})
		} else {
			fmt.Fprintf(os.Stderr, "config invalid: %s\n", p)
			return 2
		}
	}

	sub, err := fs.Sub(frontend, "dist")
	if err != nil {
		fmt.Fprintf(os.Stderr, "embedded frontend: %v\n", err)
		return 1
	}
	srv, err := api.New(cfg, log, http.FS(sub))
	if err != nil {
		fmt.Fprintf(os.Stderr, "server: %v\n", err)
		return 1
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	srv.SubscribeAll(ctx)

	httpSrv := &http.Server{
		Addr: cfg.Server.Addr, Handler: srv,
		ReadTimeout: 30 * time.Second, WriteTimeout: 0,
	}
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = httpSrv.Shutdown(shutdownCtx)
	}()

	info := version.Current()
	log.Info("starting", map[string]any{
		"version": info.Version, "commit": info.Commit, "addr": cfg.Server.Addr,
		"instances": len(cfg.Enabled()),
	})
	if err := httpSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		fmt.Fprintf(os.Stderr, "listen: %v\n", err)
		return 1
	}
	return 0
}

func loadConfig(path string) (config.Config, error) {
	if path == "" {
		if v := os.Getenv("PC_WEBUI_CONFIG"); v != "" {
			path = v
		} else if _, err := os.Stat("config.yaml"); err == nil {
			path = "config.yaml"
		} else {
			path = config.DefaultPath()
		}
	}
	return config.Load(path)
}

func runConfig(args []string) int {
	if len(args) == 0 || args[0] != "validate" {
		fmt.Fprintf(os.Stderr, "usage: process-compose-webui config validate [--config FILE] [--dry-run]\n")
		return 2
	}
	cset := flag.NewFlagSet("config", flag.ContinueOnError)
	cset.SetOutput(os.Stderr)
	var cfgPath string
	var dryRun bool
	cset.StringVar(&cfgPath, "config", "", "config.yaml path")
	cset.BoolVar(&dryRun, "dry-run", false, "validate only")
	if err := cset.Parse(args[1:]); err != nil {
		return 2
	}
	cfg, err := loadConfig(cfgPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "config: %v\n", err)
		return 2
	}
	problems := cfg.Validate()
	hard := 0
	for _, p := range problems {
		if strings.Contains(p, "token_env") {
			fmt.Fprintf(os.Stderr, "warning: %s\n", p)
		} else {
			fmt.Fprintf(os.Stderr, "error: %s\n", p)
			hard++
		}
	}
	if dryRun {
		fmt.Fprintln(os.Stdout, "dry-run: config validated, nothing started")
	}
	if hard > 0 {
		return 2
	}
	fmt.Fprintf(os.Stdout, "config ok: %d instance(s)\n", len(cfg.Instances))
	return 0
}

func runMCP(args []string) int {
	mset := flag.NewFlagSet("mcp", flag.ContinueOnError)
	mset.SetOutput(os.Stderr)
	var cfgPath string
	mset.StringVar(&cfgPath, "config", "", "config.yaml path")
	if err := mset.Parse(args); err != nil {
		return 2
	}
	cfg, err := loadConfig(cfgPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "config: %v\n", err)
		return 2
	}
	// Reserve stdout strictly for JSON-RPC frames.
	log := logging.New(logging.ParseLevel(cfg.Server.LogLevel))
	sub, err := fs.Sub(frontend, "dist")
	if err != nil {
		fmt.Fprintf(os.Stderr, "embed: %v\n", err)
		return 1
	}
	srv, err := api.New(cfg, log, http.FS(sub))
	if err != nil {
		fmt.Fprintf(os.Stderr, "server: %v\n", err)
		return 1
	}
	defaultInst := ""
	if d, ok := srv.Default(); ok {
		defaultInst = d.Inst.ID
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := mcp.New(srv, defaultInst).ServeStdio(ctx, os.Stdin, os.Stdout); err != nil {
		fmt.Fprintf(os.Stderr, "mcp: %v\n", err)
		return 1
	}
	return 0
}
