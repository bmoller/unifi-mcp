package unifi

import (
	"fmt"
	"log/slog"
	"net/netip"
	"regexp"
	"strings"
	"sync"
	"time"
)

var (
	uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
	hexPattern  = regexp.MustCompile(`^[0-9a-f]{12}$`)
)

// IsUUID reports whether s has 8-4-4-4-12 hexadecimal UUID syntax.
func IsUUID(s string) bool {
	return uuidPattern.MatchString(s)
}

// NormalizeMAC returns s in lower case with colons, or false when s is not a MAC address.
// It accepts colon, hyphen, or no separators.
func NormalizeMAC(s string) (string, bool) {
	hex := strings.ToLower(strings.NewReplacer(":", "", "-", "").Replace(s))
	if !hexPattern.MatchString(hex) {
		return "", false
	}
	var b strings.Builder
	for i := 0; i < len(hex); i += 2 {
		if i > 0 {
			b.WriteByte(':')
		}
		b.WriteString(hex[i : i+2])
	}
	return b.String(), true
}

func validateUUID(field, v string) error {
	if !IsUUID(v) {
		return fmt.Errorf("%s is not a UUID", field)
	}
	return nil
}

func validateOptionalUUID(field, v string) error {
	if v == "" {
		return nil
	}
	return validateUUID(field, v)
}

func validateRequired(field, v string) error {
	if v == "" {
		return fmt.Errorf("%s is missing", field)
	}
	return nil
}

func validateIP(field, v string, required bool) error {
	if v == "" && !required {
		return nil
	}
	if _, err := netip.ParseAddr(v); err != nil {
		return fmt.Errorf("%s is not an IP address", field)
	}
	return nil
}

func normalizeMACField(field string, v *string, required bool) error {
	if *v == "" && !required {
		return nil
	}
	m, ok := NormalizeMAC(*v)
	if !ok {
		return fmt.Errorf("%s is not a MAC address", field)
	}
	*v = m
	return nil
}

func validateTime(field, v string) error {
	if v == "" {
		return nil
	}
	if _, err := time.Parse(time.RFC3339, v); err != nil {
		return fmt.Errorf("%s is not an RFC 3339 time", field)
	}
	return nil
}

// enumWarner logs one warning for each enum value that the API contract does not list. New
// controller releases can add values, so an unknown value is kept, not rejected.
type enumWarner struct {
	mu     sync.Mutex
	seen   map[string]bool
	logger *slog.Logger
}

func (w *enumWarner) check(field, v string, known ...string) {
	if v == "" {
		return
	}
	for _, k := range known {
		if v == k {
			return
		}
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	key := field + "=" + v
	if w.seen == nil {
		w.seen = map[string]bool{}
	}
	if w.seen[key] || len(w.seen) >= maxEnumWarnings {
		return
	}
	w.seen[key] = true
	if w.logger != nil {
		w.logger.Warn("unknown enum value from controller", "field", field, "value", truncate(v, maxLoggedValue))
	}
}

const (
	// maxEnumWarnings bounds the memory that a misbehaving controller can make the warner use.
	maxEnumWarnings = 256
	// maxLoggedValue bounds the length of controller-supplied text in logs.
	maxLoggedValue = 64
)

func truncate(v string, n int) string {
	if len(v) <= n {
		return v
	}
	return v[:n] + "..."
}
