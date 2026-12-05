//go:build live

package unifi

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/bmoller/unifi-mcp/internal/config"
	"github.com/bmoller/unifi-mcp/internal/secret"
	"github.com/bmoller/unifi-mcp/internal/transport"
)

// TestLive calls every read endpoint that the tools use against the configured console. Run it
// with UNIFI_MCP_LIVE=1 go test -tags live ./internal/unifi/ (quickstart.md § 2).
func TestLive(t *testing.T) {
	if os.Getenv("UNIFI_MCP_LIVE") != "1" {
		t.Skip("set UNIFI_MCP_LIVE=1 to run live tests")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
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
	c := New(hc, cfg.Host, cfg.SiteID, nil)
	page := ListOptions{Limit: 25}

	// noSecrets fails when v serializes with a field name of a Wi-Fi secret.
	noSecrets := func(t *testing.T, v any) {
		t.Helper()
		b, _ := json.Marshal(v)
		s := strings.ToLower(string(b))
		if strings.Contains(s, "passphrase") || strings.Contains(s, "presharedkey") {
			t.Fatalf("output names a secret field: %s", b)
		}
	}
	check := func(name string, fn func(t *testing.T) any) {
		t.Run(name, func(t *testing.T) {
			v := fn(t)
			noSecrets(t, v)
			t.Logf("%s: ok", name)
		})
	}
	must := func(t *testing.T, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}

	check("info", func(t *testing.T) any {
		info, err := c.GetInfo(ctx)
		must(t, err)
		if !VersionAtLeast(info.ApplicationVersion) {
			t.Logf("version %s is older than %s", info.ApplicationVersion, MinimumVersion)
		}
		return info
	})
	check("sites", func(t *testing.T) any { v, err := c.ListSites(ctx); must(t, err); return v })

	devices, err := c.ListDevices(ctx, page)
	must(t, err)
	check("device detail and statistics", func(t *testing.T) any {
		if len(devices.Data) == 0 {
			t.Skip("no devices")
		}
		d, err := c.GetDevice(ctx, devices.Data[0].ID)
		must(t, err)
		s, err := c.GetDeviceStatistics(ctx, devices.Data[0].ID)
		must(t, err)
		return []any{d, s}
	})

	clients, err := c.ListClients(ctx, page)
	must(t, err)
	check("client detail and counts", func(t *testing.T) any {
		out := []any{clients}
		if len(clients.Data) > 0 {
			cl, err := c.GetClient(ctx, clients.Data[0].ID)
			must(t, err)
			out = append(out, cl)
		}
		for _, typ := range ClientTypes {
			n, err := c.CountClientsByType(ctx, typ)
			must(t, err)
			out = append(out, n)
		}
		return out
	})

	check("wans", func(t *testing.T) any { v, err := c.ListWANs(ctx, page); must(t, err); return v })
	check("networks", func(t *testing.T) any {
		p, err := c.ListNetworks(ctx, page)
		must(t, err)
		out := []any{p}
		for _, n := range p.Data {
			d, err := c.GetNetwork(ctx, n.ID)
			must(t, err)
			out = append(out, d)
		}
		return out
	})
	check("wifi", func(t *testing.T) any {
		p, err := c.ListWifiBroadcasts(ctx, page)
		must(t, err)
		out := []any{p}
		for _, b := range p.Data {
			d, err := c.GetWifiBroadcast(ctx, b.ID)
			must(t, err)
			out = append(out, d)
		}
		return out
	})
	check("firewall", func(t *testing.T) any {
		z, err := c.ListFirewallZones(ctx, page)
		must(t, err)
		p, err := c.ListFirewallPolicies(ctx, page)
		must(t, err)
		out := []any{z, p}
		if len(z.Data) >= 2 {
			o, err := c.GetFirewallPolicyOrder(ctx, z.Data[0].ID, z.Data[1].ID)
			must(t, err)
			out = append(out, o)
		}
		return out
	})
	check("acl", func(t *testing.T) any {
		r, err := c.ListACLRules(ctx, page)
		must(t, err)
		o, err := c.GetACLRuleOrder(ctx)
		must(t, err)
		return []any{r, o}
	})
	check("dns", func(t *testing.T) any { v, err := c.ListDNSPolicies(ctx, page); must(t, err); return v })
	check("vpn", func(t *testing.T) any {
		s, err := c.ListVPNServers(ctx, page)
		must(t, err)
		tun, err := c.ListVPNTunnels(ctx, page)
		must(t, err)
		return []any{s, tun}
	})
}
