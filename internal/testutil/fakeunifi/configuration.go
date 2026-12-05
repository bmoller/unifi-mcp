package fakeunifi

import (
	"fmt"
	"net/http"
	"regexp"
)

var uuidSyntax = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// Fixture IDs of the configuration fixtures.
const (
	DefaultNetworkID   = "10000000-0000-4000-8000-000000000001"
	IoTNetworkID       = "10000000-0000-4000-8000-000000000002"
	SwitchNetworkID    = "10000000-0000-4000-8000-000000000003"
	UnmanagedNetworkID = "10000000-0000-4000-8000-000000000004"
	InternalZoneID     = "30000000-0000-4000-8000-000000000001"
	IoTZoneID          = "30000000-0000-4000-8000-000000000002"
	ExternalZoneID     = "30000000-0000-4000-8000-000000000003"
	RadiusProfileID    = "80000000-0000-4000-8000-000000000001"
)

// WifiID returns the ID of Wi-Fi broadcast fixture n (1 to 7, one for each security type in
// contract order).
func WifiID(n int) string {
	return fmt.Sprintf("20000000-0000-4000-8000-%012d", n)
}

// InstallConfiguration registers the network, Wi-Fi, firewall, ACL, DNS, and VPN fixtures.
func (s *Server) InstallConfiguration() {
	s.List(SitePath("networks"), "networks.json")
	s.Details("networks", "network-details.json")
	s.List(SitePath("wifi", "broadcasts"), "wifi-broadcasts.json")
	s.Details("wifi/broadcasts", "wifi-broadcast-details.json")
	s.List(SitePath("firewall", "zones"), "firewall-zones.json")
	s.List(SitePath("firewall", "policies"), "firewall-policies.json")
	order := Load(s.t, "firewall-policy-order.json")
	s.Handle(SitePath("firewall", "policies", "ordering"), func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if !uuidSyntax.MatchString(q.Get("sourceFirewallZoneId")) || !uuidSyntax.MatchString(q.Get("destinationFirewallZoneId")) {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write(ErrorBody(http.StatusBadRequest, "api.request.invalid-parameter", r.URL.Path))
			return
		}
		_, _ = w.Write(order)
	})
	s.List(SitePath("acl-rules"), "acl-rules.json")
	s.Fixture(SitePath("acl-rules", "ordering"), "acl-order.json")
	s.List(SitePath("dns", "policies"), "dns-policies.json")
	s.List(SitePath("vpn", "servers"), "vpn-servers.json")
	s.List(SitePath("vpn", "site-to-site-tunnels"), "vpn-tunnels.json")
}
