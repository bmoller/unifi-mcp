package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/bmoller/unifi-mcp/internal/config"
	"github.com/bmoller/unifi-mcp/internal/testutil/fakeunifi"
	"github.com/bmoller/unifi-mcp/internal/transport"
)

// newKey is the key typed at the prompt. The fake controller accepts only fakeunifi.APIKey.
const newKey = fakeunifi.APIKey

var wrongPin = transport.Pin{1, 2, 3}

type setupCase struct {
	t    *testing.T
	fake *fakeunifi.Server
	ta   *testApp
	path string
	// before holds the configuration file that existed before the run, if any.
	before []byte
}

func newSetupCase(t *testing.T, input string, passwords ...string) *setupCase {
	t.Helper()
	fake := fakeunifi.New(t)
	ta := newTestApp(input)
	ta.term.passwords = passwords
	return &setupCase{t: t, fake: fake, ta: ta, path: filepath.Join(t.TempDir(), "config.json")}
}

func (c *setupCase) run(args ...string) int {
	return c.ta.run(append([]string{"-c", c.path, "setup"}, args...))
}

func (c *setupCase) saved() (config.Config, bool) {
	c.t.Helper()
	cfg, err := config.Load(c.path)
	if errors.Is(err, config.ErrNotFound) {
		return cfg, false
	}
	if err != nil {
		c.t.Fatal(err)
	}
	return cfg, true
}

func (c *setupCase) wantSuccess(code int) config.Config {
	c.t.Helper()
	if code != exitOK {
		c.t.Fatalf("exit %d: %s", code, c.ta.errOut)
	}
	cfg, ok := c.saved()
	if !ok {
		c.t.Fatal("configuration not saved")
	}
	c.checkStreams()
	return cfg
}

func (c *setupCase) wantNothingSaved(code, want int) {
	c.t.Helper()
	if code != want {
		c.t.Fatalf("exit %d, want %d: %s", code, want, c.ta.errOut)
	}
	after, err := os.ReadFile(c.path)
	if err == nil && !bytes.Equal(after, c.before) {
		c.t.Fatal("configuration saved after failure")
	}
	if c.ta.store.sets != 0 {
		c.t.Fatal("API key saved after failure")
	}
	if want == exitFailure && !strings.Contains(c.ta.errOut.String(), "Nothing was saved.") {
		c.t.Fatalf("stderr lacks the nothing-saved notice: %s", c.ta.errOut)
	}
	c.checkStreams()
}

// checkStreams verifies that standard output stays empty and that no key reaches any output.
func (c *setupCase) checkStreams() {
	c.t.Helper()
	if c.ta.out.Len() != 0 {
		c.t.Fatalf("standard output used: %q", c.ta.out)
	}
	for _, k := range []string{newKey, "wrong-key"} {
		if strings.Contains(c.ta.errOut.String(), k) {
			c.t.Fatalf("API key printed: %s", c.ta.errOut)
		}
	}
}

func (c *setupCase) existing(siteID string, pins ...transport.Pin) {
	c.t.Helper()
	cfg := config.Config{Version: config.Version, Host: c.fake.Host(), SiteID: siteID, SiteName: "Existing"}
	for _, p := range pins {
		cfg.Pins = append(cfg.Pins, p.String())
	}
	if err := config.Save(c.path, cfg); err != nil {
		c.t.Fatal(err)
	}
	b, err := os.ReadFile(c.path)
	if err != nil {
		c.t.Fatal(err)
	}
	c.before = b
}

func (c *setupCase) sites(items ...string) {
	raw := make([]json.RawMessage, len(items))
	for i, s := range items {
		raw[i] = json.RawMessage(s)
	}
	c.fake.ListItems("/v1/sites", raw)
}

const (
	siteA = "11111111-1111-4111-8111-111111111111"
	siteB = "22222222-2222-4222-8222-222222222222"
)

func (c *setupCase) twoSites() {
	c.sites(
		`{"id":"`+siteA+`","internalReference":"lab","name":"Lab"}`,
		`{"id":"`+siteB+`","internalReference":"default","name":"Home"}`,
	)
}

