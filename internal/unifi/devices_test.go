package unifi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"testing"

	"github.com/bmoller/unifi-mcp/internal/testutil/fakeunifi"
)

func newInventoryClient(t *testing.T) (*Client, *fakeunifi.Server) {
	t.Helper()
	c, s := newTestClient(t)
	s.InstallInventory()
	return c, s
}

func noCanary(t *testing.T, v any) {
	t.Helper()
	b, _ := json.Marshal(v)
	for _, canary := range fakeunifi.Canaries() {
		if strings.Contains(string(b), canary) {
			t.Fatalf("output contains canary %q: %s", canary, b)
		}
	}
}

func TestListDevices(t *testing.T) {
	c, s := newInventoryClient(t)
	p, err := c.ListDevices(context.Background(), ListOptions{Offset: 1, Limit: 1})
	if err != nil {
		t.Fatal(err)
	}
	if p.Offset != 1 || p.Limit != 1 || p.Count != 1 || p.TotalCount != 3 || len(p.Data) != 1 {
		t.Fatalf("page %+v", p)
	}
	d := p.Data[0]
	if d.ID != fakeunifi.SwitchID || d.MACAddress != "f4:e2:c6:00:00:02" || d.Features[0] != "switching" {
		t.Fatalf("device %+v", d)
	}
	noCanary(t, p)
	q := s.Requests()[0].Query
	if q.Get("offset") != "1" || q.Get("limit") != "1" {
		t.Fatalf("query %v", q)
	}
}

func TestListDevicesFilter(t *testing.T) {
	c, s := newInventoryClient(t)
	p, err := c.ListDevices(context.Background(), ListOptions{Limit: 50, Filter: FilterEq("state", "OFFLINE")})
	if err != nil {
		t.Fatal(err)
	}
	if p.TotalCount != 1 || p.Data[0].ID != fakeunifi.AccessPointID {
		t.Fatalf("page %+v", p)
	}
	if got := s.Requests()[0].Query.Get("filter"); got != "state.eq('OFFLINE')" {
		t.Fatalf("filter %q", got)
	}
}

func TestScanDevicesTruncates(t *testing.T) {
	c, s := newTestClient(t)
	var items []json.RawMessage
	for i := range ScanLimit + 50 {
		items = append(items, json.RawMessage(fmt.Sprintf(
			`{"id":"d0000000-0000-4000-8000-%012d","macAddress":"f4:e2:c6:00:%02x:%02x","ipAddress":"10.0.0.1","name":"dev %d","model":"m","state":"ONLINE","supported":true,"firmwareUpdatable":false,"features":[],"interfaces":[]}`,
			i, i/256, i%256, i)))
	}
	s.ListItems(fakeunifi.SitePath("devices"), items)
	got, truncated, err := c.ScanDevices(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != ScanLimit || !truncated {
		t.Fatalf("got %d, truncated %v", len(got), truncated)
	}
	if n := len(s.Requests()); n != ScanLimit/MaxPageSize {
		t.Fatalf("%d requests", n)
	}
}

func TestGetDevice(t *testing.T) {
	c, _ := newInventoryClient(t)
	d, err := c.GetDevice(context.Background(), fakeunifi.SwitchID)
	if err != nil {
		t.Fatal(err)
	}
	if d.UplinkDeviceID != fakeunifi.GatewayID || d.AdoptedAt != "2025-01-11T09:30:00Z" {
		t.Fatalf("device %+v", d)
	}
	if len(d.Ports) != 3 || d.Ports[0].PoE == nil || !d.Ports[0].PoE.Enabled || d.Ports[1].SpeedMbps != nil {
		t.Fatalf("ports %+v", d.Ports)
	}
	if len(d.Radios) != 0 || d.Radios == nil {
		t.Fatalf("radios %+v", d.Radios)
	}
	noCanary(t, d)

	ap, err := c.GetDevice(context.Background(), fakeunifi.AccessPointID)
	if err != nil {
		t.Fatal(err)
	}
	if len(ap.Radios) != 3 || ap.Radios[0].FrequencyGHz != 2.4 || *ap.Radios[1].Channel != 36 || ap.Radios[2].Channel != nil {
		t.Fatalf("radios %+v", ap.Radios)
	}
	noCanary(t, ap)

	gw, err := c.GetDevice(context.Background(), fakeunifi.GatewayID)
	if err != nil {
		t.Fatal(err)
	}
	if gw.UplinkDeviceID != "" || gw.Radios == nil {
		t.Fatalf("gateway %+v", gw)
	}
}

func TestGetDeviceNotFound(t *testing.T) {
	c, _ := newInventoryClient(t)
	_, err := c.GetDevice(context.Background(), fakeunifi.MissingID)
	if got := category(t, err); got != CategoryNotFound {
		t.Fatalf("category %s", got)
	}
}

func TestDeviceValidation(t *testing.T) {
	base := map[string]any{
		"id": fakeunifi.SwitchID, "macAddress": "f4:e2:c6:00:00:02", "ipAddress": "192.168.1.2",
		"name": "n", "model": "m", "state": "ONLINE", "supported": true, "firmwareUpdatable": false,
		"features": []string{}, "interfaces": map[string]any{},
	}
	cases := map[string]map[string]any{
		"bad id":      {"id": "x"},
		"no name":     {"name": ""},
		"no model":    {"model": ""},
		"bad mac":     {"macAddress": "zz"},
		"bad ip":      {"ipAddress": "1.2.3"},
		"no state":    {"state": ""},
		"bad uplink":  {"uplink": map[string]any{"deviceId": "x"}},
		"bad adopted": {"adoptedAt": "yesterday"},
		"bad port":    {"interfaces": map[string]any{"ports": []any{map[string]any{"idx": 0, "state": "UP", "connector": "RJ45", "maxSpeedMbps": 1}}}},
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			c, s := newTestClient(t)
			obj := map[string]any{}
			for k, v := range base {
				obj[k] = v
			}
			for k, v := range change {
				obj[k] = v
			}
			b, _ := json.Marshal(obj)
			s.JSON(fakeunifi.SitePath("devices", fakeunifi.SwitchID), http.StatusOK, b)
			_, err := c.GetDevice(context.Background(), fakeunifi.SwitchID)
			if got := category(t, err); got != CategoryControllerError {
				t.Fatalf("category %s", got)
			}
		})
	}
}

