package tools

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bmoller/unifi-mcp/internal/unifi"
)

func registerACL(s *mcp.Server, d *Deps) {
	addListTool(s, "list_acl_rules",
		"List switch ACL rules with type (IPV4 or MAC), name, description, enabled flag, action "+
			"(ALLOW or BLOCK), index, source and destination filters, protocols (IPV4 rules; absent means all), "+
			"network ID (MAC rules), enforcing device IDs, and origin."+pagingNote,
		d.Client.ListACLRules)

	addTool(s, "get_acl_rule_order",
		"Get the evaluation order of ACL rules as a list of rule IDs. Does not change the network.",
		nil,
		func(ctx context.Context, _ struct{}) (unifi.ACLOrder, error) {
			return d.Client.GetACLRuleOrder(ctx)
		})
}
