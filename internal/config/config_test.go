package config

import (
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func pin(seed string) string {
	sum := sha256.Sum256([]byte(seed))
	return "sha256//" + base64.StdEncoding.EncodeToString(sum[:])
}

func valid() Config {
	return Config{
		Version: Version,
		Host:    "192.168.1.1",
		// The default-site ID that is the same on every console; see fakeunifi.SiteID.
		SiteID:   "88f7af54-98f8-306a-a1c7-c9349722b1f6",
		SiteName: "Default",
		Pins:     []string{pin("a")},
	}
}

func TestSaveLoadRoundTrip(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "unifi-mcp")
	path := filepath.Join(dir, "config.json")
	want := valid()
	want.Pins = append(want.Pins, pin("b"))
	if err := Save(path, want); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != 0o600 {
		t.Fatalf("file mode %v, want 0600", fi.Mode().Perm())
	}
	di, _ := os.Stat(dir)
	if di.Mode().Perm() != 0o700 {
		t.Fatalf("directory mode %v, want 0700", di.Mode().Perm())
	}
	got, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if got.Host != want.Host || got.SiteID != want.SiteID || len(got.Pins) != 2 {
		t.Fatalf("got %+v", got)
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Fatalf("temporary files left behind: %v", entries)
	}
}

func TestSaveReplacesExisting(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	c := valid()
	if err := Save(path, c); err != nil {
		t.Fatal(err)
	}
	c.Host = "unifi.home.arpa"
	if err := Save(path, c); err != nil {
		t.Fatal(err)
	}
	got, err := Load(path)
	if err != nil || got.Host != "unifi.home.arpa" {
		t.Fatalf("got %+v err %v", got, err)
	}
}

func TestSaveRefusesInvalid(t *testing.T) {
	c := valid()
	c.Pins = nil
	path := filepath.Join(t.TempDir(), "config.json")
	if err := Save(path, c); !errors.Is(err, ErrInvalid) {
		t.Fatalf("error = %v, want ErrInvalid", err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("invalid configuration was written")
	}
}

func TestLoadMissing(t *testing.T) {
	_, err := Load(filepath.Join(t.TempDir(), "none.json"))
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("error = %v, want ErrNotFound", err)
	}
}

func TestLoadRefusesLoosePermissions(t *testing.T) {
	for _, mode := range []os.FileMode{0o640, 0o604, 0o644, 0o660, 0o666} {
		path := filepath.Join(t.TempDir(), "config.json")
		if err := Save(path, valid()); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(path, mode); err != nil {
			t.Fatal(err)
		}
		if _, err := Load(path); !errors.Is(err, ErrPermissions) {
			t.Errorf("mode %v: error = %v, want ErrPermissions", mode, err)
		}
	}
}

func TestLoadRejectsMalformed(t *testing.T) {
	// siteId below is the default-site ID that is the same on every console; see fakeunifi.SiteID.
	cases := map[string]string{
		"not json":      "{",
		"unknown field": `{"version":1,"host":"h","siteId":"88f7af54-98f8-306a-a1c7-c9349722b1f6","pins":["` + pin("a") + `"],"apiKey":"x"}`,
		"trailing data": `{"version":1} {}`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "config.json")
			if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
				t.Fatal(err)
			}
			if _, err := Load(path); !errors.Is(err, ErrInvalid) {
				t.Fatalf("error = %v, want ErrInvalid", err)
			}
		})
	}
}

func TestValidate(t *testing.T) {
	cases := map[string]func(*Config){
		"wrong version":       func(c *Config) { c.Version = 2 },
		"empty host":          func(c *Config) { c.Host = "" },
		"host with scheme":    func(c *Config) { c.Host = "https://192.168.1.1" },
		"host with path":      func(c *Config) { c.Host = "192.168.1.1/proxy" },
		"host with user":      func(c *Config) { c.Host = "admin@192.168.1.1" },
		"host with query":     func(c *Config) { c.Host = "unifi?x=1" },
		"host with bad port":  func(c *Config) { c.Host = "unifi:99999" },
		"host with zero port": func(c *Config) { c.Host = "unifi:0" },
		"host with bad label": func(c *Config) { c.Host = "uni_fi.lan" },
		"host with space":     func(c *Config) { c.Host = "uni fi" },
		"bad site id":         func(c *Config) { c.SiteID = "default" },
		"no pins":             func(c *Config) { c.Pins = nil },
		"three pins":          func(c *Config) { c.Pins = []string{pin("a"), pin("b"), pin("c")} },
		"bad pin":             func(c *Config) { c.Pins = []string{"sha256//abc"} },
		"duplicate pins":      func(c *Config) { c.Pins = []string{pin("a"), pin("a")} },
		"long site name":      func(c *Config) { c.SiteName = strings.Repeat("x", 257) },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			c := valid()
			mutate(&c)
			if err := c.Validate(); !errors.Is(err, ErrInvalid) {
				t.Fatalf("Validate() = %v, want ErrInvalid", err)
			}
		})
	}
}

func TestValidateHostAccepts(t *testing.T) {
	for _, h := range []string{"192.168.1.1", "192.168.1.1:443", "unifi", "unifi.home.arpa:8443", "fe80::1", "[fe80::1]", "[fe80::1]:443", "UDM-Pro.lan"} {
		if err := ValidateHost(h); err != nil {
			t.Errorf("ValidateHost(%q) = %v", h, err)
		}
	}
}

func TestDefaultPath(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", "/tmp/xdg-test")
	p, err := DefaultPath()
	if err != nil {
		t.Fatal(err)
	}
	if p != "/tmp/xdg-test/unifi-mcp/config.json" {
		t.Fatalf("DefaultPath() = %q", p)
	}
}

func TestSaveTightensExistingDirectory(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "unifi-mcp")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := Save(filepath.Join(dir, "config.json"), valid()); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(dir)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != 0o700 {
		t.Fatalf("directory mode %04o", fi.Mode().Perm())
	}
}
