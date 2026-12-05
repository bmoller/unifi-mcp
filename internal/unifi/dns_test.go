package unifi

import (
	"context"
	"testing"

	"github.com/bmoller/unifi-mcp/internal/testutil/fakeunifi"
)

func TestDNSPolicies(t *testing.T) {
	c := newConfigurationClient(t)
	p, err := c.ListDNSPolicies(context.Background(), page)
	if err != nil || p.TotalCount != 7 || p.Data[0].Origin != "USER_DEFINED" {
		t.Fatalf("page %+v, err %v", p, err)
	}
	noCanary(t, p)
	path := fakeunifi.SitePath("dns", "policies")
	list := func(c *Client) error { _, err := c.ListDNSPolicies(context.Background(), page); return err }
	id := fakeunifi.DefaultNetworkID
	for name, item := range map[string]string{
		"bad id":   `{"type":"A_RECORD","id":"x"}`,
		"no type":  `{"id":"` + id + `"}`,
		"bad ipv4": `{"type":"A_RECORD","id":"` + id + `","ipv4Address":"x"}`,
		"bad ipv6": `{"type":"AAAA_RECORD","id":"` + id + `","ipv6Address":"x"}`,
		"bad fwd":  `{"type":"FORWARD_DOMAIN","id":"` + id + `","ipAddress":"x"}`,
	} {
		t.Run(name, func(t *testing.T) { wantInvalidItem(t, path, item, list) })
	}
}
