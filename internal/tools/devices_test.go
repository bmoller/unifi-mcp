package tools

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/bmoller/unifi-mcp/internal/testutil/fakeunifi"
	"github.com/bmoller/unifi-mcp/internal/unifi"
)

func init() {
	fixtureInstallers = append(fixtureInstallers, (*fakeunifi.Server).InstallInventory)
	toolCases = append(toolCases,
		toolCase{"list_devices", nil},
		toolCase{"list_devices", map[string]any{"name": "switch"}},
		toolCase{"get_device", map[string]any{"device_id": fakeunifi.SwitchID}},
		toolCase{"get_device", map[string]any{"device_id": fakeunifi.AccessPointID}},
	)
}

// wantValidation calls the tool with invalid arguments and requires a validation error with no
// controller request.
func (h *harness) wantValidation(t *testing.T, name string, args map[string]any) {
	t.Helper()
	h.fake.ResetRequests()
	if te := h.fails(t, name, args); te.Category != string(unifi.CategoryValidation) {
		t.Fatalf("%s(%v): category %s", name, args, te.Category)
	}
	if n := len(h.fake.Requests()); n != 0 {
		t.Fatalf("%s(%v): %d controller requests", name, args, n)
	}
}

func deviceIDs(p unifi.Page[unifi.Device]) []string {
	var ids []string
	for _, d := range p.Data {
		ids = append(ids, d.ID)
	}
	return ids
}

func TestListDevicesPaging(t *testing.T) {
	h := newHarness(t)
	var p unifi.Page[unifi.Device]
	h.ok(t, "list_devices", map[string]any{"offset": 1, "limit": 1}, &p)
	if p.Offset != 1 || p.Limit != 1 || p.Count != 1 || p.TotalCount != 3 || p.Data[0].ID != fakeunifi.SwitchID {
		t.Fatalf("page %+v", p)
	}
	h.fake.ResetRequests()
	h.ok(t, "list_devices", nil, &p)
	if p.Limit != 50 || p.Count != 3 {
		t.Fatalf("page %+v", p)
	}
	if q := h.fake.Requests()[0].Query; q.Get("limit") != "50" || q.Get("offset") != "0" {
		t.Fatalf("query %v", q)
	}
}

func TestListDevicesStateFilter(t *testing.T) {
	h := newHarness(t)
	var p unifi.Page[unifi.Device]
	h.ok(t, "list_devices", map[string]any{"state": "OFFLINE"}, &p)
	if p.TotalCount != 1 || p.Data[0].ID != fakeunifi.AccessPointID {
		t.Fatalf("page %+v", p)
	}
	if f := h.fake.Requests()[0].Query.Get("filter"); f != "state.eq('OFFLINE')" {
		t.Fatalf("filter %q", f)
	}
}

func TestListDevicesLookups(t *testing.T) {
	h := newHarness(t)
	cases := []struct {
		args map[string]any
		want []string
	}{
		{map[string]any{"mac": "F4E2C6000002"}, []string{fakeunifi.SwitchID}},
		{map[string]any{"mac": "f4-e2-c6-00-00-03"}, []string{fakeunifi.AccessPointID}},
		{map[string]any{"ip": "192.168.1.1"}, []string{fakeunifi.GatewayID}},
		{map[string]any{"ip": "192.168.1.99"}, nil},
		{map[string]any{"name": "SWITCH"}, []string{fakeunifi.SwitchID}},
		{map[string]any{"name": "o"}, []string{fakeunifi.SwitchID, fakeunifi.AccessPointID}},
		{map[string]any{"name": "o", "limit": 1, "offset": 1}, []string{fakeunifi.AccessPointID}},
		{map[string]any{"name": "o", "offset": 5}, nil},
		{map[string]any{"name": "o", "state": "OFFLINE"}, []string{fakeunifi.AccessPointID}},
	}
	for _, tc := range cases {
		t.Run(fmt.Sprint(tc.args), func(t *testing.T) {
			var p unifi.Page[unifi.Device]
			h.ok(t, "list_devices", tc.args, &p)
			if fmt.Sprint(deviceIDs(p)) != fmt.Sprint(tc.want) || p.Truncated {
				t.Fatalf("got %v, want %v (page %+v)", deviceIDs(p), tc.want, p)
			}
		})
	}
}

func TestListDevicesLookupTruncated(t *testing.T) {
	h := newHarness(t)
	var items []json.RawMessage
	for i := range unifi.ScanLimit + 100 {
		items = append(items, json.RawMessage(fmt.Sprintf(
			`{"id":"d1000000-0000-4000-8000-%012d","macAddress":"f4:e2:c6:01:%02x:%02x","ipAddress":"10.0.0.1","name":"dev %d","model":"m","state":"ONLINE","supported":true,"firmwareUpdatable":false,"features":[],"interfaces":[]}`,
			i, i/256, i%256, i)))
	}
	h.fake.ListItems(fakeunifi.SitePath("devices"), items)
	var p unifi.Page[unifi.Device]
	h.ok(t, "list_devices", map[string]any{"name": "dev"}, &p)
	if !p.Truncated || p.TotalCount != unifi.ScanLimit || p.Count != 50 {
		t.Fatalf("page offset %d count %d total %d truncated %v", p.Offset, p.Count, p.TotalCount, p.Truncated)
	}
}

func TestListDevicesValidation(t *testing.T) {
	h := newHarness(t)
	for _, args := range []map[string]any{
		{"limit": 500},
		{"limit": 0.5},
		{"offset": -1},
		{"state": "ASLEEP"},
		{"state": "ONLINE') or ('1"},
		{"mac": "f4e2"},
		{"ip": "192.168.1"},
		{"name": ""},
		{"mac": "f4e2c6000002", "name": "x"},
		{"bogus": true},
		{"limit": "10"},
	} {
		h.wantValidation(t, "list_devices", args)
	}
}

func TestGetDevice(t *testing.T) {
	h := newHarness(t)
	var d unifi.DeviceDetail
	h.ok(t, "get_device", map[string]any{"device_id": fakeunifi.SwitchID}, &d)
	if d.UplinkDeviceID != fakeunifi.GatewayID || len(d.Ports) != 3 || d.Ports[0].PoE == nil {
		t.Fatalf("device %+v", d)
	}
	if te := h.fails(t, "get_device", map[string]any{"device_id": fakeunifi.MissingID}); te.Category != string(unifi.CategoryNotFound) {
		t.Fatalf("category %s", te.Category)
	}
	for _, args := range []map[string]any{
		{},
		{"device_id": "not-a-uuid"},
		{"device_id": "../../v1/info"},
		{"device_id": fakeunifi.SwitchID, "extra": 1},
	} {
		h.wantValidation(t, "get_device", args)
	}
}
