package main

import (
	"bufio"
	"context"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"
	"unicode"

	flag "github.com/spf13/pflag"

	"github.com/bmoller/unifi-mcp/internal/config"
	"github.com/bmoller/unifi-mcp/internal/secret"
	"github.com/bmoller/unifi-mcp/internal/transport"
	"github.com/bmoller/unifi-mcp/internal/unifi"
)

const setupUsage = `Usage: unifi-mcp setup [flags]

Configure the controller connection. Stores the API key in the Secret Service and writes the
configuration file. Nothing is saved until the connection test succeeds.

Flags:
  -h, --help                Show help
  -H, --host string         Controller host[:port]
  -s, --site string         Site name or internal reference
  -p, --pin sha256//...     Public-key pin; repeat for a second pin (maximum 2)
  -y, --yes                 Keep current values without a prompt (never accepts a new fingerprint)
`

const setupTimeout = 2 * time.Minute

type setupFlags struct {
	host string
	site string
	pins []string
	yes  bool
}

func (a *app) setup(configPath string, args []string) int {
	fs := flag.NewFlagSet("setup", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	help := fs.BoolP("help", "h", false, "")
	var f setupFlags
	fs.StringVarP(&f.host, "host", "H", "", "")
	fs.StringVarP(&f.site, "site", "s", "", "")
	fs.StringArrayVarP(&f.pins, "pin", "p", nil, "")
	fs.BoolVarP(&f.yes, "yes", "y", false, "")
	if err := fs.Parse(args); err != nil || fs.NArg() > 0 {
		if err == nil {
			err = errors.New("setup takes no arguments")
		}
		return a.setupUsageError(err)
	}
	if *help {
		_, _ = io.WriteString(a.stdout, setupUsage)
		return exitOK
	}
	if len(f.pins) > 2 {
		return a.setupUsageError(errors.New("at most two --pin values are allowed"))
	}
	var flagPins []transport.Pin
	for _, s := range f.pins {
		p, err := transport.ParsePin(s)
		if err != nil {
			return a.setupUsageError(err)
		}
		flagPins = append(flagPins, p)
	}
	if f.host != "" {
		if err := config.ValidateHost(f.host); err != nil {
			return a.setupUsageError(err)
		}
	}
	if !a.terminal.IsTerminal() {
		return a.setupUsageError(errors.New("setup needs a terminal on standard input"))
	}

	ctx, cancel := context.WithTimeout(context.Background(), setupTimeout)
	defer cancel()
	s := &setupRun{
		app: a, path: configPath, flags: f, flagPins: flagPins,
		p: &prompter{in: bufio.NewReader(a.stdin), out: a.stderr, term: a.terminal},
	}
	if err := s.run(ctx); err != nil {
		_, _ = fmt.Fprintf(a.stderr, "unifi-mcp setup: %v\nNothing was saved.\n", err)
		return exitFailure
	}
	return exitOK
}

func (a *app) setupUsageError(err error) int {
	_, _ = fmt.Fprintf(a.stderr, "unifi-mcp setup: %v\n\n%s", err, setupUsage)
	return exitUsage
}

type setupRun struct {
	*app
	path     string
	flags    setupFlags
	flagPins []transport.Pin
	p        *prompter
	existing *config.Config
}

func (s *setupRun) say(format string, args ...any) {
	_, _ = fmt.Fprintf(s.stderr, format+"\n", args...)
}

func (s *setupRun) run(ctx context.Context) error {
	if cfg, err := config.Load(s.path); err == nil {
		s.existing = &cfg
		s.say("Current configuration (%s):\n  host: %s\n  site: %s (%s)\n  pins: %s",
			s.path, cfg.Host, cfg.SiteName, cfg.SiteID, strings.Join(cfg.Pins, ", "))
	} else if !errors.Is(err, config.ErrNotFound) {
		s.say("The existing configuration cannot be used and will be replaced: %v", err)
	}

	host, err := s.chooseHost()
	if err != nil {
		return err
	}

	st, err := s.openStore()
	if err != nil {
		return err
	}
	defer func() { _ = st.Close() }()
	key, err := s.chooseKey(ctx, st, host)
	if err != nil {
		return err
	}

	pins, err := s.choosePins(ctx, host)
	if err != nil {
		return err
	}

	hc, err := transport.New(pins, key)
	if err != nil {
		return err
	}
	client := unifi.New(hc, host, "", nil)
	info, err := client.GetInfo(ctx)
	if err != nil {
		return fmt.Errorf("connection test failed: %w", err)
	}
	s.say("Connected. Network application version %s.", printable(info.ApplicationVersion))
	if !unifi.VersionAtLeast(info.ApplicationVersion) {
		s.say("Warning: version %s or later is required; some tools may report 'unsupported'.", unifi.MinimumVersion)
	}
	sites, err := client.ListSites(ctx)
	if err != nil {
		return fmt.Errorf("cannot list sites: %w", err)
	}
	site, err := s.chooseSite(sites)
	if err != nil {
		return err
	}

	cfg := config.Config{Version: config.Version, Host: host, SiteID: site.ID, SiteName: site.Name}
	for _, p := range pins {
		cfg.Pins = append(cfg.Pins, p.String())
	}
	if err := cfg.Validate(); err != nil {
		return err
	}
	if key != "" {
		if err := st.Set(ctx, host, key); err != nil {
			return fmt.Errorf("cannot save the API key: %w", err)
		}
	}
	if err := config.Save(s.path, cfg); err != nil {
		return fmt.Errorf("cannot save the configuration: %w", err)
	}
	s.say("Saved the API key in the secret store and the configuration in %s.", s.path)
	exe, err := s.executable()
	if err != nil {
		exe = "unifi-mcp"
	}
	s.say("Example MCP client registration:\n  claude mcp add unifi -- %s serve", exe)
	return nil
}

func (s *setupRun) chooseHost() (string, error) {
	if s.flags.host != "" {
		return s.flags.host, nil
	}
	def := ""
	if s.existing != nil {
		def = s.existing.Host
		if s.flags.yes {
			return def, nil
		}
	}
	h, err := s.p.line("Controller host", def)
	if err != nil {
		return "", err
	}
	if err := config.ValidateHost(h); err != nil {
		return "", err
	}
	return h, nil
}

// chooseKey returns the new key, or "" to keep the key that is already stored for host.
func (s *setupRun) chooseKey(ctx context.Context, st store, host string) (string, error) {
	stored, err := st.Get(ctx, host)
	switch {
	case err == nil:
	case errors.Is(err, secret.ErrNotFound):
		stored = ""
	default:
		return "", err
	}
	if stored != "" && s.flags.yes {
		return stored, nil
	}
	question := "API key"
	if stored != "" {
		question = "API key (leave empty to keep the stored key)"
	}
	key, err := s.p.secret(question)
	if err != nil {
		return "", err
	}
	if key == "" {
		if stored == "" {
			return "", errors.New("an API key is required")
		}
		return stored, nil
	}
	return key, nil
}

func (s *setupRun) choosePins(ctx context.Context, host string) ([]transport.Pin, error) {
	cert, err := s.capture(ctx, host)
	if err != nil {
		return nil, fmt.Errorf("cannot read the controller certificate: %w", err)
	}
	presented := transport.SPKIPin(cert)

	configured := s.flagPins
	if len(configured) == 0 && s.existing != nil && s.existing.Host == host {
		configured, _ = s.existing.ParsedPins()
	}
	if len(configured) > 0 {
		for _, p := range configured {
			if p == presented {
				s.say("The controller certificate matches the configured pin.")
				return configured, nil
			}
		}
		s.say("The controller certificate does NOT match the configured pin(s).")
		for _, p := range configured {
			s.say("  configured: %s", p)
		}
		s.describeCertificate(cert, presented)
		ok, err := s.p.yesNo("Replace the configured pins with the presented fingerprint?")
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, errors.New("the presented fingerprint was not accepted")
		}
		return []transport.Pin{presented}, nil
	}

	s.say("The controller presented this certificate:")
	s.describeCertificate(cert, presented)
	ok, err := s.p.yesNo("Accept this fingerprint?")
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, errors.New("the presented fingerprint was not accepted")
	}
	return []transport.Pin{presented}, nil
}

