package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	flag "github.com/spf13/pflag"

	"github.com/bmoller/unifi-mcp/internal/config"
	"github.com/bmoller/unifi-mcp/internal/tools"
	"github.com/bmoller/unifi-mcp/internal/transport"
	"github.com/bmoller/unifi-mcp/internal/unifi"
)

const serveUsage = `Usage: unifi-mcp serve [flags]

Start the MCP server on standard input and output. MCP clients start this command.

Flags:
  -h, --help               Show help
  -l, --log-level string   Log level on standard error: debug, info, warn, error (default "info")
`

func (a *app) serve(configPath string, args []string) int {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	help := fs.BoolP("help", "h", false, "")
	levelName := fs.StringP("log-level", "l", "info", "")
	if err := fs.Parse(args); err != nil || fs.NArg() > 0 {
		if err == nil {
			err = errors.New("serve takes no arguments")
		}
		_, _ = fmt.Fprintf(a.stderr, "unifi-mcp serve: %v\n\n%s", err, serveUsage)
		return exitUsage
	}
	if *help {
		_, _ = io.WriteString(a.stdout, serveUsage)
		return exitOK
	}
	var level slog.Level
	if err := level.UnmarshalText([]byte(*levelName)); err != nil {
		_, _ = fmt.Fprintf(a.stderr, "unifi-mcp serve: invalid log level %q\n\n%s", *levelName, serveUsage)
		return exitUsage
	}
	logger := slog.New(slog.NewTextHandler(a.stderr, &slog.HandlerOptions{Level: level}))

	cfg, err := config.Load(configPath)
	if err != nil {
		logger.Error(loadConfigMessage(err), "error", err)
		return exitFailure
	}
	pins, err := cfg.ParsedPins()
	if err != nil {
		logger.Error("invalid pins in the configuration", "error", err)
		return exitFailure
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	st, err := a.openStore()
	if err != nil {
		logger.Error("cannot open the secret store", "error", err)
		return exitFailure
	}
	key, err := st.Get(ctx, cfg.Host)
	_ = st.Close()
	if err != nil {
		logger.Error("cannot read the API key", "error", err)
		return exitFailure
	}

	hc, err := transport.New(pins, key)
	if err != nil {
		logger.Error("cannot create the controller connection", "error", err)
		return exitFailure
	}
	client := unifi.New(hc, cfg.Host, cfg.SiteID, logger)
	srv := tools.NewServer(tools.Deps{Client: client, SiteName: cfg.SiteName, Logger: logger}, programVersion())

	logger.Info("serving", "host", cfg.Host, "site", cfg.SiteName)
	if err := srv.Run(ctx, a.transport()); err != nil && !errors.Is(err, context.Canceled) && !errors.Is(err, io.EOF) {
		logger.Error("server stopped", "error", err)
		return exitFailure
	}
	return exitOK
}

// loadConfigMessage returns the log message for a configuration load error. Setup can repair a
// missing or invalid file, but not wrong permissions, so only those errors refer to setup.
func loadConfigMessage(err error) string {
	switch {
	case errors.Is(err, config.ErrPermissions):
		return "cannot load the configuration; make the file owned by you with mode 0600 (chmod 600)"
	case errors.Is(err, config.ErrNotFound), errors.Is(err, config.ErrInvalid):
		return "cannot load the configuration; run 'unifi-mcp setup'"
	default:
		return "cannot load the configuration"
	}
}
