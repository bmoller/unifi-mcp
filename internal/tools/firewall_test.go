package tools

import (
	"testing"

	"github.com/bmoller/unifi-mcp/internal/testutil/fakeunifi"
	"github.com/bmoller/unifi-mcp/internal/unifi"
)

func init() {
	toolCases = append(toolCases,
		toolCase{"list_firewall_zones", nil},
		toolCase{"list_firewall_policies", nil},
		toolCase{"list_firewall_policies", map[string]any{"source_zone_id": fakeunifi.IoTZoneID, "destination_zone_id": fakeunifi.InternalZoneID}},
		toolCase{"get_firewall_policy_order", map[string]any{"source_zone_id": fakeunifi.IoTZoneID, "destination_zone_id": fakeunifi.InternalZoneID}},
	)
}

func TestListFirewallZones(t *testing.T) {
	h := newHarness(t)
	var p unifi.Page[unifi.FirewallZone]
	h.ok(t, "list_firewall_zones", nil, &p)
	if p.TotalCount != 3 || len(p.Data[0].NetworkIDs) != 2 || p.Data[0].Origin != "SYSTEM_DEFINED" || p.Data[2].NetworkIDs == nil {
		t.Fatalf("page %+v", p)
	}
}

func TestListFirewallPolicies(t *testing.T) {
	h := newHarness(t)
	var p unifi.Page[unifi.FirewallPolicy]
	h.ok(t, "list_firewall_policies", nil, &p)
	if p.TotalCount != 7 {
		t.Fatalf("page %+v", p)
	}
	byName := map[string]unifi.FirewallPolicy{}
	for _, pol := range p.Data {
		byName[pol.Name] = pol
	}

	block := byName["IoT to Internal block"]
	if block.ActionType != "BLOCK" || block.SourceZoneID != fakeunifi.IoTZoneID || block.IPVersion != "IPV4" ||
		len(block.ConnectionStates) != 2 || block.IPsecFilter != "MATCH_NOT_ENCRYPTED" || !block.LoggingEnabled || block.Description == "" {
		t.Fatalf("block %+v", block)
	}
	src, dst := block.SourceTrafficFilter, block.DestinationTrafficFilter
	if src.Type != "NETWORK" || src.NetworkFilter.IDs[0] != fakeunifi.IoTNetworkID || src.MACAddresses[0] != "aa:bb:cc:dd:ee:03" {
		t.Fatalf("source %+v", src)
	}
	if dst.IPAddressFilter == nil || !dst.IPAddressFilter.MatchOpposite || len(dst.IPAddressFilter.Items) != 3 ||
		dst.IPAddressFilter.Items[2].Start != "192.168.1.20" || dst.PortFilter == nil || *dst.PortFilter.Items[0].Value != 443 ||
		*dst.PortFilter.Items[1].Stop != 8080 {
		t.Fatalf("destination %+v", dst)
	}

	web := byName["Allow web"]
	if web.SourceTrafficFilter.MACAddresses[0] != "aa:bb:cc:dd:ee:04" || web.DestinationTrafficFilter.Domains[0] != "example.com" ||
		web.DestinationTrafficFilter.PortFilter.TrafficMatchingListID == "" {
		t.Fatalf("web %+v", web)
	}
	if r := byName["Block regions"]; r.ActionType != "REJECT" || len(r.SourceTrafficFilter.Regions) != 2 || r.DestinationTrafficFilter.ApplicationIDs[0] != 65538 {
		t.Fatalf("regions %+v", r)
	}
	if v := byName["VPN users"]; v.SourceTrafficFilter.VPNServerFilter == nil || v.DestinationTrafficFilter.ApplicationCategoryIDs[0] != 4 || v.IPVersion != "IPV6" {
		t.Fatalf("vpn %+v", v)
	}
	if tun := byName["Tunnel"]; tun.SourceTrafficFilter.SiteToSiteVPNTunnelID == "" || tun.DestinationTrafficFilter.Type != "PORT" {
		t.Fatalf("tunnel %+v", tun)
	}
	if iid := byName["IID"]; iid.SourceTrafficFilter.IPv6IID != "::1234" || iid.DestinationTrafficFilter.IPAddressFilter.TrafficMatchingListID == "" {
		t.Fatalf("iid %+v", iid)
	}
	if a := byName["Any"]; a.SourceTrafficFilter != nil || a.DestinationTrafficFilter != nil || a.Origin != "SYSTEM_DEFINED" {
		t.Fatalf("any %+v", a)
	}
}

func TestListFirewallPoliciesZoneFilters(t *testing.T) {
	h := newHarness(t)
	cases := []struct {
		args   map[string]any
		filter string
		total  int64
	}{
		{map[string]any{"source_zone_id": fakeunifi.ExternalZoneID}, "source.zoneId.eq(" + fakeunifi.ExternalZoneID + ")", 3},
		{map[string]any{"destination_zone_id": fakeunifi.InternalZoneID}, "destination.zoneId.eq(" + fakeunifi.InternalZoneID + ")", 4},
		{map[string]any{"source_zone_id": fakeunifi.IoTZoneID, "destination_zone_id": fakeunifi.InternalZoneID},
			"and(source.zoneId.eq(" + fakeunifi.IoTZoneID + "), destination.zoneId.eq(" + fakeunifi.InternalZoneID + "))", 1},
	}
	for _, tc := range cases {
		h.fake.ResetRequests()
		var p unifi.Page[unifi.FirewallPolicy]
		h.ok(t, "list_firewall_policies", tc.args, &p)
		if p.TotalCount != tc.total {
			t.Errorf("%v: total %d, want %d", tc.args, p.TotalCount, tc.total)
		}
		if f := h.fake.Requests()[0].Query.Get("filter"); f != tc.filter {
			t.Errorf("filter %q, want %q", f, tc.filter)
		}
	}
	h.wantValidation(t, "list_firewall_policies", map[string]any{"source_zone_id": "x') or ('1"})
	h.wantValidation(t, "list_firewall_policies", map[string]any{"destination_zone_id": "External"})
}

func TestGetFirewallPolicyOrder(t *testing.T) {
	h := newHarness(t)
	var o unifi.FirewallPolicyOrder
	h.ok(t, "get_firewall_policy_order", map[string]any{"source_zone_id": fakeunifi.IoTZoneID, "destination_zone_id": fakeunifi.InternalZoneID}, &o)
	if len(o.BeforeSystemDefined) != 1 || o.AfterSystemDefined == nil || o.SourceZoneID != fakeunifi.IoTZoneID {
		t.Fatalf("order %+v", o)
	}
	q := h.fake.Requests()[0].Query
	if q.Get("sourceFirewallZoneId") != fakeunifi.IoTZoneID || q.Get("destinationFirewallZoneId") != fakeunifi.InternalZoneID {
		t.Fatalf("query %v", q)
	}
	h.wantValidation(t, "get_firewall_policy_order", map[string]any{"source_zone_id": fakeunifi.IoTZoneID})
	h.wantValidation(t, "get_firewall_policy_order", map[string]any{"source_zone_id": "x", "destination_zone_id": fakeunifi.IoTZoneID})
	h.wantValidation(t, "get_firewall_policy_order", map[string]any{"source_zone_id": fakeunifi.IoTZoneID, "destination_zone_id": "x"})
}
