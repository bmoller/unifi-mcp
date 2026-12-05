package unifi

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/bmoller/unifi-mcp/internal/testutil/fakeunifi"
)

// TestWifiDecodeDropsSecrets decodes every detail fixture, which carries canary passphrases and
// preshared keys, and requires that no decoded value holds a canary.
func TestWifiDecodeDropsSecrets(t *testing.T) {
	s := fakeunifi.New(t)
	for _, raw := range s.Items("wifi-broadcast-details.json") {
		var w wifiWire
		if err := json.Unmarshal(raw, &w); err != nil {
			t.Fatal(err)
		}
		if err := w.validate(&enumWarner{}); err != nil {
			t.Fatal(err)
		}
		noCanary(t, w)
		noCanary(t, w.detail())
		b, _ := json.Marshal(w.detail())
		if strings.Contains(strings.ToLower(string(b)), "passphrase") || strings.Contains(string(b), "presharedKeys") {
			t.Fatalf("secret field name in output: %s", b)
		}
	}
}

func TestWifi(t *testing.T) {
	c := newConfigurationClient(t)
	p, err := c.ListWifiBroadcasts(context.Background(), page)
	if err != nil || p.TotalCount != 7 {
		t.Fatalf("page %+v, err %v", p, err)
	}
	noCanary(t, p)
	for n := 1; n <= 7; n++ {
		d, err := c.GetWifiBroadcast(context.Background(), fakeunifi.WifiID(n))
		if err != nil {
			t.Fatal(err)
		}
		noCanary(t, d)
	}
}

// TestWifiIoTFrequencies requires the derived 2.4 GHz band only for an IOT_OPTIMIZED broadcast
// without a controller value, and requires that a controller value takes precedence.
func TestWifiIoTFrequencies(t *testing.T) {
	for name, tc := range map[string]struct {
		body string
		want []float64
	}{
		"iot absent":      {`{"type":"IOT_OPTIMIZED"}`, []float64{2.4}},
		"iot empty":       {`{"type":"IOT_OPTIMIZED","broadcastingFrequenciesGHz":[]}`, []float64{2.4}},
		"iot from api":    {`{"type":"IOT_OPTIMIZED","broadcastingFrequenciesGHz":[2.4,5]}`, []float64{2.4, 5}},
		"standard absent": {`{"type":"STANDARD"}`, nil},
	} {
		t.Run(name, func(t *testing.T) {
			var w wifiWire
			if err := json.Unmarshal([]byte(tc.body), &w); err != nil {
				t.Fatal(err)
			}
			for _, got := range [][]float64{w.overview().FrequenciesGHz, w.detail().FrequenciesGHz} {
				if !slices.Equal(got, tc.want) {
					t.Fatalf("frequencies %v, want %v", got, tc.want)
				}
			}
		})
	}
	a, b := wifiWire{Type: "IOT_OPTIMIZED"}.overview(), wifiWire{Type: "IOT_OPTIMIZED"}.overview()
	a.FrequenciesGHz[0] = 5
	if b.FrequenciesGHz[0] != 2.4 {
		t.Fatal("derived frequencies share a backing array")
	}
}

func TestWifiValidation(t *testing.T) {
	id := fakeunifi.WifiID(1)
	path := fakeunifi.SitePath("wifi", "broadcasts", id)
	get := func(c *Client) error { _, err := c.GetWifiBroadcast(context.Background(), id); return err }
	head := `"id":"` + id + `","name":"n","type":"STANDARD","enabled":true`
	for name, body := range map[string]string{
		"bad id":         `{"id":"x","name":"n","type":"STANDARD","securityConfiguration":{"type":"OPEN"}}`,
		"no name":        `{"id":"` + id + `","type":"STANDARD","securityConfiguration":{"type":"OPEN"}}`,
		"no type":        `{"id":"` + id + `","name":"n","securityConfiguration":{"type":"OPEN"}}`,
		"no security":    `{` + head + `}`,
		"bad network":    `{` + head + `,"securityConfiguration":{"type":"OPEN"},"network":{"type":"SPECIFIC","networkId":"x"}}`,
		"bad radius":     `{` + head + `,"securityConfiguration":{"type":"WPA2_ENTERPRISE","radiusConfiguration":{"profileId":"x"}}}`,
		"bad filter mac": `{` + head + `,"securityConfiguration":{"type":"OPEN"},"clientFilteringPolicy":{"action":"ALLOW","macAddressFilter":["x"]}}`,
	} {
		t.Run(name, func(t *testing.T) { wantInvalid(t, path, body, get) })
	}
}

func TestWifiRadiusNASID(t *testing.T) {
	id := fakeunifi.WifiID(1)
	path := fakeunifi.SitePath("wifi", "broadcasts", id)
	body := func(nasID string) []byte {
		return []byte(`{"id":"` + id + `","name":"n","type":"STANDARD","enabled":true,"securityConfiguration":{"type":"WPA2_ENTERPRISE","radiusConfiguration":{"profileId":"` + fakeunifi.DefaultNetworkID + `","nasId":` + nasID + `}}}`)
	}
	for name, tc := range map[string]struct {
		nasID, source, value string
	}{
		"derived":      {`{"type":"DERIVED","source":"BSSID","value":"ignored"}`, "BSSID", ""},
		"user defined": {`{"type":"USER_DEFINED","value":"ap-lobby","source":"BSSID"}`, "", "ap-lobby"},
	} {
		t.Run(name, func(t *testing.T) {
			c, s := newTestClient(t)
			s.JSON(path, http.StatusOK, body(tc.nasID))
			d, err := c.GetWifiBroadcast(context.Background(), id)
			if err != nil {
				t.Fatal(err)
			}
			if d.Security.RadiusNASIDSource != tc.source || d.Security.RadiusNASIDValue != tc.value {
				t.Fatalf("security %+v", d.Security)
			}
		})
	}
}
