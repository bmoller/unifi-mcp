package unifi

import "context"

// The overview objects of VPN servers and tunnels contain no keys. This program does not call the
// detail endpoints.

// VPNServer is one VPN server (data-model.md § 2.11).
type VPNServer struct {
	ID      string `json:"id"`
	Type    string `json:"type"`
	Name    string `json:"name"`
	Enabled bool   `json:"enabled"`
	Origin  string `json:"origin,omitempty"`
}

type vpnServerWire struct {
	ID       string         `json:"id"`
	Type     string         `json:"type"`
	Name     string         `json:"name"`
	Enabled  bool           `json:"enabled"`
	Metadata entityMetadata `json:"metadata"`
}

func (s *vpnServerWire) validate(w *enumWarner) error {
	if err := validateUUID("id", s.ID); err != nil {
		return err
	}
	if err := validateRequired("type", s.Type); err != nil {
		return err
	}
	w.check("vpnServer.type", s.Type, "OPENVPN", "WIREGUARD", "L2TP", "PPTP", "UID")
	s.Metadata.check(w, "vpnServer.metadata.origin")
	return validateRequired("name", s.Name)
}

func (s vpnServerWire) server() VPNServer {
	return VPNServer{ID: s.ID, Type: s.Type, Name: s.Name, Enabled: s.Enabled, Origin: s.Metadata.Origin}
}

// VPNTunnel is one site-to-site VPN tunnel (data-model.md § 2.11).
type VPNTunnel struct {
	ID     string `json:"id"`
	Type   string `json:"type"`
	Name   string `json:"name"`
	Origin string `json:"origin,omitempty"`
}

type vpnTunnelWire struct {
	ID       string         `json:"id"`
	Type     string         `json:"type"`
	Name     string         `json:"name"`
	Metadata entityMetadata `json:"metadata"`
}

func (t *vpnTunnelWire) validate(w *enumWarner) error {
	if err := validateUUID("id", t.ID); err != nil {
		return err
	}
	if err := validateRequired("type", t.Type); err != nil {
		return err
	}
	w.check("vpnTunnel.type", t.Type, "OPENVPN", "IPSEC", "WIREGUARD")
	t.Metadata.check(w, "vpnTunnel.metadata.origin")
	return validateRequired("name", t.Name)
}

func (t vpnTunnelWire) tunnel() VPNTunnel {
	return VPNTunnel{ID: t.ID, Type: t.Type, Name: t.Name, Origin: t.Metadata.Origin}
}

// ListVPNServers returns one page of VPN servers.
func (c *Client) ListVPNServers(ctx context.Context, o ListOptions) (Page[VPNServer], error) {
	return listPage[vpnServerWire](ctx, c, c.sitePath("vpn", "servers"), o, vpnServerWire.server)
}

// ListVPNTunnels returns one page of site-to-site VPN tunnels.
func (c *Client) ListVPNTunnels(ctx context.Context, o ListOptions) (Page[VPNTunnel], error) {
	return listPage[vpnTunnelWire](ctx, c, c.sitePath("vpn", "site-to-site-tunnels"), o, vpnTunnelWire.tunnel)
}
