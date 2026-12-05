package tools

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bmoller/unifi-mcp/internal/unifi"
)

type listPoliciesArgs struct {
	PageArgs
	SourceZoneID      string `json:"source_zone_id,omitempty" jsonschema:"Return only policies from this firewall zone ID (UUID)."`
	DestinationZoneID string `json:"destination_zone_id,omitempty" jsonschema:"Return only policies to this firewall zone ID (UUID)."`
}

type policyOrderArgs struct {
	SourceZoneID      string `json:"source_zone_id" jsonschema:"Source firewall zone ID (UUID) from list_firewall_zones."`
	DestinationZoneID string `json:"destination_zone_id" jsonschema:"Destination firewall zone ID (UUID) from list_firewall_zones."`
}

func registerFirewall(s *mcp.Server, d *Deps) {
	addListTool(s, "list_firewall_zones",
		"List firewall zones with name, member network IDs, and origin."+pagingNote,
		d.Client.ListFirewallZones)

	addTool(s, "list_firewall_policies",
		"List firewall policies with name, description, enabled flag, index, action, source and "+
			"destination zone IDs and traffic filters, IP version, connection states, IPsec filter, "+
			"logging flag, and origin. Optional filters by source_zone_id and destination_zone_id."+pagingNote,
		inputSchema[listPoliciesArgs](),
		func(ctx context.Context, in listPoliciesArgs) (unifi.Page[unifi.FirewallPolicy], error) {
			o, err := in.options()
			if err != nil {
				return unifi.Page[unifi.FirewallPolicy]{}, err
			}
			var src, dst string
			if in.SourceZoneID != "" {
				if err := requireUUID("source_zone_id", in.SourceZoneID); err != nil {
					return unifi.Page[unifi.FirewallPolicy]{}, err
				}
				src = unifi.FilterUUIDEq("source.zoneId", in.SourceZoneID)
			}
			if in.DestinationZoneID != "" {
				if err := requireUUID("destination_zone_id", in.DestinationZoneID); err != nil {
					return unifi.Page[unifi.FirewallPolicy]{}, err
				}
				dst = unifi.FilterUUIDEq("destination.zoneId", in.DestinationZoneID)
			}
			o.Filter = unifi.FilterAnd(src, dst)
			return d.Client.ListFirewallPolicies(ctx, o)
		})

	addTool(s, "get_firewall_policy_order",
		"Get the evaluation order of user-defined firewall policies from one zone to another: "+
			"policy IDs evaluated before and after the system-defined policies. Does not change the network.",
		inputSchema[policyOrderArgs](),
		func(ctx context.Context, in policyOrderArgs) (unifi.FirewallPolicyOrder, error) {
			if err := requireUUID("source_zone_id", in.SourceZoneID); err != nil {
				return unifi.FirewallPolicyOrder{}, err
			}
			if err := requireUUID("destination_zone_id", in.DestinationZoneID); err != nil {
				return unifi.FirewallPolicyOrder{}, err
			}
			return d.Client.GetFirewallPolicyOrder(ctx, in.SourceZoneID, in.DestinationZoneID)
		})
}
