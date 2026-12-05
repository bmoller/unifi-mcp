package tools

import (
	"strings"
	"testing"

	"github.com/bmoller/unifi-mcp/internal/testutil/fakeunifi"
	"github.com/bmoller/unifi-mcp/internal/unifi"
)

func init() {
	toolCases = append(toolCases, toolCase{"list_wifi_broadcasts", nil})
	for n := 1; n <= 7; n++ {
		toolCases = append(toolCases, toolCase{"get_wifi_broadcast", map[string]any{"wifi_broadcast_id": fakeunifi.WifiID(n)}})
	}
}

func TestListWifiBroadcasts(t *testing.T) {
	h := newHarness(t)
	var p unifi.Page[unifi.WifiBroadcast]
	h.ok(t, "list_wifi_broadcasts", nil, &p)
	if p.TotalCount != 7 {
		t.Fatalf("page %+v", p)
	}
	byName := map[string]unifi.WifiBroadcast{}
	for _, b := range p.Data {
		byName[b.Name] = b
	}
	iot := byName["IoT"]
	if iot.Type != "IOT_OPTIMIZED" || iot.NetworkType != "SPECIFIC" || iot.NetworkID != fakeunifi.IoTNetworkID || iot.SecurityType != "WPA2_PERSONAL" {
		t.Fatalf("iot %+v", iot)
	}
	if len(iot.FrequenciesGHz) != 1 || iot.FrequenciesGHz[0] != 2.4 {
		t.Fatalf("iot frequencies %v, want derived [2.4]", iot.FrequenciesGHz)
	}
	home := byName["Home"]
	if home.NetworkType != "NATIVE" || home.NetworkID != "" || len(home.FrequenciesGHz) != 2 {
		t.Fatalf("home %+v", home)
	}
	if byName["Guest"].HotspotType != "CAPTIVE_PORTAL" {
		t.Fatalf("guest %+v", byName["Guest"])
	}
}

// TestWifiVLANInTwoCalls answers "Which VLAN does SSID IoT use?" with list_wifi_broadcasts and
// get_network.
func TestWifiVLANInTwoCalls(t *testing.T) {
	h := newHarness(t)
	var p unifi.Page[unifi.WifiBroadcast]
	h.ok(t, "list_wifi_broadcasts", nil, &p)
	var netID string
	for _, b := range p.Data {
		if b.Name == "IoT" {
			netID = b.NetworkID
		}
	}
	var n unifi.NetworkDetail
	h.ok(t, "get_network", map[string]any{"network_id": netID}, &n)
	if n.VLANID != 20 {
		t.Fatalf("vlan %d", n.VLANID)
	}
}

func TestGetWifiBroadcastEachSecurityType(t *testing.T) {
	h := newHarness(t)
	want := []string{"OPEN", "WPA2_PERSONAL", "WPA3_PERSONAL", "WPA2_WPA3_PERSONAL", "WPA2_ENTERPRISE", "WPA3_ENTERPRISE", "WPA2_WPA3_ENTERPRISE"}
	for i, st := range want {
		t.Run(st, func(t *testing.T) {
			res := h.call(t, "get_wifi_broadcast", map[string]any{"wifi_broadcast_id": fakeunifi.WifiID(i + 1)})
			if res.IsError {
				t.Fatal(contentText(res))
			}
			text := contentText(res)
			for _, bad := range []string{fakeunifi.CanarySecret, "passphrase", "presharedKeys"} {
				if strings.Contains(text, bad) {
					t.Fatalf("output contains %q: %s", bad, text)
				}
			}
			var b unifi.WifiBroadcastDetail
			h.ok(t, "get_wifi_broadcast", map[string]any{"wifi_broadcast_id": fakeunifi.WifiID(i + 1)}, &b)
			if b.SecurityType != st {
				t.Fatalf("security type %s", b.SecurityType)
			}
			enterprise := strings.HasSuffix(st, "ENTERPRISE")
			if enterprise && b.Security.RadiusProfileID != fakeunifi.RadiusProfileID {
				t.Fatalf("enterprise without RADIUS profile reference: %+v", b.Security)
			}
		})
	}
	if strings.Contains(h.logs.String(), fakeunifi.CanarySecret) {
		t.Fatal("debug log contains the Wi-Fi passphrase canary")
	}
}

func TestGetWifiBroadcastDetailFields(t *testing.T) {
	h := newHarness(t)
	var g unifi.WifiBroadcastDetail
	h.ok(t, "get_wifi_broadcast", map[string]any{"wifi_broadcast_id": fakeunifi.WifiID(1)}, &g)
	if g.Security.Encryption != "ENHANCED_OPEN" || g.ClientIsolationEnabled == nil || !*g.ClientIsolationEnabled {
		t.Fatalf("guest %+v", g)
	}
	if g.ClientFilter == nil || g.ClientFilter.Action != "BLOCK" || g.ClientFilter.MACAddresses[0] != "aa:bb:cc:dd:ee:01" {
		t.Fatalf("client filter %+v", g.ClientFilter)
	}
	if len(g.BlackoutSchedule) != 2 || g.BlackoutSchedule[1].TimeRanges[0].StartTime != "01:00" {
		t.Fatalf("blackout %+v", g.BlackoutSchedule)
	}
	if g.BasicDataRateKbps == nil || *g.BasicDataRateKbps.Band2GHz != 6000 || g.MDNSProxyMode != "AUTO" || g.MulticastFilterAction != "BLOCK" {
		t.Fatalf("rates and policies %+v", g)
	}

	var iot unifi.WifiBroadcastDetail
	h.ok(t, "get_wifi_broadcast", map[string]any{"wifi_broadcast_id": fakeunifi.WifiID(2)}, &iot)
	s := iot.Security
	if s.PMFMode != "OPTIONAL" || *s.GroupRekeyIntervalSeconds != 3600 || s.RadiusProfileID != fakeunifi.RadiusProfileID ||
		s.RadiusNASIDType != "DERIVED" || s.RadiusMACAddressFormat != "UPPERCASE_COLON_SEPARATED" {
		t.Fatalf("security %+v", s)
	}
	if iot.ARPProxyEnabled != nil {
		t.Fatal("STANDARD-only field set on IOT_OPTIMIZED broadcast")
	}
	if len(iot.FrequenciesGHz) != 1 || iot.FrequenciesGHz[0] != 2.4 {
		t.Fatalf("iot detail frequencies %v, want derived [2.4]", iot.FrequenciesGHz)
	}

	var mixed unifi.WifiBroadcastDetail
	h.ok(t, "get_wifi_broadcast", map[string]any{"wifi_broadcast_id": fakeunifi.WifiID(4)}, &mixed)
	if mixed.Security.SAEConfiguration == nil || mixed.Security.SAEConfiguration.SyncTimeSeconds != 5 || !*mixed.Security.WPA3FastRoamingEnabled {
		t.Fatalf("security %+v", mixed.Security)
	}

	var corp unifi.WifiBroadcastDetail
	h.ok(t, "get_wifi_broadcast", map[string]any{"wifi_broadcast_id": fakeunifi.WifiID(6)}, &corp)
	if corp.Security.SecurityMode != "HIGH_SECURITY_192_BIT" || corp.Security.RadiusNASIDType != "USER_DEFINED" || corp.HideName == nil || !*corp.HideName {
		t.Fatalf("corp %+v", corp)
	}
	h.wantValidation(t, "get_wifi_broadcast", map[string]any{"wifi_broadcast_id": "Home"})
}
