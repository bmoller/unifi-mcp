package tools

import (
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func registerDNS(s *mcp.Server, d *Deps) {
	addListTool(s, "list_dns_policies",
		"List DNS policies (local records and forwarded domains) with type, enabled flag, domain, "+
			"origin, and the value fields of the type: address, target, mail server, text, SRV "+
			"fields, forward server, and TTL."+pagingNote,
		d.Client.ListDNSPolicies)
}
