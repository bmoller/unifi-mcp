package unifi

import (
	"context"
	"testing"

	"github.com/bmoller/unifi-mcp/internal/testutil/fakeunifi"
)

func TestACL(t *testing.T) {
	c := newConfigurationClient(t)
	p, err := c.ListACLRules(context.Background(), page)
	if err != nil || p.TotalCount != 3 {
		t.Fatalf("rules %+v, err %v", p, err)
	}
	o, err := c.GetACLRuleOrder(context.Background())
	if err != nil || len(o.OrderedACLRuleIDs) != 3 {
		t.Fatalf("order %+v, err %v", o, err)
	}
	noCanary(t, []any{p, o})
}

func TestACLValidation(t *testing.T) {
	path := fakeunifi.SitePath("acl-rules")
	list := func(c *Client) error { _, err := c.ListACLRules(context.Background(), page); return err }
	id := fakeunifi.SwitchNetworkID
	rule := func(extra string) string {
		return `{"type":"IPV4","id":"` + id + `","name":"r","action":"ALLOW","index":0` + extra + `}`
	}
	for name, item := range map[string]string{
		"bad id":         `{"type":"IPV4","id":"x","name":"r","action":"ALLOW"}`,
		"no type":        `{"id":"` + id + `","name":"r","action":"ALLOW"}`,
		"no name":        `{"type":"IPV4","id":"` + id + `","action":"ALLOW"}`,
		"no action":      `{"type":"IPV4","id":"` + id + `","name":"r"}`,
		"no filter type": rule(`,"sourceFilter":{}`),
		"bad dest type":  rule(`,"destinationFilter":{}`),
		"bad network":    rule(`,"sourceFilter":{"type":"NETWORKS","networkIds":["x"]}`),
		"bad port":       rule(`,"sourceFilter":{"type":"PORTS","portFilter":[0]}`),
		"bad mac":        rule(`,"sourceFilter":{"type":"MAC_ADDRESSES","macAddresses":["x"]}`),
		"bad device":     rule(`,"enforcingDeviceFilter":{"type":"DEVICES","deviceIds":["x"]}`),
	} {
		t.Run(name, func(t *testing.T) { wantInvalidItem(t, path, item, list) })
	}
	wantInvalid(t, fakeunifi.SitePath("acl-rules", "ordering"), `{"orderedAclRuleIds":["x"]}`,
		func(c *Client) error { _, err := c.GetACLRuleOrder(context.Background()); return err })

	c, s := newTestClient(t)
	s.Fixture(fakeunifi.SitePath("acl-rules", "ordering"), "info.json")
	o, err := c.GetACLRuleOrder(context.Background())
	if err != nil || o.OrderedACLRuleIDs == nil {
		t.Fatalf("empty order %+v, err %v", o, err)
	}
}
