package tools

import (
	"log/slog"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bmoller/unifi-mcp/internal/unifi"
)

// Deps are the values that tools need.
type Deps struct {
	Client   *unifi.Client
	SiteName string
	Logger   *slog.Logger
}

// NewServer returns an MCP server named unifi-mcp that offers only read-only tools.
func NewServer(d Deps, version string) *mcp.Server {
	if d.Logger == nil {
		d.Logger = slog.New(slog.DiscardHandler)
	}
	s := mcp.NewServer(&mcp.Implementation{Name: "unifi-mcp", Version: version}, &mcp.ServerOptions{
		Logger:       d.Logger,
		Instructions: "Read-only access to a UniFi Network controller. No tool changes the network.",
		Capabilities: &mcp.ServerCapabilities{Tools: &mcp.ToolCapabilities{}},
	})
	s.AddReceivingMiddleware(validationErrors)
	registerAll(s, &d)
	return s
}

func registerAll(s *mcp.Server, d *Deps) {
	registerSummary(s, d)
	registerDevices(s, d)
	registerClients(s, d)
	registerNetworks(s, d)
	registerWifi(s, d)
	registerFirewall(s, d)
	registerACL(s, d)
	registerDNS(s, d)
	registerVPN(s, d)
	registerWANs(s, d)
	registerStatistics(s, d)
}