func TestSetupFirstRunAcceptsFingerprint(t *testing.T) {
	c := newSetupCase(t, "", newKey)
	c.ta.stdin = strings.NewReader(c.fake.Host() + "\ny\n")
	cfg := c.wantSuccess(c.run())
	if cfg.Host != c.fake.Host() || cfg.SiteID != fakeunifi.SiteID || cfg.SiteName != "Default" {
		t.Fatalf("config %+v", cfg)
	}
	if len(cfg.Pins) != 1 || cfg.Pins[0] != c.fake.Pin().String() {
		t.Fatalf("pins %v", cfg.Pins)
	}
	if c.ta.store.keys[c.fake.Host()] != newKey {
		t.Fatal("key not stored")
	}
	for _, want := range []string{"Accept this fingerprint?", c.fake.Pin().String(), "subject:", "not after:", "11.0.104", "claude mcp add unifi -- /usr/local/bin/unifi-mcp serve"} {
		if !strings.Contains(c.ta.errOut.String(), want) {
			t.Errorf("stderr lacks %q", want)
		}
	}
	if !c.ta.store.closed {
		t.Error("store not closed")
	}
}

func TestSetupRefusesFingerprint(t *testing.T) {
	for _, answer := range []string{"n\n", "\n", ""} {
		c := newSetupCase(t, answer, newKey)
		c.wantNothingSaved(c.run("-H", c.fake.Host()), exitFailure)
	}
}

func TestSetupFlagPinMatches(t *testing.T) {
	c := newSetupCase(t, "", newKey)
	cfg := c.wantSuccess(c.run("--host", c.fake.Host(), "--pin", wrongPin.String(), "--pin", c.fake.Pin().String()))
	if len(cfg.Pins) != 2 {
		t.Fatalf("pins %v", cfg.Pins)
	}
	if strings.Contains(c.ta.errOut.String(), "Accept this fingerprint?") {
		t.Fatal("prompted for a fingerprint that matches a pin")
	}
}

func TestSetupPinMismatch(t *testing.T) {
	t.Run("default refuses", func(t *testing.T) {
		c := newSetupCase(t, "\n", newKey)
		c.wantNothingSaved(c.run("-H", c.fake.Host(), "-p", wrongPin.String()), exitFailure)
		if !strings.Contains(c.ta.errOut.String(), "does NOT match") {
			t.Fatalf("no mismatch notice: %s", c.ta.errOut)
		}
	})
	t.Run("replace", func(t *testing.T) {
		c := newSetupCase(t, "y\n", newKey)
		cfg := c.wantSuccess(c.run("-H", c.fake.Host(), "-p", wrongPin.String()))
		if len(cfg.Pins) != 1 || cfg.Pins[0] != c.fake.Pin().String() {
			t.Fatalf("pins %v", cfg.Pins)
		}
	})
	t.Run("existing pins", func(t *testing.T) {
		c := newSetupCase(t, "\nn\n", newKey)
		c.existing(fakeunifi.SiteID, wrongPin)
		c.wantNothingSaved(c.run(), exitFailure)
	})
}

func TestSetupYesKeepsCurrentValues(t *testing.T) {
	c := newSetupCase(t, "")
	c.existing(fakeunifi.SiteID, c.fake.Pin())
	c.ta.store.keys[c.fake.Host()] = fakeunifi.APIKey
	c.twoSites()
	c.sites(
		`{"id":"`+siteA+`","internalReference":"lab","name":"Lab"}`,
		`{"id":"`+fakeunifi.SiteID+`","internalReference":"default","name":"Default"}`,
	)
	cfg := c.wantSuccess(c.run("--yes"))
	if cfg.SiteID != fakeunifi.SiteID {
		t.Fatalf("site %s", cfg.SiteID)
	}
	if c.ta.store.sets != 1 {
		t.Fatalf("sets %d", c.ta.store.sets)
	}
}

func TestSetupYesNeverAcceptsNewFingerprint(t *testing.T) {
	c := newSetupCase(t, "")
	c.existing(fakeunifi.SiteID, wrongPin)
	c.ta.store.keys[c.fake.Host()] = fakeunifi.APIKey
	c.wantNothingSaved(c.run("-y"), exitFailure)
}

