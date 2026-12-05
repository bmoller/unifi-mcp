// Command unifi-mcp is a read-only MCP server for the UniFi Network API.
package main

import (
	"context"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"os"
	"runtime"
	"runtime/debug"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	flag "github.com/spf13/pflag"
	"golang.org/x/term"

	"github.com/bmoller/unifi-mcp/internal/config"
	"github.com/bmoller/unifi-mcp/internal/secret"
	"github.com/bmoller/unifi-mcp/internal/transport"
	"github.com/bmoller/unifi-mcp/internal/unifi"
)

// version overrides the module version from the build information when it is set at build
// time with -ldflags "-X main.version=...".
var version = ""

// programVersion returns the program version. The order of precedence is: the -ldflags
// value, the module version that the go command records (a tag for "go install ...@v1.2.3",
// a tag or pseudo-version for a build in a Git checkout), and "dev".
func programVersion() string {
	info, ok := debug.ReadBuildInfo()
	return resolveVersion(version, info, ok)
}

func resolveVersion(override string, info *debug.BuildInfo, ok bool) string {
	if override != "" {
		return override
	}
	if ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return info.Main.Version
	}
	return "dev"
}

const (
	exitOK      = 0
	exitFailure = 1
	exitUsage   = 2
)

type store interface {
	secret.Store
	Close() error
}

type terminal interface {
	IsTerminal() bool
	ReadPassword() (string, error)
}

// app holds the program's external dependencies so that tests can replace them.
type app struct {
	stdin      io.Reader
	stdout     io.Writer
	stderr     io.Writer
	openStore  func() (store, error)
	terminal   terminal
	transport  func() mcp.Transport
	capture    func(context.Context, string) (*x509.Certificate, error)
	executable func() (string, error)
}

type stdinTerminal struct{}

func (stdinTerminal) IsTerminal() bool { return term.IsTerminal(int(os.Stdin.Fd())) } //nolint:gosec // fd fits in int

func (stdinTerminal) ReadPassword() (string, error) {
	b, err := term.ReadPassword(int(os.Stdin.Fd())) //nolint:gosec // fd fits in int
	return string(b), err
}

func main() {
	a := &app{
		stdin:  os.Stdin,
		stdout: os.Stdout,
		stderr: os.Stderr,
		openStore: func() (store, error) {
			return secret.Connect()
		},
		terminal:   stdinTerminal{},
		transport:  func() mcp.Transport { return &mcp.StdioTransport{} },
		capture:    transport.CaptureCertificate,
		executable: os.Executable,
	}
	os.Exit(a.run(os.Args[1:]))
}

const usage = `Usage: unifi-mcp [global flags] <command> [command flags]

Read-only MCP server for the UniFi Network API.

Commands:
  serve     Start the MCP server on standard input and output
  setup     Configure the controller connection (interactive)
  version   Show version information

Global flags:
  -h, --help            Show help
  -V, --version         Show version information
  -c, --config string   Configuration file (default $XDG_CONFIG_HOME/unifi-mcp/config.json)

Run 'unifi-mcp <command> --help' for command flags.
`

func (a *app) run(args []string) int {
	fs := flag.NewFlagSet("unifi-mcp", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.SetInterspersed(false)
	help := fs.BoolP("help", "h", false, "")
	showVersion := fs.BoolP("version", "V", false, "")
	configPath := fs.StringP("config", "c", "", "")
	if err := fs.Parse(args); err != nil {
		return a.usageError(err)
	}
	if *help {
		_, _ = io.WriteString(a.stdout, usage)
		return exitOK
	}
	if *showVersion {
		a.printVersion()
		return exitOK
	}
	rest := fs.Args()
	if len(rest) == 0 {
		return a.usageError(errors.New("no command given"))
	}
	path := *configPath
	if path == "" {
		var err error
		if path, err = config.DefaultPath(); err != nil {
			_, _ = fmt.Fprintf(a.stderr, "unifi-mcp: cannot find the configuration directory: %v\n", err)
			return exitFailure
		}
	}
	switch rest[0] {
	case "serve":
		return a.serve(path, rest[1:])
	case "setup":
		return a.setup(path, rest[1:])
	case "version":
		return a.versionCommand(rest[1:])
	default:
		return a.usageError(fmt.Errorf("unknown command %q", rest[0]))
	}
}

func (a *app) usageError(err error) int {
	_, _ = fmt.Fprintf(a.stderr, "unifi-mcp: %v\n\n%s", err, usage)
	return exitUsage
}

func (a *app) printVersion() {
	_, _ = fmt.Fprintf(a.stdout, "unifi-mcp %s\nGo %s\nUniFi Network API %s or later\n",
		programVersion(), runtime.Version(), unifi.MinimumVersion)
}

const versionUsage = `Usage: unifi-mcp version

Show the program version, the Go version, and the supported UniFi Network API version.

Flags:
  -h, --help   Show help
`

func (a *app) versionCommand(args []string) int {
	fs := flag.NewFlagSet("version", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	help := fs.BoolP("help", "h", false, "")
	if err := fs.Parse(args); err != nil || fs.NArg() > 0 {
		if err == nil {
			err = errors.New("version takes no arguments")
		}
		_, _ = fmt.Fprintf(a.stderr, "unifi-mcp version: %v\n\n%s", err, versionUsage)
		return exitUsage
	}
	if *help {
		_, _ = io.WriteString(a.stdout, versionUsage)
		return exitOK
	}
	a.printVersion()
	return exitOK
}
