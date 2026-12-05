package tools

import (
	"encoding/json"
	"testing"

	"github.com/bmoller/unifi-mcp/internal/testutil/fakeunifi"
	"github.com/bmoller/unifi-mcp/internal/unifi"
)

func init() {
	fixtureInstallers = append(fixtureInstallers, (*fakeunifi.Server).InstallStatistics)
	for _, id := range []string{fakeunifi.GatewayID, fakeunifi.SwitchID, fakeunifi.AccessPointID, fakeunifi.SparseDeviceID} {
		toolCases = append(toolCases, toolCase{"get_device_statistics", map[string]any{"device_id": id}})
	}
}

func statsJSON(t *testing.T, h *harness, id string) map[string]any {
	t.Helper()
	var m map[string]any
	h.ok(t, "get_device_statistics", map[string]any{"device_id": id}, &m)
	return m
}

func TestDeviceStatisticsGateway(t *testing.T) {
	h := newHarness(t)
	var s unifi.DeviceStatistics
	h.ok(t, "get_device_statistics", map[string]any{"device_id": fakeunifi.GatewayID}, &s)
	if s.DeviceID != fakeunifi.GatewayID || *s.UptimeSec != 864000 || *s.CPUUtilizationPct != 12.5 ||
		*s.MemoryUtilizationPct != 61.2 || *s.LoadAverage1Min != 0.52 || *s.LoadAverage5Min != 0.48 ||
		*s.LoadAverage15Min != 0.4 || s.LastHeartbeatAt == "" || s.NextHeartbeatAt == "" ||
		*s.UplinkTxRateBps != 1200000 || *s.UplinkRxRateBps != 35000000 || s.Radios != nil {
		t.Fatalf("statistics %+v", s)
	}
}

func TestDeviceStatisticsZeroKeptAbsentOmitted(t *testing.T) {
	h := newHarness(t)
	m := statsJSON(t, h, fakeunifi.SwitchID)
	for _, k := range []string{"uptimeSec", "cpuUtilizationPct", "uplinkTxRateBps"} {
		if v, ok := m[k]; !ok || v != float64(0) {
			t.Errorf("%s: zero value not returned: %v", k, m)
		}
	}
	for _, k := range []string{"loadAverage1Min", "nextHeartbeatAt", "radios"} {
		if _, ok := m[k]; ok {
			t.Errorf("%s: absent value returned: %v", k, m)
		}
	}

	sparse := statsJSON(t, h, fakeunifi.SparseDeviceID)
	if len(sparse) != 1 || sparse["deviceId"] != fakeunifi.SparseDeviceID {
		t.Fatalf("sparse statistics %v", sparse)
	}
}

func TestDeviceStatisticsRadios(t *testing.T) {
	h := newHarness(t)
	var s unifi.DeviceStatistics
	h.ok(t, "get_device_statistics", map[string]any{"device_id": fakeunifi.AccessPointID}, &s)
	if len(s.Radios) != 3 || *s.Radios[0].TxRetriesPct != 7.5 || s.Radios[1].FrequencyGHz != 5 || s.Radios[2].TxRetriesPct != nil {
		b, _ := json.Marshal(s)
		t.Fatalf("radios %s", b)
	}
	if s.UplinkTxRateBps != nil {
		t.Fatal("absent uplink returned")
	}
}

func TestDeviceStatisticsErrors(t *testing.T) {
	h := newHarness(t)
	if te := h.fails(t, "get_device_statistics", map[string]any{"device_id": fakeunifi.MissingID}); te.Category != string(unifi.CategoryNotFound) {
		t.Fatalf("category %s", te.Category)
	}
	h.wantValidation(t, "get_device_statistics", map[string]any{"device_id": "gateway"})
	h.wantValidation(t, "get_device_statistics", map[string]any{})
}
