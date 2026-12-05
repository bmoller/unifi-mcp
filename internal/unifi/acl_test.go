package unifi

import (
	"context"
	"encoding/json"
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

func TestACLProtocolsAndNetwork(t *testing.T) {
	c, s := newTestClient(t)
	ip := `{"type":"IPV4","id":"` + fakeunifi.SwitchNetworkID + `","name":"ip","action":"ALLOW","index":0,"protocolFilter":["TCP","UDP"],"metadata":{"origin":"USER_DEFINED"}}`
	mac := `{"type":"MAC","id":"` + fakeunifi.DefaultNetworkID + `","name":"mac","action":"BLOCK","index":1,"networkIdFilter":"` + fakeunifi.SwitchNetworkID + `","metadata":{"origin":"USER_DEFINED"}}`
	s.ListItems(fakeunifi.SitePath("acl-rules"), []json.RawMessage{json.RawMessage(ip), json.RawMessage(mac)})
	p, err := c.ListACLRules(context.Background(), page)
	if err != nil || len(p.Data) != 2 {
		t.Fatalf("page %+v, err %v", p, err)
	}
	if got := p.Data[0]; len(got.Protocols) != 2 || got.Protocols[0] != "TCP" || got.NetworkID != "" {
		t.Fatalf("IPV4 rule %+v", got)
	}
	if got := p.Data[1]; got.Protocols != nil || got.NetworkID != fakeunifi.SwitchNetworkID {
		t.Fatalf("MAC rule %+v", got)
	}
	wantInvalidItem(t, fakeunifi.SitePath("acl-rules"),
		`{"type":"MAC","id":"`+fakeunifi.DefaultNetworkID+`","name":"m","action":"BLOCK","networkIdFilter":"x"}`,
		func(c *Client) error { _, err := c.ListACLRules(context.Background(), page); return err })
}
