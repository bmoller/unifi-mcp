package tools

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/bmoller/unifi-mcp/internal/testutil/fakeunifi"
)

// TestPerformance checks SC-002: with 50 devices, 500 clients, and 50 ms latency for each
// controller request, every tool returns in less than 5 s.
func TestPerformance(t *testing.T) {
	if testing.Short() {
		t.Skip("slow")
	}
	h := newHarness(t)
	var devices, clients []json.RawMessage
	for i := range 50 {
		devices = append(devices, json.RawMessage(fmt.Sprintf(
			`{"id":"d2000000-0000-4000-8000-%012d","macAddress":"f4:e2:c6:02:00:%02x","ipAddress":"10.0.1.%d","name":"device %d","model":"m","state":"ONLINE","supported":true,"firmwareUpdatable":%t,"features":["switching"],"interfaces":["ports"]}`,
			i, i, i+1, i, i%5 == 0)))
	}
	types := []string{"WIRED", "WIRELESS", "VPN", "TELEPORT"}
	for i := range 500 {
		typ := types[i%4]
		local := ""
		if typ == "WIRED" || typ == "WIRELESS" {
			local = fmt.Sprintf(`,"macAddress":"aa:bb:cc:01:%02x:%02x","uplinkDeviceId":"%s"`, i/256, i%256, fakeunifi.SwitchID)
		}
		clients = append(clients, json.RawMessage(fmt.Sprintf(
			`{"type":"%s","id":"c2000000-0000-4000-8000-%012d","name":"client %d","ipAddress":"10.1.%d.%d","access":{"type":"DEFAULT"}%s}`,
			typ, i, i, i/250, i%250+1, local)))
	}
	h.fake.ListItems(fakeunifi.SitePath("devices"), devices)
	h.fake.ListItems(fakeunifi.SitePath("clients"), clients)
	h.fake.SetLatency(50 * time.Millisecond)

	cases := append([]toolCase{
		{"list_clients", map[string]any{"name": "client 499"}},
		{"list_clients", map[string]any{"mac": "aa:bb:cc:01:01:f0"}},
		{"list_devices", map[string]any{"ip": "10.0.1.50"}},
		{"list_clients", map[string]any{"limit": 200, "offset": 300}},
	}, toolCases...)
	for _, c := range cases {
		start := time.Now()
		res := h.call(t, c.name, c.args)
		elapsed := time.Since(start)
		if res.IsError {
			t.Errorf("%s(%v) failed: %s", c.name, c.args, contentText(res))
		}
		if elapsed >= 5*time.Second {
			t.Errorf("%s(%v) took %v", c.name, c.args, elapsed)
		}
		t.Logf("%s(%v): %v", c.name, c.args, elapsed.Round(time.Millisecond))
	}
}
