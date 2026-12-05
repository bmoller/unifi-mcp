package tools

import (
	"testing"

	"github.com/bmoller/unifi-mcp/internal/unifi"
)

func init() {
	toolCases = append(toolCases, toolCase{"list_acl_rules", nil}, toolCase{"get_acl_rule_order", nil})
}

func TestListACLRules(t *testing.T) {
	h := newHarness(t)
	var p unifi.Page[unifi.ACLRule]
	h.ok(t, "list_acl_rules", nil, &p)
	if p.TotalCount != 3 {
		t.Fatalf("page %+v", p)
	}
	ip, mac, ports := p.Data[0], p.Data[1], p.Data[2]
	if ip.Type != "IPV4" || ip.Action != "BLOCK" || ip.SourceFilter.NetworkIDs == nil || ip.SourceFilter.Ports[0] != 22 ||
		ip.DestinationFilter.IPAddressesOrSubnets[0] != "10.40.0.0/24" || len(ip.EnforcingDeviceIDs) != 1 {
		t.Fatalf("ip rule %+v", ip)
	}
	if mac.SourceFilter.MACAddresses[0] != "aa:bb:cc:dd:ee:05" || *mac.SourceFilter.PrefixLength != 24 || mac.DestinationFilter != nil || mac.Enabled {
		t.Fatalf("mac rule %+v", mac)
	}
	if ports.DestinationFilter.Ports[1] != 443 || ports.Origin != "DERIVED" {
		t.Fatalf("ports rule %+v", ports)
	}
}

func TestGetACLRuleOrder(t *testing.T) {
	h := newHarness(t)
	var o unifi.ACLOrder
	h.ok(t, "get_acl_rule_order", nil, &o)
	if len(o.OrderedACLRuleIDs) != 3 {
		t.Fatalf("order %+v", o)
	}
	h.wantValidation(t, "get_acl_rule_order", map[string]any{"limit": 1})
}
