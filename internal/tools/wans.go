package tools

import (
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func registerWANs(s *mcp.Server, d *Deps) {
	addListTool(s, "list_wans", "List WAN interfaces with ID and name."+pagingNote, d.Client.ListWANs)
}
