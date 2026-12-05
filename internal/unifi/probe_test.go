//go:build probe

package unifi

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/bmoller/unifi-mcp/internal/config"
	"github.com/bmoller/unifi-mcp/internal/secret"
	"github.com/bmoller/unifi-mcp/internal/transport"
)

// TestProbe records real controller error responses as fixtures (research.md R17). It sends
// only GET requests. Run it with `make probe` on a host that can reach the console.
func TestProbe(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()

	path := os.Getenv("UNIFI_MCP_CONFIG")
	if path == "" {
		var err error
		if path, err = config.DefaultPath(); err != nil {
			t.Fatal(err)
		}
	}
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	pins, err := cfg.ParsedPins()
	if err != nil {
		t.Fatal(err)
	}
	store, err := secret.Connect()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = store.Close() }()
	key, err := store.Get(ctx, cfg.Host)
	if err != nil {
		t.Fatal(err)
	}

	site := "/v1/sites/" + cfg.SiteID
	cases := []struct {
		name, path, key string
	}{
		{"no-api-key", "/v1/sites", ""},
		{"wrong-api-key", "/v1/sites", "probe-invalid-" + randomHex(t, 16)},
		{"malformed-uuid", "/v1/sites/not-a-uuid/devices", key},
		{"unknown-uuid", site + "/devices/" + randomUUID(t), key},
		{"bad-filter", site + "/devices?filter=name.bogus('x')", key},
		{"limit-above-maximum", site + "/devices?limit=500", key},
		{"unknown-endpoint", site + "/does-not-exist", key},
	}
	for _, tc := range cases {
		hc, err := transport.New(pins, tc.key)
		if err != nil {
			t.Fatal(err)
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, transport.BaseURL(cfg.Host)+apiBasePath+tc.path, nil)
		if err != nil {
			t.Fatal(err)
		}
		resp, err := hc.Do(req)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		body, _ := io.ReadAll(io.LimitReader(resp.Body, maxErrBody))
		_ = resp.Body.Close()

		var parsed map[string]any
		if json.Unmarshal(body, &parsed) == nil {
			for field, fixed := range map[string]any{
				"requestId":   "00000000-0000-0000-0000-000000000000",
				"timestamp":   "2000-01-01T00:00:00Z",
				"requestPath": "/scrubbed",
			} {
				if _, ok := parsed[field]; ok {
					parsed[field] = fixed
				}
			}
		}
		// A success body holds real network inventory. Keep only the paging fields.
		if items, ok := parsed["data"].([]any); ok {
			parsed["data"] = fmt.Sprintf("[%d items removed]", len(items))
		}
		var bodyOut any = parsed
		if parsed == nil {
			bodyOut = string(body)
		}
		out, _ := json.MarshalIndent(map[string]any{
			"case":       tc.name,
			"request":    "GET " + tc.path,
			"source":     "make probe " + time.Now().UTC().Format("2006-01-02"),
			"httpStatus": resp.StatusCode,
			"body":       bodyOut,
		}, "", "  ")
		out = bytes.ReplaceAll(out, []byte(cfg.SiteID), []byte(probeSiteID))
		file := filepath.Join("testdata", "errors", tc.name+".json")
		if err := os.WriteFile(file, append(out, '\n'), 0o600); err != nil {
			t.Fatal(err)
		}
		t.Logf("%s: HTTP %d -> %s", tc.name, resp.StatusCode, file)
	}
}

// probeSiteID replaces the real site ID in fixtures.
const probeSiteID = "00000000-0000-0000-0000-00000000517e"

func randomHex(t *testing.T, n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	return hex.EncodeToString(b)
}

func randomUUID(t *testing.T) string {
	h := randomHex(t, 16)
	return fmt.Sprintf("%s-%s-4%s-a%s-%s", h[0:8], h[8:12], h[13:16], h[17:20], h[20:32])
}
