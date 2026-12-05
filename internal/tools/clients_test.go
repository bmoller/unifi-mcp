package tools

import (
	"fmt"
	"testing"

	"github.com/bmoller/unifi-mcp/internal/testutil/fakeunifi"
	"github.com/bmoller/unifi-mcp/internal/unifi"
)

func init() {
	toolCases = append(toolCases,
		toolCase{"list_clients", nil},
		toolCase{"list_clients", map[string]any{"mac": "aa:bb:cc:00:11:22"}},
		toolCase{"get_client", map[string]any{"client_id": fakeunifi.WiredClientID}},
		toolCase{"get_client", map[string]any{"client_id": fakeunifi.VPNClientID}},
	)
}

func clientNames(p unifi.Page[unifi.ConnectedClient]) []string {
	var names []string
	for _, c := range p.Data {
		names = append(names, c.Name)
	}
	return names
}

func TestListClients(t *testing.T) {
	h := newHarness(t)
	var p unifi.Page[unifi.ConnectedClient]
	h.ok(t, "list_clients", map[string]any{"limit": 2}, &p)
	if p.Count != 2 || p.TotalCount != 5 {
		t.Fatalf("page %+v", p)
	}
	h.ok(t, "list_clients", map[string]any{"limit": 200}, &p)
	for _, c := range p.Data {
		local := c.Type == "WIRED" || c.Type == "WIRELESS"
		if local != (c.MACAddress != "") || local != (c.UplinkDeviceID != "") {
			t.Errorf("client %+v: MAC and uplink must be present only for WIRED and WIRELESS", c)
		}
	}
}

func TestListClientsTypeFilter(t *testing.T) {
	h := newHarness(t)
	var p unifi.Page[unifi.ConnectedClient]
	h.ok(t, "list_clients", map[string]any{"type": "WIRELESS"}, &p)
	if p.TotalCount != 2 {
		t.Fatalf("page %+v", p)
	}
	if f := h.fake.Requests()[0].Query.Get("filter"); f != "type.eq('WIRELESS')" {
		t.Fatalf("filter %q", f)
	}
}

func TestListClientsLookups(t *testing.T) {
	h := newHarness(t)
	cases := []struct {
		args map[string]any
		want []string
	}{
		{map[string]any{"name": "KITCHEN"}, []string{"Kitchen Tablet", "kitchen speaker"}},
		{map[string]any{"name": "laptop"}, []string{"Laptop VPN", "Travel Laptop"}},
		{map[string]any{"name": "laptop", "type": "VPN"}, []string{"Laptop VPN"}},
		{map[string]any{"mac": "AA:BB:CC:00:11:22"}, []string{"Desk PC"}},
		{map[string]any{"mac": "aabbcc001144"}, []string{"kitchen speaker"}},
		{map[string]any{"mac": "aa-bb-cc-00-11-33"}, []string{"Kitchen Tablet"}},
		{map[string]any{"ip": "fd00:0::5"}, []string{"kitchen speaker"}},
		{map[string]any{"ip": "10.8.0.2"}, []string{"Laptop VPN"}},
		{map[string]any{"ip": "192.168.1.2"}, nil},
		{map[string]any{"name": "no such client"}, nil},
	}
	for _, tc := range cases {
		t.Run(fmt.Sprint(tc.args), func(t *testing.T) {
			var p unifi.Page[unifi.ConnectedClient]
			h.ok(t, "list_clients", tc.args, &p)
			if fmt.Sprint(clientNames(p)) != fmt.Sprint(tc.want) {
				t.Fatalf("got %v, want %v", clientNames(p), tc.want)
			}
		})
	}
}

func TestListClientsValidation(t *testing.T) {
	h := newHarness(t)
	for _, args := range []map[string]any{
		{"type": "wired"},
		{"type": "GUEST"},
		{"ip": "10.0.0.1", "mac": "aabbcc001144"},
		{"name": string(make([]byte, 129))},
		{"limit": 201},
	} {
		h.wantValidation(t, "list_clients", args)
	}
}

func TestGetClient(t *testing.T) {
	h := newHarness(t)
	var c unifi.ConnectedClient
	h.ok(t, "get_client", map[string]any{"client_id": fakeunifi.WiredClientID}, &c)
	if c.Name != "Desk PC" || c.MACAddress != "aa:bb:cc:00:11:22" || c.AccessType != "DEFAULT" {
		t.Fatalf("client %+v", c)
	}
	if te := h.fails(t, "get_client", map[string]any{"client_id": fakeunifi.MissingID}); te.Category != string(unifi.CategoryNotFound) {
		t.Fatalf("category %s", te.Category)
	}
	h.wantValidation(t, "get_client", map[string]any{"client_id": "x"})
}
