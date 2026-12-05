package unifi

import (
	"context"
	"testing"

	"github.com/bmoller/unifi-mcp/internal/testutil/fakeunifi"
)

func TestGetDeviceStatistics(t *testing.T) {
	c, s := newTestClient(t)
	s.InstallStatistics()
	st, err := c.GetDeviceStatistics(context.Background(), fakeunifi.GatewayID)
	if err != nil || st.DeviceID != fakeunifi.GatewayID || *st.UplinkRxRateBps != 35000000 {
		t.Fatalf("statistics %+v, err %v", st, err)
	}
	noCanary(t, st)
	ap, err := c.GetDeviceStatistics(context.Background(), fakeunifi.AccessPointID)
	if err != nil || len(ap.Radios) != 3 || ap.UplinkTxRateBps != nil {
		t.Fatalf("statistics %+v, err %v", ap, err)
	}
	noCanary(t, ap)
	_, err = c.GetDeviceStatistics(context.Background(), fakeunifi.MissingID)
	if got := category(t, err); got != CategoryNotFound {
		t.Fatalf("category %s", got)
	}
	path := fakeunifi.SitePath("devices", fakeunifi.GatewayID, "statistics", "latest")
	get := func(c *Client) error {
		_, err := c.GetDeviceStatistics(context.Background(), fakeunifi.GatewayID)
		return err
	}
	wantInvalid(t, path, `{"lastHeartbeatAt":"noon"}`, get)
	wantInvalid(t, path, `{"nextHeartbeatAt":"noon"}`, get)
}
