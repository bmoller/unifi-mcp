package tools

import (
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func registerVPN(s *mcp.Server, d *Deps) {
	addListTool(s, "list_vpn_servers",
		"List VPN servers with type, name, enabled flag, and origin. No keys are returned."+pagingNote,
		d.Client.ListVPNServers)
	addListTool(s, "list_site_to_site_vpn_tunnels",
		"List site-to-site VPN tunnels with type, name, and origin. No keys are returned."+pagingNote,
		d.Client.ListVPNTunnels)
}
