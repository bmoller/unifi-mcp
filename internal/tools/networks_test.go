package tools

import (
	"testing"

	"github.com/bmoller/unifi-mcp/internal/testutil/fakeunifi"
	"github.com/bmoller/unifi-mcp/internal/unifi"
)

func init() {
	fixtureInstallers = append(fixtureInstallers, (*fakeunifi.Server).InstallConfiguration)
	toolCases = append(toolCases,
		toolCase{"list_networks", nil},
		toolCase{"get_network", map[string]any{"network_id": fakeunifi.DefaultNetworkID}},
		toolCase{"get_network", map[string]any{"network_id": fakeunifi.IoTNetworkID}},
		toolCase{"get_network", map[string]any{"network_id": fakeunifi.SwitchNetworkID}},
		toolCase{"get_network", map[string]any{"network_id": fakeunifi.UnmanagedNetworkID}},
	)
}

func TestListNetworks(t *testing.T) {
	h := newHarness(t)
	var p unifi.Page[unifi.Network]
	h.ok(t, "list_networks", map[string]any{"limit": 2, "offset": 1}, &p)
	if p.TotalCount != 4 || p.Count != 2 || p.Data[0].Name != "IoT" || p.Data[0].VLANID != 20 || p.Data[0].Origin != "USER_DEFINED" {
		t.Fatalf("page %+v", p)
	}
	h.wantValidation(t, "list_networks", map[string]any{"limit": 300})
	h.wantValidation(t, "list_networks", map[string]any{"name": "x"})
}

func TestGetNetwork(t *testing.T) {
	h := newHarness(t)
	var n unifi.NetworkDetail
	h.ok(t, "get_network", map[string]any{"network_id": fakeunifi.DefaultNetworkID}, &n)
	if n.Subnet != "192.168.1.0/24" || n.GatewayIPAddress != "192.168.1.1" || n.ZoneID != fakeunifi.InternalZoneID {
		t.Fatalf("network %+v", n)
	}
	if n.InternetAccessEnabled == nil || !*n.InternetAccessEnabled || n.IsolationEnabled == nil || *n.IsolationEnabled {
		t.Fatalf("flags %+v", n)
	}
	if n.DHCP == nil || n.DHCP.Mode != "SERVER" || n.DHCP.RangeStart != "192.168.1.100" || n.DHCP.RangeStop != "192.168.1.250" ||
		*n.DHCP.LeaseTimeSeconds != 86400 || len(n.DHCP.DNSServers) != 2 || n.DHCP.DomainName != "home.example" {
		t.Fatalf("dhcp %+v", n.DHCP)
	}

	var relay unifi.NetworkDetail
	h.ok(t, "get_network", map[string]any{"network_id": fakeunifi.IoTNetworkID}, &relay)
	if relay.Subnet != "10.20.0.0/22" || relay.DHCP == nil || relay.DHCP.Mode != "RELAY" || relay.DHCP.RangeStart != "" || relay.DHCP.LeaseTimeSeconds != nil {
		t.Fatalf("relay network %+v %+v", relay, relay.DHCP)
	}

	var sw unifi.NetworkDetail
	h.ok(t, "get_network", map[string]any{"network_id": fakeunifi.SwitchNetworkID}, &sw)
	if sw.Management != "SWITCH" || sw.ZoneID != "" || sw.IsolationEnabled != nil || sw.Subnet != "10.30.0.0/24" || sw.DHCP.Mode != "SERVER" {
		t.Fatalf("switch network %+v", sw)
	}

	var un unifi.NetworkDetail
	h.ok(t, "get_network", map[string]any{"network_id": fakeunifi.UnmanagedNetworkID}, &un)
	if un.Subnet != "" || un.DHCP != nil || un.VLANID != 40 {
		t.Fatalf("unmanaged network %+v", un)
	}

	if te := h.fails(t, "get_network", map[string]any{"network_id": fakeunifi.MissingID}); te.Category != string(unifi.CategoryNotFound) {
		t.Fatalf("category %s", te.Category)
	}
	h.wantValidation(t, "get_network", map[string]any{"network_id": "IoT"})
}
