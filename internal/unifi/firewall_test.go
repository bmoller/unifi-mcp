package unifi

import (
	"context"
	"testing"

	"github.com/bmoller/unifi-mcp/internal/testutil/fakeunifi"
)

func TestFirewall(t *testing.T) {
	c := newConfigurationClient(t)
	z, err := c.ListFirewallZones(context.Background(), page)
	if err != nil || z.TotalCount != 3 {
		t.Fatalf("zones %+v, err %v", z, err)
	}
	p, err := c.ListFirewallPolicies(context.Background(), page)
	if err != nil || p.TotalCount != 7 {
		t.Fatalf("policies %+v, err %v", p, err)
	}
	o, err := c.GetFirewallPolicyOrder(context.Background(), fakeunifi.IoTZoneID, fakeunifi.InternalZoneID)
	if err != nil || len(o.BeforeSystemDefined) != 1 {
		t.Fatalf("order %+v, err %v", o, err)
	}
	noCanary(t, []any{z, p, o})
}

func TestFilterBuilders(t *testing.T) {
	if got := FilterAnd(); got != "" {
		t.Fatalf("empty and %q", got)
	}
	if got := FilterAnd("", "a.eq(1)"); got != "a.eq(1)" {
		t.Fatalf("single and %q", got)
	}
	if got := FilterAnd("a.eq(1)", "b.eq(2)", "c.eq(3)"); got != "and(a.eq(1), b.eq(2), c.eq(3))" {
		t.Fatalf("and %q", got)
	}
	if got := FilterEq("name", "it's"); got != "name.eq('it''s')" {
		t.Fatalf("eq %q", got)
	}
}

func TestFirewallValidation(t *testing.T) {
	zones := fakeunifi.SitePath("firewall", "zones")
	listZones := func(c *Client) error { _, err := c.ListFirewallZones(context.Background(), page); return err }
	for name, item := range map[string]string{
		"bad id":      `{"id":"x","name":"z","networkIds":[]}`,
		"no name":     `{"id":"` + fakeunifi.IoTZoneID + `","networkIds":[]}`,
		"bad network": `{"id":"` + fakeunifi.IoTZoneID + `","name":"z","networkIds":["x"]}`,
	} {
		t.Run("zone "+name, func(t *testing.T) { wantInvalidItem(t, zones, item, listZones) })
	}

	policies := fakeunifi.SitePath("firewall", "policies")
	listPolicies := func(c *Client) error { _, err := c.ListFirewallPolicies(context.Background(), page); return err }
	z := fakeunifi.IoTZoneID
	ok := func(extra string) string {
		return `{"id":"` + fakeunifi.IoTNetworkID + `","name":"p","index":1,"action":{"type":"ALLOW"},"source":{"zoneId":"` + z + `"},"destination":{"zoneId":"` + z + `"` + extra + `},"ipProtocolScope":{"ipVersion":"IPV4"}}`
	}
	for name, item := range map[string]string{
		"bad id":          `{"id":"x","name":"p","action":{"type":"ALLOW"},"source":{"zoneId":"` + z + `"},"destination":{"zoneId":"` + z + `"}}`,
		"no name":         `{"id":"` + z + `","action":{"type":"ALLOW"},"source":{"zoneId":"` + z + `"},"destination":{"zoneId":"` + z + `"}}`,
		"no action":       `{"id":"` + z + `","name":"p","source":{"zoneId":"` + z + `"},"destination":{"zoneId":"` + z + `"}}`,
		"bad source zone": `{"id":"` + z + `","name":"p","action":{"type":"ALLOW"},"source":{"zoneId":"x"},"destination":{"zoneId":"` + z + `"}}`,
		"bad dest zone":   `{"id":"` + z + `","name":"p","action":{"type":"ALLOW"},"source":{"zoneId":"` + z + `"},"destination":{"zoneId":"x"}}`,
		"no filter type":  ok(`,"trafficFilter":{}`),
		"bad port list":   ok(`,"trafficFilter":{"type":"PORT","portFilter":{"type":"TRAFFIC_MATCHING_LIST","trafficMatchingListId":"x"}}`),
		"bad ip list":     ok(`,"trafficFilter":{"type":"IP_ADDRESS","ipAddressFilter":{"type":"TRAFFIC_MATCHING_LIST","trafficMatchingListId":"x"}}`),
		"bad network ids": ok(`,"trafficFilter":{"type":"NETWORK","networkFilter":{"networkIds":["x"]}}`),
		"bad vpn ids":     ok(`,"trafficFilter":{"type":"VPN_SERVER","vpnServerFilter":{"vpnServerIds":["x"]}}`),
		"bad mac":         ok(`,"trafficFilter":{"type":"NETWORK","macAddressFilter":"x"}`),
		"bad mac shape":   ok(`,"trafficFilter":{"type":"MAC_ADDRESS","macAddressFilter":[1]}`),
		"bad tunnel":      ok(`,"trafficFilter":{"type":"SITE_TO_SITE_VPN_TUNNEL","siteToSiteVpnTunnelFilter":{"siteToSiteVpnTunnelId":"x"}}`),
	} {
		t.Run("policy "+name, func(t *testing.T) { wantInvalidItem(t, policies, item, listPolicies) })
	}
	t.Run("policy source filter", func(t *testing.T) {
		item := `{"id":"` + z + `","name":"p","action":{"type":"ALLOW"},"source":{"zoneId":"` + z + `","trafficFilter":{}},"destination":{"zoneId":"` + z + `"}}`
		wantInvalidItem(t, policies, item, listPolicies)
	})

	orderPath := fakeunifi.SitePath("firewall", "policies", "ordering")
	getOrder := func(c *Client) error {
		_, err := c.GetFirewallPolicyOrder(context.Background(), z, z)
		return err
	}
	wantInvalid(t, orderPath, `{"orderedFirewallPolicyIds":{"beforeSystemDefined":["x"],"afterSystemDefined":[]}}`, getOrder)
	wantInvalid(t, orderPath, `{"orderedFirewallPolicyIds":{"beforeSystemDefined":[],"afterSystemDefined":["x"]}}`, getOrder)
}
