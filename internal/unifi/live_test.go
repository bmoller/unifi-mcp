//go:build live

package unifi

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bmoller/unifi-mcp/internal/config"
	"github.com/bmoller/unifi-mcp/internal/secret"
	"github.com/bmoller/unifi-mcp/internal/transport"
)

// TestLive calls every read endpoint that the tools use against the configured console. It reads
// every page of every list, requests detail for every item that has a detail endpoint, and shows
// the warnings that the client logs, for example for values outside the documented enums. Run it
// with UNIFI_MCP_LIVE=1 go test -tags live ./internal/unifi/ (quickstart.md § 2).
func TestLive(t *testing.T) {
	if os.Getenv("UNIFI_MCP_LIVE") != "1" {
		t.Skip("set UNIFI_MCP_LIVE=1 to run live tests")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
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
	key, err := store.Get(ctx, cfg.Host)
	_ = store.Close()
	if err != nil {
		t.Fatal(err)
	}
	hc, err := transport.New(pins, key)
	if err != nil {
		t.Fatal(err)
	}
	warnings := &warnLog{t: t}
	logger := slog.New(slog.NewTextHandler(warnings, &slog.HandlerOptions{Level: slog.LevelWarn}))
	c := New(hc, cfg.Host, cfg.SiteID, logger)

	// noSecrets fails when v serializes with a field name of a Wi-Fi secret.
	noSecrets := func(t *testing.T, v any) {
		t.Helper()
		b, _ := json.Marshal(v)
		s := strings.ToLower(string(b))
		if strings.Contains(s, "passphrase") || strings.Contains(s, "presharedkey") {
			t.Fatalf("output names a secret field: %s", b)
		}
	}
	check := func(name string, fn func(t *testing.T) (any, string)) {
		t.Run(name, func(t *testing.T) {
			v, summary := fn(t)
			noSecrets(t, v)
			t.Logf("%s: ok (%s)", name, summary)
		})
	}
	must := func(t *testing.T, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}

	check("info", func(t *testing.T) (any, string) {
		info, err := c.GetInfo(ctx)
		must(t, err)
		if !VersionAtLeast(info.ApplicationVersion) {
			t.Logf("version %s is older than %s", info.ApplicationVersion, MinimumVersion)
		}
		return info, "version " + info.ApplicationVersion
	})
	check("sites", func(t *testing.T) (any, string) {
		v, err := c.ListSites(ctx)
		must(t, err)
		return v, fmt.Sprintf("%d sites", len(v))
	})
	check("devices", func(t *testing.T) (any, string) {
		list := all(ctx, t, c.ListDevices)
		out := []any{list}
		noIP := 0
		for _, d := range list {
			if d.IPAddress == "" {
				noIP++
			}
			detail, err := c.GetDevice(ctx, d.ID)
			must(t, err)
			stats, err := c.GetDeviceStatistics(ctx, d.ID)
			must(t, err)
			out = append(out, detail, stats)
		}
		return out, fmt.Sprintf("%d devices with detail and statistics, %d without an IP address", len(list), noIP)
	})
	check("clients", func(t *testing.T) (any, string) {
		list := all(ctx, t, c.ListClients)
		out := []any{list}
		for _, cl := range list {
			detail, err := c.GetClient(ctx, cl.ID)
			must(t, err)
			out = append(out, detail)
		}
		counts := make([]string, 0, len(ClientTypes))
		for _, typ := range ClientTypes {
			n, err := c.CountClientsByType(ctx, typ)
			must(t, err)
			counts = append(counts, fmt.Sprintf("%s %d", typ, n))
		}
		return out, fmt.Sprintf("%d clients with detail; %s", len(list), strings.Join(counts, ", "))
	})
	check("wans", func(t *testing.T) (any, string) {
		list := all(ctx, t, c.ListWANs)
		return list, fmt.Sprintf("%d WANs", len(list))
	})
	check("networks", func(t *testing.T) (any, string) {
		list := all(ctx, t, c.ListNetworks)
		out := []any{list}
		for _, n := range list {
			d, err := c.GetNetwork(ctx, n.ID)
			must(t, err)
			out = append(out, d)
		}
		return out, fmt.Sprintf("%d networks with detail", len(list))
	})
	check("wifi", func(t *testing.T) (any, string) {
		list := all(ctx, t, c.ListWifiBroadcasts)
		out := []any{list}
		for _, b := range list {
			d, err := c.GetWifiBroadcast(ctx, b.ID)
			must(t, err)
			out = append(out, d)
		}
		return out, fmt.Sprintf("%d broadcasts with detail", len(list))
	})
	check("firewall", func(t *testing.T) (any, string) {
		zones := all(ctx, t, c.ListFirewallZones)
		policies := all(ctx, t, c.ListFirewallPolicies)
		out := []any{zones, policies}
		pairs := 0
		for _, src := range zones {
			for _, dst := range zones {
				o, err := c.GetFirewallPolicyOrder(ctx, src.ID, dst.ID)
				must(t, err)
				out = append(out, o)
				pairs++
			}
		}
		return out, fmt.Sprintf("%d zones, %d policies, ordering for %d zone pairs", len(zones), len(policies), pairs)
	})
	check("acl", func(t *testing.T) (any, string) {
		rules := all(ctx, t, c.ListACLRules)
		o, err := c.GetACLRuleOrder(ctx)
		must(t, err)
		return []any{rules, o}, fmt.Sprintf("%d rules", len(rules))
	})
	check("dns", func(t *testing.T) (any, string) {
		list := all(ctx, t, c.ListDNSPolicies)
		return list, fmt.Sprintf("%d policies", len(list))
	})
	check("vpn", func(t *testing.T) (any, string) {
		servers := all(ctx, t, c.ListVPNServers)
		tunnels := all(ctx, t, c.ListVPNTunnels)
		return []any{servers, tunnels}, fmt.Sprintf("%d servers, %d tunnels", len(servers), len(tunnels))
	})

	t.Logf("client warnings: %d", warnings.count())
}

// all reads every page of a list.
func all[T any](ctx context.Context, t *testing.T, list func(context.Context, ListOptions) (Page[T], error)) []T {
	t.Helper()
	var out []T
	for offset := 0; ; {
		p, err := list(ctx, ListOptions{Offset: offset, Limit: MaxPageSize})
		if err != nil {
			t.Fatalf("offset %d: %v", offset, err)
		}
		out = append(out, p.Data...)
		offset += len(p.Data)
		if len(p.Data) == 0 || int64(offset) >= p.TotalCount {
			return out
		}
	}
}

// warnLog writes client log records to the test log and counts them.
type warnLog struct {
	t  *testing.T
	mu sync.Mutex
	n  int
}

func (w *warnLog) Write(b []byte) (int, error) {
	w.mu.Lock()
	w.n++
	w.mu.Unlock()
	w.t.Logf("client log: %s", strings.TrimRight(string(b), "\n"))
	return len(b), nil
}

func (w *warnLog) count() int {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.n
}