func TestSetupKeepsStoredKeyOnEmptyAnswer(t *testing.T) {
	c := newSetupCase(t, "", "")
	c.ta.store.keys[c.fake.Host()] = fakeunifi.APIKey
	c.wantSuccess(c.run("-H", c.fake.Host(), "-p", c.fake.Pin().String()))
	if c.ta.store.keys[c.fake.Host()] != fakeunifi.APIKey {
		t.Fatal("stored key changed")
	}
	if !strings.Contains(c.ta.errOut.String(), "leave empty to keep") {
		t.Fatalf("no keep hint: %s", c.ta.errOut)
	}
}

func TestSetupSiteSelection(t *testing.T) {
	cases := []struct {
		name  string
		input string
		args  []string
		want  string
	}{
		{"default internal reference", "\n", nil, siteB},
		{"number", "1\n", nil, siteA},
		{"flag by name", "", []string{"-s", "LAB"}, siteA},
		{"flag by reference", "", []string{"--site", "Default"}, siteB},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := newSetupCase(t, tc.input, newKey)
			c.twoSites()
			args := append([]string{"-H", c.fake.Host(), "-p", c.fake.Pin().String()}, tc.args...)
			cfg := c.wantSuccess(c.run(args...))
			if cfg.SiteID != tc.want {
				t.Fatalf("site %s, want %s", cfg.SiteID, tc.want)
			}
		})
	}
	for _, tc := range []struct {
		name  string
		input string
		args  []string
	}{
		{"unknown flag site", "", []string{"-s", "office"}},
		{"bad number", "7\n", nil},
		{"not a number", "lab\n", nil},
		{"no input", "", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := newSetupCase(t, tc.input, newKey)
			c.twoSites()
			args := append([]string{"-H", c.fake.Host(), "-p", c.fake.Pin().String()}, tc.args...)
			c.wantNothingSaved(c.run(args...), exitFailure)
		})
	}
	t.Run("no sites", func(t *testing.T) {
		c := newSetupCase(t, "", newKey)
		c.sites()
		c.wantNothingSaved(c.run("-H", c.fake.Host(), "-p", c.fake.Pin().String()), exitFailure)
	})
}

func TestSetupVersionWarning(t *testing.T) {
	c := newSetupCase(t, "", newKey)
	c.fake.JSON("/v1/info", http.StatusOK, []byte(`{"applicationVersion":"10.1.2"}`))
	c.wantSuccess(c.run("-H", c.fake.Host(), "-p", c.fake.Pin().String()))
	if !strings.Contains(c.ta.errOut.String(), "Warning: version 11.0.104 or later") {
		t.Fatalf("no warning: %s", c.ta.errOut)
	}
}

