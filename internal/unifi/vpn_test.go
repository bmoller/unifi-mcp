package unifi

import (
	"context"
	"testing"

	"github.com/bmoller/unifi-mcp/internal/testutil/fakeunifi"
)

func TestVPN(t *testing.T) {
	c := newConfigurationClient(t)
	s, err := c.ListVPNServers(context.Background(), page)
	if err != nil || s.TotalCount != 2 {
		t.Fatalf("servers %+v, err %v", s, err)
	}
	tun, err := c.ListVPNTunnels(context.Background(), page)
	if err != nil || tun.TotalCount != 2 {
		t.Fatalf("tunnels %+v, err %v", tun, err)
	}
	noCanary(t, []any{s, tun})

	id := fakeunifi.DefaultNetworkID
	servers := func(c *Client) error { _, err := c.ListVPNServers(context.Background(), page); return err }
	tunnels := func(c *Client) error { _, err := c.ListVPNTunnels(context.Background(), page); return err }
	for name, item := range map[string]string{
		"bad id":  `{"type":"WIREGUARD","id":"x","name":"v"}`,
		"no type": `{"id":"` + id + `","name":"v"}`,
		"no name": `{"type":"WIREGUARD","id":"` + id + `"}`,
	} {
		t.Run("server "+name, func(t *testing.T) { wantInvalidItem(t, fakeunifi.SitePath("vpn", "servers"), item, servers) })
		t.Run("tunnel "+name, func(t *testing.T) {
			wantInvalidItem(t, fakeunifi.SitePath("vpn", "site-to-site-tunnels"), item, tunnels)
		})
	}
}
