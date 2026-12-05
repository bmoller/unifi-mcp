package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"

	"github.com/bmoller/unifi-mcp/internal/transport"
)

// Version is the only configuration file format version that this program reads and writes.
const Version = 1

const (
	maxFileSize = 64 << 10
	maxPins     = 2
	maxSiteName = 256
)

var (
	// ErrNotFound reports a missing configuration file.
	ErrNotFound = errors.New("configuration file not found")
	// ErrPermissions reports a configuration file that group or other users can access.
	ErrPermissions = errors.New("configuration file must be accessible only by its owner (mode 0600)")
	// ErrInvalid reports a configuration that breaks a rule.
	ErrInvalid = errors.New("invalid configuration")
)

var (
	uuidPattern  = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
	labelPattern = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9-]{0,61}[A-Za-z0-9])?$`)
)

// Config is the connection configuration. It never contains the API key.
type Config struct {
	Version  int      `json:"version"`
	Host     string   `json:"host"`
	SiteID   string   `json:"siteId"`
	SiteName string   `json:"siteName"`
	Pins     []string `json:"pins"`
}

// DefaultPath returns $XDG_CONFIG_HOME/unifi-mcp/config.json.
func DefaultPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "unifi-mcp", "config.json"), nil
}

// Load reads and validates the configuration file at path.
func Load(path string) (Config, error) {
	var c Config
	f, err := os.Open(path) //nolint:gosec // path is the operator's configuration file
	if errors.Is(err, fs.ErrNotExist) {
		return c, fmt.Errorf("%w: %s", ErrNotFound, path)
	}
	if err != nil {
		return c, err
	}
	defer func() { _ = f.Close() }()
	// Check the open file, not the path, so that the file cannot be replaced between the check
	// and the read.
	fi, err := f.Stat()
	if err != nil {
		return c, err
	}
	if fi.Mode().Perm()&0o077 != 0 {
		return c, fmt.Errorf("%w: %s has mode %04o", ErrPermissions, path, fi.Mode().Perm())
	}
	if err := checkOwner(fi); err != nil {
		return c, fmt.Errorf("%w: %s: %v", ErrPermissions, path, err)
	}
	data, err := io.ReadAll(io.LimitReader(f, maxFileSize+1))
	if err != nil {
		return c, err
	}
	if len(data) > maxFileSize {
		return c, fmt.Errorf("%w: file is larger than %d bytes", ErrInvalid, maxFileSize)
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&c); err != nil {
		return c, fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	if dec.More() {
		return c, fmt.Errorf("%w: unexpected data after the JSON object", ErrInvalid)
	}
	return c, c.Validate()
}

// Save validates c and writes it to path atomically with mode 0600.
func Save(path string, c Config) error {
	if err := c.Validate(); err != nil {
		return err
	}
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	// MkdirAll keeps the mode of a directory that already exists.
	if err := os.Chmod(dir, 0o700); err != nil { //nolint:gosec // a directory needs the execute bit; 0700 is owner-only
		return err
	}
	tmp, err := os.CreateTemp(dir, ".config-*.json")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer func() { _ = os.Remove(tmpName) }()
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}

// Validate checks every rule for the configuration file.
func (c Config) Validate() error {
	if c.Version != Version {
		return fmt.Errorf("%w: version must be %d", ErrInvalid, Version)
	}
	if err := ValidateHost(c.Host); err != nil {
		return err
	}
	if !uuidPattern.MatchString(c.SiteID) {
		return fmt.Errorf("%w: siteId must be a UUID", ErrInvalid)
	}
	if len(c.SiteName) > maxSiteName {
		return fmt.Errorf("%w: siteName is longer than %d characters", ErrInvalid, maxSiteName)
	}
	if _, err := c.ParsedPins(); err != nil {
		return err
	}
	return nil
}

// ParsedPins returns the configured pins.
func (c Config) ParsedPins() ([]transport.Pin, error) {
	if len(c.Pins) == 0 || len(c.Pins) > maxPins {
		return nil, fmt.Errorf("%w: pins must contain 1 or 2 values", ErrInvalid)
	}
	out := make([]transport.Pin, 0, len(c.Pins))
	for _, s := range c.Pins {
		p, err := transport.ParsePin(s)
		if err != nil {
			return nil, fmt.Errorf("%w: %v", ErrInvalid, err)
		}
		for _, q := range out {
			if q == p {
				return nil, fmt.Errorf("%w: duplicate pin %s", ErrInvalid, s)
			}
		}
		out = append(out, p)
	}
	return out, nil
}

// ValidateHost checks that h is a host name or IP address with an optional port, and nothing else.
func ValidateHost(h string) error {
	invalid := fmt.Errorf("%w: host must be a host name or IP address with an optional :port", ErrInvalid)
	if h == "" || strings.ContainsAny(h, "/@?# \t") {
		return invalid
	}
	if _, err := netip.ParseAddr(h); err == nil {
		return nil
	}
	name := h
	if hp, port, err := net.SplitHostPort(h); err == nil {
		n, err := strconv.Atoi(port)
		if err != nil || n < 1 || n > 65535 {
			return invalid
		}
		name = hp
	}
	name = strings.TrimSuffix(strings.TrimPrefix(name, "["), "]")
	if _, err := netip.ParseAddr(name); err == nil {
		return nil
	}
	if len(name) > 253 {
		return invalid
	}
	for _, label := range strings.Split(name, ".") {
		if !labelPattern.MatchString(label) {
			return invalid
		}
	}
	return nil
}

// checkOwner refuses a file that another user owns.
func checkOwner(fi fs.FileInfo) error {
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok {
		return nil
	}
	if int(st.Uid) != os.Getuid() {
		return fmt.Errorf("owned by user %d, not by the current user", st.Uid)
	}
	return nil
}
