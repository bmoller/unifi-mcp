package fakeunifi

import (
	"encoding/json"
	"net/http"
)

// Fixture IDs used in tests.
const (
	GatewayID     = "d0000000-0000-4000-8000-000000000001"
	SwitchID      = "d0000000-0000-4000-8000-000000000002"
	AccessPointID = "d0000000-0000-4000-8000-000000000003"
	WiredClientID = "c0000000-0000-4000-8000-000000000001"
	VPNClientID   = "c0000000-0000-4000-8000-000000000004"
	MissingID     = "00000000-0000-4000-8000-0000000000ff"
)

// SitePath returns the API path of a site resource, for example SitePath("devices").
func SitePath(parts ...string) string {
	p := "/v1/sites/" + SiteID
	for _, s := range parts {
		p += "/" + s
	}
	return p
}

// Items returns the items of a fixture that holds a JSON array.
func (s *Server) Items(name string) []json.RawMessage {
	var items []json.RawMessage
	if err := json.Unmarshal(Load(s.t, name), &items); err != nil {
		s.t.Fatalf("fixture %s: %v", name, err)
	}
	return items
}

// Details registers GET collection/{id} for each item of the fixture, keyed by its id field.
func (s *Server) Details(collection, name string) {
	for _, raw := range s.Items(name) {
		var head struct {
			ID string `json:"id"`
		}
		if err := json.Unmarshal(raw, &head); err != nil {
			s.t.Fatalf("fixture %s: %v", name, err)
		}
		s.JSON(SitePath(collection, head.ID), http.StatusOK, raw)
	}
}

// InstallInventory registers the device, client, and WAN fixtures.
func (s *Server) InstallInventory() {
	s.List(SitePath("devices"), "devices.json")
	s.Details("devices", "device-details.json")
	s.List(SitePath("clients"), "clients.json")
	s.Details("clients", "clients.json")
	s.List(SitePath("wans"), "wans.json")
}

// SparseDeviceID is a device that has statistics with no values.
const SparseDeviceID = "d0000000-0000-4000-8000-000000000004"

// InstallStatistics registers the latest-statistics fixture of each device.
func (s *Server) InstallStatistics() {
	var stats map[string]json.RawMessage
	if err := json.Unmarshal(Load(s.t, "statistics.json"), &stats); err != nil {
		s.t.Fatalf("fixture statistics.json: %v", err)
	}
	for id, body := range stats {
		s.JSON(SitePath("devices", id, "statistics", "latest"), http.StatusOK, body)
	}
}
