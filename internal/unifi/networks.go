package unifi

import (
	"context"
	"fmt"
	"net/netip"
)

// entityMetadata is the metadata object that most configuration entities have.
type entityMetadata struct {
	Origin string `json:"origin"`
}

func (m entityMetadata) check(w *enumWarner, field string) {
	w.check(field, m.Origin, "USER_DEFINED", "SYSTEM_DEFINED", "DERIVED", "ORCHESTRATED")
}

// Network is one network from the network list (data-model.md § 2.6, overview fields).
type Network struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Management string `json:"management"`
	Enabled    bool   `json:"enabled"`
	Default    bool   `json:"default"`
	VLANID     int    `json:"vlanId"`
	Origin     string `json:"origin,omitempty"`
}

type networkWire struct {
	ID         string         `json:"id"`
	Name       string         `json:"name"`
	Management string         `json:"management"`
	Enabled    bool           `json:"enabled"`
	Default    bool           `json:"default"`
	VLANID     int            `json:"vlanId"`
	Metadata   entityMetadata `json:"metadata"`

	ZoneID                string `json:"zoneId"`
	IsolationEnabled      *bool  `json:"isolationEnabled"`
	InternetAccessEnabled *bool  `json:"internetAccessEnabled"`
	IPv4                  *struct {
		HostIPAddress string `json:"hostIpAddress"`
		PrefixLength  int    `json:"prefixLength"`
		DHCP          *struct {
			Mode           string `json:"mode"`
			IPAddressRange *struct {
				Start string `json:"start"`
				Stop  string `json:"stop"`
			} `json:"ipAddressRange"`
			LeaseTimeSeconds *int     `json:"leaseTimeSeconds"`
			DNSServers       []string `json:"dnsServerIpAddressesOverride"`
			DomainName       string   `json:"domainName"`
			RelayServers     []string `json:"dhcpServerIpAddresses"`
		} `json:"dhcpConfiguration"`
	} `json:"ipv4Configuration"`
}

func (n *networkWire) validate(w *enumWarner) error {
	if err := validateUUID("id", n.ID); err != nil {
		return err
	}
	if err := validateRequired("name", n.Name); err != nil {
		return err
	}
	if err := validateRequired("management", n.Management); err != nil {
		return err
	}
	w.check("network.management", n.Management, "GATEWAY", "SWITCH", "UNMANAGED")
	if n.VLANID < 1 || n.VLANID > 4094 {
		return fmt.Errorf("vlanId %d is out of range", n.VLANID)
	}
	n.Metadata.check(w, "network.metadata.origin")
	if err := validateOptionalUUID("zoneId", n.ZoneID); err != nil {
		return err
	}
	if n.IPv4 == nil {
		return nil
	}
	if err := validateIP("ipv4Configuration.hostIpAddress", n.IPv4.HostIPAddress, true); err != nil {
		return err
	}
	if n.IPv4.PrefixLength < 0 || n.IPv4.PrefixLength > 32 {
		return fmt.Errorf("ipv4Configuration.prefixLength %d is out of range", n.IPv4.PrefixLength)
	}
	d := n.IPv4.DHCP
	if d == nil {
		return nil
	}
	w.check("network.dhcp.mode", d.Mode, "SERVER", "RELAY")
	if d.IPAddressRange != nil {
		if err := validateIP("dhcp.ipAddressRange.start", d.IPAddressRange.Start, true); err != nil {
			return err
		}
		if err := validateIP("dhcp.ipAddressRange.stop", d.IPAddressRange.Stop, true); err != nil {
			return err
		}
	}
	for _, s := range d.DNSServers {
		if err := validateIP("dhcp.dnsServerIpAddressesOverride", s, true); err != nil {
			return err
		}
	}
	for _, s := range d.RelayServers {
		if err := validateIP("dhcp.dhcpServerIpAddresses", s, true); err != nil {
			return err
		}
	}
	return nil
}

func (n networkWire) overview() Network {
	return Network{
		ID: n.ID, Name: n.Name, Management: n.Management, Enabled: n.Enabled, Default: n.Default,
		VLANID: n.VLANID, Origin: n.Metadata.Origin,
	}
}

// DHCP is the IPv4 DHCP configuration of a network. The range, lease time, DNS servers, and
// domain name apply only to mode SERVER. RelayServers applies only to mode RELAY.
type DHCP struct {
	Mode             string   `json:"mode"`
	RangeStart       string   `json:"rangeStart,omitempty"`
	RangeStop        string   `json:"rangeStop,omitempty"`
	LeaseTimeSeconds *int     `json:"leaseTimeSeconds,omitempty"`
	DNSServers       []string `json:"dnsServers,omitempty"`
	DomainName       string   `json:"domainName,omitempty"`
	RelayServers     []string `json:"relayServers,omitempty"`
}

// NetworkDetail is one network with detail fields (data-model.md § 2.6).
type NetworkDetail struct {
	Network
	ZoneID                string `json:"zoneId,omitempty"`
	IsolationEnabled      *bool  `json:"isolationEnabled,omitempty"`
	InternetAccessEnabled *bool  `json:"internetAccessEnabled,omitempty"`
	GatewayIPAddress      string `json:"gatewayIpAddress,omitempty"`
	Subnet                string `json:"subnet,omitempty"`
	DHCP                  *DHCP  `json:"dhcp,omitempty"`
}

func (n networkWire) detail() NetworkDetail {
	out := NetworkDetail{Network: n.overview()}
	if n.Management == "GATEWAY" {
		out.ZoneID = n.ZoneID
		out.IsolationEnabled, out.InternetAccessEnabled = n.IsolationEnabled, n.InternetAccessEnabled
	}
	if n.IPv4 == nil {
		return out
	}
	out.GatewayIPAddress = n.IPv4.HostIPAddress
	if a, err := netip.ParseAddr(n.IPv4.HostIPAddress); err == nil {
		if p, err := a.Prefix(n.IPv4.PrefixLength); err == nil {
			out.Subnet = p.String()
		}
	}
	if d := n.IPv4.DHCP; d != nil {
		out.DHCP = &DHCP{Mode: d.Mode}
		if d.Mode == "SERVER" {
			if d.IPAddressRange != nil {
				out.DHCP.RangeStart, out.DHCP.RangeStop = d.IPAddressRange.Start, d.IPAddressRange.Stop
			}
			out.DHCP.LeaseTimeSeconds = d.LeaseTimeSeconds
			out.DHCP.DNSServers = d.DNSServers
			out.DHCP.DomainName = d.DomainName
		}
		if d.Mode == "RELAY" {
			out.DHCP.RelayServers = d.RelayServers
		}
	}
	return out
}

// ListNetworks returns one page of networks.
func (c *Client) ListNetworks(ctx context.Context, o ListOptions) (Page[Network], error) {
	return listPage[networkWire](ctx, c, c.sitePath("networks"), o, networkWire.overview)
}

// GetNetwork returns one network with detail fields.
func (c *Client) GetNetwork(ctx context.Context, id string) (NetworkDetail, error) {
	var n networkWire
	if err := c.get(ctx, c.sitePath("networks", id), nil, &n, false); err != nil {
		return NetworkDetail{}, err
	}
	return n.detail(), nil
}
