package tools

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bmoller/unifi-mcp/internal/unifi"
)

type networkIDArgs struct {
	NetworkID string `json:"network_id" jsonschema:"Network ID (UUID) from list_networks."`
}

func registerNetworks(s *mcp.Server, d *Deps) {
	addListTool(s, "list_networks",
		"List networks (VLANs) with name, management type (GATEWAY, SWITCH, UNMANAGED), VLAN ID, "+
			"enabled and default flags, and origin."+pagingNote,
		d.Client.ListNetworks)

	addTool(s, "get_network",
		"Get one network by ID with the list fields plus firewall zone ID, isolation and internet "+
			"access flags, gateway IP address, subnet, and IPv4 DHCP settings (mode SERVER with range, "+
			"lease time, DNS servers, and domain name; or mode RELAY with relay server addresses). subnet is derived by this "+
			"server from the gateway IP address and prefix length. Does not change the network.",
		inputSchema[networkIDArgs](),
		func(ctx context.Context, in networkIDArgs) (unifi.NetworkDetail, error) {
			if err := requireUUID("network_id", in.NetworkID); err != nil {
				return unifi.NetworkDetail{}, err
			}
			return d.Client.GetNetwork(ctx, in.NetworkID)
		})
}
