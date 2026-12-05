package unifi

import (
	"context"
	"net/http"
	"testing"

	"github.com/bmoller/unifi-mcp/internal/testutil/fakeunifi"
)

func TestNetworks(t *testing.T) {
	c := newConfigurationClient(t)
	p, err := c.ListNetworks(context.Background(), page)
	if err != nil || p.TotalCount != 4 {
		t.Fatalf("page %+v, err %v", p, err)
	}
	noCanary(t, p)
	d, err := c.GetNetwork(context.Background(), fakeunifi.DefaultNetworkID)
	if err != nil || d.Subnet != "192.168.1.0/24" {
		t.Fatalf("detail %+v, err %v", d, err)
	}
	noCanary(t, d)
}

func TestNetworkValidation(t *testing.T) {
	path := fakeunifi.SitePath("networks", fakeunifi.DefaultNetworkID)
	get := func(c *Client) error {
		_, err := c.GetNetwork(context.Background(), fakeunifi.DefaultNetworkID)
		return err
	}
	head := `"id":"` + fakeunifi.DefaultNetworkID + `","name":"n","management":"GATEWAY","enabled":true,"default":false,"metadata":{"origin":"USER_DEFINED"}`
	for name, body := range map[string]string{
		"bad id":         `{"id":"x","name":"n","management":"GATEWAY","vlanId":1}`,
		"no name":        `{"id":"` + fakeunifi.DefaultNetworkID + `","management":"GATEWAY","vlanId":1}`,
		"no management":  `{"id":"` + fakeunifi.DefaultNetworkID + `","name":"n","vlanId":1}`,
		"vlan 0":         `{` + head + `,"vlanId":0}`,
		"vlan 4095":      `{` + head + `,"vlanId":4095}`,
		"bad zone":       `{` + head + `,"vlanId":1,"zoneId":"zone"}`,
		"bad host":       `{` + head + `,"vlanId":1,"ipv4Configuration":{"hostIpAddress":"x","prefixLength":24}}`,
		"bad prefix":     `{` + head + `,"vlanId":1,"ipv4Configuration":{"hostIpAddress":"10.0.0.1","prefixLength":33}}`,
		"bad range":      `{` + head + `,"vlanId":1,"ipv4Configuration":{"hostIpAddress":"10.0.0.1","prefixLength":24,"dhcpConfiguration":{"mode":"SERVER","ipAddressRange":{"start":"x","stop":"10.0.0.9"}}}}`,
		"bad range stop": `{` + head + `,"vlanId":1,"ipv4Configuration":{"hostIpAddress":"10.0.0.1","prefixLength":24,"dhcpConfiguration":{"mode":"SERVER","ipAddressRange":{"start":"10.0.0.2","stop":"x"}}}}`,
		"bad dns":        `{` + head + `,"vlanId":1,"ipv4Configuration":{"hostIpAddress":"10.0.0.1","prefixLength":24,"dhcpConfiguration":{"mode":"SERVER","dnsServerIpAddressesOverride":["dns"]}}}`,
	} {
		t.Run(name, func(t *testing.T) { wantInvalid(t, path, body, get) })
	}
}

func TestNetworkDHCPRelay(t *testing.T) {
	id := fakeunifi.DefaultNetworkID
	path := fakeunifi.SitePath("networks", id)
	head := `{"id":"` + id + `","name":"n","management":"GATEWAY","enabled":true,"default":false,"vlanId":10,"metadata":{"origin":"USER_DEFINED"},"ipv4Configuration":{"hostIpAddress":"10.0.0.1","prefixLength":24,"dhcpConfiguration":`
	c, s := newTestClient(t)
	s.JSON(path, http.StatusOK, []byte(head+`{"mode":"RELAY","dhcpServerIpAddresses":["10.0.9.1","10.0.9.2"]}}}`))
	d, err := c.GetNetwork(context.Background(), id)
	if err != nil || d.DHCP == nil || d.DHCP.Mode != "RELAY" || len(d.DHCP.RelayServers) != 2 {
		t.Fatalf("detail %+v, err %v", d, err)
	}

	c, s = newTestClient(t)
	s.JSON(path, http.StatusOK, []byte(head+`{"mode":"SERVER","dhcpServerIpAddresses":["10.0.9.1"]}}}`))
	d, err = c.GetNetwork(context.Background(), id)
	if err != nil || d.DHCP == nil || d.DHCP.RelayServers != nil {
		t.Fatalf("server mode shows relay servers: %+v, err %v", d, err)
	}

	wantInvalid(t, path, head+`{"mode":"RELAY","dhcpServerIpAddresses":["relay"]}}}`,
		func(c *Client) error { _, err := c.GetNetwork(context.Background(), id); return err })
}