// describeCertificate prints the fingerprint last, directly above the prompt. The certificate is
// not yet trusted, so its text fields are sanitized: control characters could otherwise move the
// cursor and overwrite the fingerprint line.
func (s *setupRun) describeCertificate(cert *x509.Certificate, pin transport.Pin) {
	s.say("  subject:     %s\n  issuer:      %s\n  not before:  %s\n  not after:   %s\n  fingerprint: %s",
		printable(cert.Subject.String()), printable(cert.Issuer.String()),
		cert.NotBefore.UTC().Format(time.RFC3339), cert.NotAfter.UTC().Format(time.RFC3339), pin)
}

// printable replaces non-printable runes in controller-supplied text with U+FFFD.
func printable(v string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsPrint(r) {
			return r
		}
		return '\uFFFD'
	}, v)
}

func (s *setupRun) chooseSite(sites []unifi.Site) (unifi.Site, error) {
	if len(sites) == 0 {
		return unifi.Site{}, errors.New("the controller has no sites")
	}
	if s.flags.site != "" {
		for _, site := range sites {
			if strings.EqualFold(site.Name, s.flags.site) || strings.EqualFold(site.InternalReference, s.flags.site) {
				return site, nil
			}
		}
		return unifi.Site{}, fmt.Errorf("no site named %q", s.flags.site)
	}
	if len(sites) == 1 {
		s.say("Site: %s", printable(sites[0].Name))
		return sites[0], nil
	}
	def := 0
	for i, site := range sites {
		if site.InternalReference == "default" {
			def = i + 1
		}
	}
	for i, site := range sites {
		if s.existing != nil && site.ID == s.existing.SiteID {
			def = i + 1
			if s.flags.yes {
				return site, nil
			}
		}
	}
	s.say("Sites:")
	for i, site := range sites {
		s.say("  %d) %s (%s)", i+1, printable(site.Name), printable(site.InternalReference))
	}
	defText := ""
	if def > 0 {
		defText = strconv.Itoa(def)
	}
	ans, err := s.p.line("Site number", defText)
	if err != nil {
		return unifi.Site{}, err
	}
	n, err := strconv.Atoi(ans)
	if err != nil || n < 1 || n > len(sites) {
		return unifi.Site{}, fmt.Errorf("invalid site number %q", ans)
	}
	return sites[n-1], nil
}
