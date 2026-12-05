package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bmoller/unifi-mcp/internal/testutil/fakeunifi"
)

// teeWriteCloser copies the server's protocol output into a buffer for inspection.
type teeWriteCloser struct {
	io.WriteCloser
	mu  sync.Mutex
	buf bytes.Buffer
}

func (t *teeWriteCloser) Write(p []byte) (int, error) {
	t.mu.Lock()
	t.buf.Write(p)
	t.mu.Unlock()
	return t.WriteCloser.Write(p)
}

func (t *teeWriteCloser) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.buf.String()
}

// e2eCalls holds one valid call for each of the 19 tools.
var e2eCalls = []struct {
	name string
	args map[string]any
}{
	{"get_site_summary", nil},
	{"list_devices", map[string]any{"name": "o"}},
	{"get_device", map[string]any{"device_id": fakeunifi.SwitchID}},
	{"get_device_statistics", map[string]any{"device_id": fakeunifi.AccessPointID}},
	{"list_clients", map[string]any{"type": "WIRELESS"}},
	{"get_client", map[string]any{"client_id": fakeunifi.VPNClientID}},
	{"list_networks", nil},
	{"get_network", map[string]any{"network_id": fakeunifi.DefaultNetworkID}},
	{"list_wifi_broadcasts", nil},
	{"get_wifi_broadcast", map[string]any{"wifi_broadcast_id": fakeunifi.WifiID(4)}},
	{"list_firewall_zones", nil},
	{"list_firewall_policies", map[string]any{"source_zone_id": fakeunifi.IoTZoneID}},
	{"get_firewall_policy_order", map[string]any{"source_zone_id": fakeunifi.IoTZoneID, "destination_zone_id": fakeunifi.InternalZoneID}},
	{"list_acl_rules", nil},
	{"get_acl_rule_order", nil},
	{"list_dns_policies", nil},
	{"list_vpn_servers", nil},
	{"list_site_to_site_vpn_tunnels", nil},
	{"list_wans", nil},
}

// TestEndToEndNoSecretsAnywhere runs serve over pipes at log level debug, calls every tool and
// some failing calls, and requires that no stream and no result contains the API key or a canary
// (SC-003).
func TestEndToEndNoSecretsAnywhere(t *testing.T) {
	fake := fakeunifi.New(t)
	fake.InstallInventory()
	fake.InstallConfiguration()
	fake.InstallStatistics()
	path := writeConfig(t, fake)
	ta := newTestApp("")
	ta.store.keys[fake.Host()] = fakeunifi.APIKey

	clientRead, serverWrite := io.Pipe()
	serverRead, clientWrite := io.Pipe()
	serverOut := &teeWriteCloser{WriteCloser: serverWrite}
	ta.transport = func() mcp.Transport { return &mcp.IOTransport{Reader: serverRead, Writer: serverOut} }

	done := make(chan int, 1)
	go func() { done <- ta.run([]string{"-c", path, "serve", "--log-level", "debug"}) }()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	c := mcp.NewClient(&mcp.Implementation{Name: "e2e", Version: "v0"}, nil)
	cs, err := c.Connect(ctx, &mcp.IOTransport{Reader: clientRead, Writer: clientWrite}, nil)
	if err != nil {
		t.Fatal(err)
	}

	list, err := cs.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	var listed, called []string
	for _, tool := range list.Tools {
		listed = append(listed, tool.Name)
	}
	for _, call := range e2eCalls {
		called = append(called, call.name)
	}
	sort.Strings(listed)
	sort.Strings(called)
	if strings.Join(listed, ",") != strings.Join(called, ",") {
		t.Fatalf("listed tools %v, called %v", listed, called)
	}

	var results []string
	for _, call := range e2eCalls {
		args := call.args
		if args == nil {
			args = map[string]any{}
		}
		res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: call.name, Arguments: args})
		if err != nil {
			t.Fatalf("%s: %v", call.name, err)
		}
		if res.IsError {
			t.Fatalf("%s failed: %+v", call.name, res.Content)
		}
		b, _ := json.Marshal(res)
		results = append(results, string(b))
	}
	for _, call := range []struct {
		name string
		args map[string]any
	}{
		{"get_device", map[string]any{"device_id": fakeunifi.MissingID}},
		{"get_client", map[string]any{"client_id": "x"}},
		{"list_devices", map[string]any{"limit": 999}},
	} {
		res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: call.name, Arguments: call.args})
		if err != nil || !res.IsError {
			t.Fatalf("%s: want tool error, got %+v, %v", call.name, res, err)
		}
		b, _ := json.Marshal(res)
		results = append(results, string(b))
	}

	_ = cs.Close()
	select {
	case code := <-done:
		if code != exitOK {
			t.Fatalf("exit %d", code)
		}
	case <-ctx.Done():
		t.Fatal("serve did not stop")
	}

	streams := map[string]string{
		"standard output": ta.out.String(),
		"standard error":  ta.errOut.String(),
		"protocol output": serverOut.String(),
		"tool results":    strings.Join(results, "\n"),
	}
	forbidden := append([]string{fakeunifi.APIKey}, fakeunifi.Canaries()...)
	for name, text := range streams {
		for _, f := range forbidden {
			if strings.Contains(text, f) {
				t.Errorf("%s contains %q", name, f)
			}
		}
	}
	if !strings.Contains(ta.errOut.String(), "level=DEBUG") {
		t.Error("debug logging was not active")
	}
	if ta.out.Len() != 0 {
		t.Errorf("standard output used outside the protocol: %q", ta.out)
	}
}
