package tools

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bmoller/unifi-mcp/internal/unifi"
)

type listClientsArgs struct {
	PageArgs
	Type string `json:"type,omitempty" jsonschema:"Return only clients of this type."`
	LookupArgs
}

type clientIDArgs struct {
	ClientID string `json:"client_id" jsonschema:"Client ID (UUID) from list_clients."`
}

func clientKeys(c unifi.ConnectedClient) (name, mac, ip string) {
	return c.Name, c.MACAddress, c.IPAddress
}

func registerClients(s *mcp.Server, d *Deps) {
	listSchema := inputSchema[listClientsArgs]()
	listSchema.Properties["type"].Enum = enumValues(unifi.ClientTypes)
	addTool(s, "list_clients",
		"List active clients (WIRED, WIRELESS, VPN, TELEPORT) with name, IP address, connection "+
			"time, and access type; WIRED and WIRELESS clients also have MAC address and uplink device "+
			"ID. Paged with offset and limit. Optional type filter. Optional lookup by mac, ip, or name "+
			"(at most one); a lookup reads up to 1000 clients and sets truncated when more exist. "+
			"Does not change the network.",
		listSchema,
		func(ctx context.Context, in listClientsArgs) (unifi.Page[unifi.ConnectedClient], error) {
			o, err := in.options()
			if err != nil {
				return unifi.Page[unifi.ConnectedClient]{}, err
			}
			l, err := in.parse()
			if err != nil {
				return unifi.Page[unifi.ConnectedClient]{}, err
			}
			if err := requireEnum("type", in.Type, unifi.ClientTypes...); err != nil {
				return unifi.Page[unifi.ConnectedClient]{}, err
			}
			if in.Type != "" {
				o.Filter = unifi.FilterEq("type", in.Type)
			}
			return listWithLookup(o, l,
				func(o unifi.ListOptions) (unifi.Page[unifi.ConnectedClient], error) {
					return d.Client.ListClients(ctx, o)
				},
				func(f string) ([]unifi.ConnectedClient, bool, error) { return d.Client.ScanClients(ctx, f) },
				clientKeys)
		})

	addTool(s, "get_client",
		"Get one active client by ID with the same fields as list_clients. Does not change the network.",
		inputSchema[clientIDArgs](),
		func(ctx context.Context, in clientIDArgs) (unifi.ConnectedClient, error) {
			if err := requireUUID("client_id", in.ClientID); err != nil {
				return unifi.ConnectedClient{}, err
			}
			return d.Client.GetClient(ctx, in.ClientID)
		})
}
