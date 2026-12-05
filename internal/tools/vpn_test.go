package tools

import (
	"testing"

	"github.com/bmoller/unifi-mcp/internal/unifi"
)

func init() {
	toolCases = append(toolCases, toolCase{"list_vpn_servers", nil}, toolCase{"list_site_to_site_vpn_tunnels", nil})
}

func TestListVPN(t *testing.T) {
	h := newHarness(t)
	var s unifi.Page[unifi.VPNServer]
	h.ok(t, "list_vpn_servers", nil, &s)
	if s.TotalCount != 2 || s.Data[0].Type != "WIREGUARD" || !s.Data[0].Enabled || s.Data[1].Enabled {
		t.Fatalf("servers %+v", s)
	}
	var tun unifi.Page[unifi.VPNTunnel]
	h.ok(t, "list_site_to_site_vpn_tunnels", map[string]any{"limit": 1, "offset": 1}, &tun)
	if tun.TotalCount != 2 || tun.Count != 1 || tun.Data[0].Name != "Cabin" || tun.Data[0].Origin != "DERIVED" {
		t.Fatalf("tunnels %+v", tun)
	}
}
