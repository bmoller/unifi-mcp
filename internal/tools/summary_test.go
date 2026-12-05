package tools

import (
	"context"
	"errors"
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bmoller/unifi-mcp/internal/testutil/fakeunifi"
	"github.com/bmoller/unifi-mcp/internal/unifi"
)

func init() {
	toolCases = append(toolCases, toolCase{"get_site_summary", nil})
}

func TestSiteSummary(t *testing.T) {
	h := newHarness(t)
	var s SiteSummary
	h.ok(t, "get_site_summary", nil, &s)
	if s.SiteID != fakeunifi.SiteID || s.SiteName != "Default" || s.ApplicationVersion != "11.0.104" {
		t.Fatalf("summary %+v", s)
	}
	if s.DevicesByState["ONLINE"] != 2 || s.DevicesByState["OFFLINE"] != 1 {
		t.Fatalf("devices by state %v", s.DevicesByState)
	}
	if len(s.DevicesWithFirmwareUpdate) != 2 {
		t.Fatalf("firmware updates %+v", s.DevicesWithFirmwareUpdate)
	}
	if len(s.WANs) != 2 {
		t.Fatalf("wans %+v", s.WANs)
	}
	want := map[string]int64{"WIRED": 1, "WIRELESS": 2, "VPN": 1, "TELEPORT": 1}
	for k, v := range want {
		if s.ClientsByType[k] != v {
			t.Fatalf("clients by type %v", s.ClientsByType)
		}
	}
}

func TestSiteSummarySubRequestFails(t *testing.T) {
	h := newHarness(t)
	h.fake.Error(fakeunifi.SitePath("wans"), http.StatusForbidden, "api.authorization.forbidden")
	if te := h.fails(t, "get_site_summary", nil); te.Category != string(unifi.CategoryAuthorization) {
		t.Fatalf("category %s", te.Category)
	}
}

func TestSiteSummaryConcurrencyLimit(t *testing.T) {
	h := newHarness(t)
	h.fake.SetLatency(30 * time.Millisecond)
	h.fake.ResetRequests()
	h.ok(t, "get_site_summary", nil, nil)
	if m := h.fake.MaxInFlight(); m > fanOutLimit || m < 2 {
		t.Fatalf("max in flight %d", m)
	}
}

func TestRunLimited(t *testing.T) {
	var running, peak atomic.Int32
	job := func(context.Context) error {
		n := running.Add(1)
		for {
			p := peak.Load()
			if n <= p || peak.CompareAndSwap(p, n) {
				break
			}
		}
		time.Sleep(5 * time.Millisecond)
		running.Add(-1)
		return nil
	}
	jobs := make([]func(context.Context) error, 10)
	for i := range jobs {
		jobs[i] = job
	}
	if err := runLimited(context.Background(), 3, jobs); err != nil || peak.Load() > 3 {
		t.Fatalf("err %v, peak %d", err, peak.Load())
	}

	boom := errors.New("boom")
	jobs = []func(context.Context) error{
		func(context.Context) error { return boom },
	}
	for range 5 {
		jobs = append(jobs, func(ctx context.Context) error {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(time.Second):
				return nil
			}
		})
	}
	if err := runLimited(context.Background(), 1, jobs); !errors.Is(err, boom) {
		t.Fatalf("err %v", err)
	}
}