func TestSetupFailures(t *testing.T) {
	t.Run("rejected key", func(t *testing.T) {
		c := newSetupCase(t, "", "wrong-key")
		c.wantNothingSaved(c.run("-H", c.fake.Host(), "-p", c.fake.Pin().String()), exitFailure)
		if !strings.Contains(c.ta.errOut.String(), "connection test failed") {
			t.Fatalf("stderr: %s", c.ta.errOut)
		}
	})
	t.Run("sites error", func(t *testing.T) {
		c := newSetupCase(t, "", newKey)
		c.fake.Error("/v1/sites", http.StatusInternalServerError, "api.err")
		c.wantNothingSaved(c.run("-H", c.fake.Host(), "-p", c.fake.Pin().String()), exitFailure)
	})
	t.Run("empty key and none stored", func(t *testing.T) {
		c := newSetupCase(t, "", "")
		c.wantNothingSaved(c.run("-H", c.fake.Host()), exitFailure)
	})
	t.Run("password read fails", func(t *testing.T) {
		c := newSetupCase(t, "")
		c.wantNothingSaved(c.run("-H", c.fake.Host()), exitFailure)
	})
	t.Run("store unavailable", func(t *testing.T) {
		c := newSetupCase(t, "", newKey)
		c.ta.store.openErr = errors.New("no bus")
		c.wantNothingSaved(c.run("-H", c.fake.Host()), exitFailure)
	})
	t.Run("store read fails", func(t *testing.T) {
		c := newSetupCase(t, "", newKey)
		c.ta.store.getErr = errors.New("locked")
		c.wantNothingSaved(c.run("-H", c.fake.Host()), exitFailure)
	})
	t.Run("store write fails", func(t *testing.T) {
		c := newSetupCase(t, "", newKey)
		c.ta.store.setErr = errors.New("locked")
		code := c.run("-H", c.fake.Host(), "-p", c.fake.Pin().String())
		if code != exitFailure {
			t.Fatalf("exit %d", code)
		}
		if _, ok := c.saved(); ok {
			t.Fatal("configuration saved after the key save failed")
		}
	})
	t.Run("config write fails", func(t *testing.T) {
		c := newSetupCase(t, "", newKey)
		dir := filepath.Join(t.TempDir(), "ro")
		if err := os.Mkdir(dir, 0o500); err != nil {
			t.Fatal(err)
		}
		c.path = filepath.Join(dir, "sub", "config.json")
		if code := c.run("-H", c.fake.Host(), "-p", c.fake.Pin().String()); code != exitFailure {
			t.Fatalf("exit %d", code)
		}
	})
	t.Run("unreachable host", func(t *testing.T) {
		c := newSetupCase(t, "", newKey)
		c.wantNothingSaved(c.run("-H", "127.0.0.1:1"), exitFailure)
	})
	t.Run("invalid host answer", func(t *testing.T) {
		c := newSetupCase(t, "https://bad/\n", newKey)
		c.wantNothingSaved(c.run(), exitFailure)
	})
	t.Run("no host answer", func(t *testing.T) {
		c := newSetupCase(t, "", newKey)
		c.wantNothingSaved(c.run(), exitFailure)
	})
	t.Run("unusable existing config", func(t *testing.T) {
		c := newSetupCase(t, "", newKey)
		if err := os.WriteFile(c.path, []byte("{"), 0o600); err != nil {
			t.Fatal(err)
		}
		c.ta.stdin = strings.NewReader(c.fake.Host() + "\ny\n")
		c.wantSuccess(c.run())
		if !strings.Contains(c.ta.errOut.String(), "will be replaced") {
			t.Fatalf("stderr: %s", c.ta.errOut)
		}
	})
}

func TestSetupUsage(t *testing.T) {
	cases := []struct {
		name string
		args []string
		tty  bool
	}{
		{"no terminal", nil, false},
		{"extra argument", []string{"now"}, true},
		{"unknown flag", []string{"--key", "x"}, true},
		{"bad pin", []string{"-p", "sha1//abc"}, true},
		{"three pins", []string{"-p", wrongPin.String(), "-p", wrongPin.String(), "-p", wrongPin.String()}, true},
		{"bad host", []string{"-H", "https://host/"}, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := newSetupCase(t, "", newKey)
			c.ta.term.tty = tc.tty
			c.wantNothingSaved(c.run(tc.args...), exitUsage)
			if !strings.Contains(c.ta.errOut.String(), "Usage: unifi-mcp setup") {
				t.Fatalf("no usage: %s", c.ta.errOut)
			}
		})
	}
	t.Run("help", func(t *testing.T) {
		c := newSetupCase(t, "")
		if code := c.run("-h"); code != exitOK {
			t.Fatalf("exit %d", code)
		}
		if !strings.Contains(c.ta.out.String(), "--pin") {
			t.Fatalf("help: %s", c.ta.out)
		}
	})
}

func TestPrintableStripsControlCharacters(t *testing.T) {
	in := "CN=evil\x1b[1A\x1b[2K  fingerprint: sha256//x\u200b"
	got := printable(in)
	if strings.ContainsAny(got, "\x1b\u200b") || !strings.HasPrefix(got, "CN=evil") {
		t.Fatalf("printable(%q) = %q", in, got)
	}
	if printable("Home Site ü") != "Home Site ü" {
		t.Fatal("printable text changed")
	}
}

func TestSetupFingerprintPrintedLast(t *testing.T) {
	c := newSetupCase(t, "y\n", newKey)
	c.wantSuccess(c.run("-H", c.fake.Host()))
	out := c.ta.errOut.String()
	fp := strings.Index(out, "fingerprint:")
	if fp < 0 || fp < strings.Index(out, "not after:") || fp > strings.Index(out, "Accept this fingerprint?") {
		t.Fatalf("fingerprint is not directly above the prompt: %s", out)
	}
}