func TestUnknownEnumWarnsOnce(t *testing.T) {
	var logs bytes.Buffer
	s := fakeunifi.New(t)
	c := New(s.HTTPClient(), s.Host(), fakeunifi.SiteID, slog.New(slog.NewTextHandler(&logs, nil)))
	item := `{"id":"` + fakeunifi.SwitchID + `","macAddress":"f4:e2:c6:00:00:02","ipAddress":"192.168.1.2","name":"n","model":"m","state":"HIBERNATING","supported":true,"firmwareUpdatable":false,"features":["teleporter"],"interfaces":[]}`
	s.ListItems(fakeunifi.SitePath("devices"), []json.RawMessage{json.RawMessage(item), json.RawMessage(item)})
	p, err := c.ListDevices(context.Background(), ListOptions{Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if p.Data[0].State != "HIBERNATING" {
		t.Fatalf("state %q", p.Data[0].State)
	}
	if n := strings.Count(logs.String(), "value=HIBERNATING"); n != 1 {
		t.Fatalf("%d warnings: %s", n, logs.String())
	}
	if !strings.Contains(logs.String(), "value=teleporter") {
		t.Fatalf("no feature warning: %s", logs.String())
	}
}

// TestDeviceWithoutIP checks that a device that has not reported an IP address is still listed.
func TestDeviceWithoutIP(t *testing.T) {
	item := map[string]any{
		"id": fakeunifi.SwitchID, "macAddress": "f4:e2:c6:00:00:02", "name": "n", "model": "m",
		"state": "OFFLINE", "supported": true, "firmwareUpdatable": false, "features": []string{},
		"interfaces": map[string]any{},
	}
	b, _ := json.Marshal(item)

	c, s := newTestClient(t)
	s.ListItems(fakeunifi.SitePath("devices"), []json.RawMessage{b})
	p, err := c.ListDevices(context.Background(), page)
	if err != nil || len(p.Data) != 1 || p.Data[0].IPAddress != "" {
		t.Fatalf("page %+v, err %v", p, err)
	}
	if out, _ := json.Marshal(p.Data[0]); strings.Contains(string(out), "ipAddress") {
		t.Fatalf("empty ipAddress is in output: %s", out)
	}

	c, s = newTestClient(t)
	s.JSON(fakeunifi.SitePath("devices", fakeunifi.SwitchID), http.StatusOK, b)
	if _, err := c.GetDevice(context.Background(), fakeunifi.SwitchID); err != nil {
		t.Fatal(err)
	}
}
