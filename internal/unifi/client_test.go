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

func newTestClient(t *testing.T) (*Client, *fakeunifi.Server) {
	t.Helper()
	s := fakeunifi.New(t)
	return New(s.HTTPClient(), s.Host(), fakeunifi.SiteID, nil), s
}

func TestGetInfoDropsUnknownFields(t *testing.T) {
	c, s := newTestClient(t)
	info, err := c.GetInfo(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if info.ApplicationVersion != "11.0.104" {
		t.Fatalf("version %q", info.ApplicationVersion)
	}
	out, _ := json.Marshal(info)
	if strings.Contains(string(out), fakeunifi.CanaryUnknown) {
		t.Fatal("unknown field kept")
	}
	reqs := s.Requests()
	if len(reqs) != 1 || reqs[0].Method != http.MethodGet || reqs[0].Path != "/v1/info" {
		t.Fatalf("requests %+v", reqs)
	}
}

func TestListSites(t *testing.T) {
	c, _ := newTestClient(t)
	sites, err := c.ListSites(context.Background())
	if err != nil || len(sites) != 1 || sites[0].InternalReference != "default" || sites[0].ID != fakeunifi.SiteID {
		t.Fatalf("sites %+v err %v", sites, err)
	}
}

func TestInvalidResponses(t *testing.T) {
	cases := map[string][]byte{
		"not json":        []byte("{"),
		"missing version": []byte(`{}`),
		"too large":       append(append([]byte(`{"applicationVersion":"`), bytes.Repeat([]byte("1"), maxBody)...), []byte(`"}`)...),
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			c, s := newTestClient(t)
			s.JSON("/v1/info", http.StatusOK, body)
			_, err := c.GetInfo(context.Background())
			var e *Error
			if !asError(err, &e) || e.Category != CategoryControllerError {
				t.Fatalf("error %v", err)
			}
		})
	}
}

func TestInvalidSiteItemRejected(t *testing.T) {
	c, s := newTestClient(t)
	s.ListItems("/v1/sites", []json.RawMessage{json.RawMessage(`{"id":"not-uuid","internalReference":"default","name":"x"}`)})
	if _, err := c.ListSites(context.Background()); err == nil {
		t.Fatal("expected validation error")
	}
	s.ListItems("/v1/sites", []json.RawMessage{json.RawMessage(`{"id":"` + fakeunifi.SiteID + `","name":"x"}`)})
	if _, err := c.ListSites(context.Background()); err == nil {
		t.Fatal("expected missing internalReference error")
	}
	s.ListItems("/v1/sites", []json.RawMessage{json.RawMessage(`{"id":"` + fakeunifi.SiteID + `","internalReference":"d"}`)})
	if _, err := c.ListSites(context.Background()); err == nil {
		t.Fatal("expected missing name error")
	}
}

func TestNegativePageFieldsRejected(t *testing.T) {
	c, s := newTestClient(t)
	s.JSON("/v1/sites", http.StatusOK, []byte(`{"offset":-1,"limit":0,"count":0,"totalCount":0,"data":[]}`))
	if _, err := c.ListSites(context.Background()); err == nil {
		t.Fatal("expected error")
	}
}

func TestErrorResponsesClassified(t *testing.T) {
	c, s := newTestClient(t)
	s.Error("/v1/info", http.StatusForbidden, "api.authorization.denied")
	_, err := c.GetInfo(context.Background())
	var e *Error
	if !asError(err, &e) || e.Category != CategoryAuthorization {
		t.Fatalf("error %v", err)
	}
	if strings.Contains(e.Message, fakeunifi.CanaryUnknown) {
		t.Fatal("controller message leaked")
	}
}

func TestWrongAPIKey(t *testing.T) {
	s := fakeunifi.New(t)
	hc, _ := newHTTPClient(s, "wrong-key")
	c := New(hc, s.Host(), fakeunifi.SiteID, nil)
	_, err := c.GetInfo(context.Background())
	var e *Error
	if !asError(err, &e) || e.Category != CategoryAuthentication {
		t.Fatalf("error %v", err)
	}
	if strings.Contains(err.Error(), "wrong-key") {
		t.Fatal("key in error")
	}
}

func TestConnectionError(t *testing.T) {
	s := fakeunifi.New(t)
	c := New(s.HTTPClient(), "127.0.0.1:1", fakeunifi.SiteID, nil)
	_, err := c.GetInfo(context.Background())
	var e *Error
	if !asError(err, &e) || e.Category != CategoryConnection {
		t.Fatalf("error %v", err)
	}
}

func TestUnsupportedOnOldVersion(t *testing.T) {
	c, s := newTestClient(t)
	s.JSON("/v1/info", http.StatusOK, []byte(`{"applicationVersion":"10.1.2"}`))
	_, _, err := scanAll[Site](context.Background(), c, c.sitePath("does-not-exist"), "", identity[Site])
	var e *Error
	if !asError(err, &e) || e.Category != CategoryUnsupported {
		t.Fatalf("error %v", err)
	}
	// The version is read once and cached.
	s.ResetRequests()
	_, _, _ = scanAll[Site](context.Background(), c, c.sitePath("does-not-exist"), "", identity[Site])
	for _, r := range s.Requests() {
		if r.Path == "/v1/info" {
			t.Fatal("version read again")
		}
	}
}

func TestNotFoundOnCurrentVersion(t *testing.T) {
	c, _ := newTestClient(t)
	_, _, err := scanAll[Site](context.Background(), c, c.sitePath("does-not-exist"), "", identity[Site])
	var e *Error
	if !asError(err, &e) || e.Category != CategoryNotFound {
		t.Fatalf("error %v", err)
	}
}

func TestNotFoundWhenVersionUnknown(t *testing.T) {
	c, s := newTestClient(t)
	s.Error("/v1/info", http.StatusInternalServerError, "x")
	_, _, err := scanAll[Site](context.Background(), c, c.sitePath("does-not-exist"), "", identity[Site])
	var e *Error
	if !asError(err, &e) || e.Category != CategoryNotFound {
		t.Fatalf("error %v", err)
	}
}

func manySites(n int) []json.RawMessage {
	out := make([]json.RawMessage, n)
	for i := range out {
		out[i] = json.RawMessage(fmt.Sprintf(`{"id":"00000000-0000-0000-0000-%012d","internalReference":"s%d","name":"Site %d"}`, i, i, i))
	}
	return out
}

func TestScanAllPagesAndTruncates(t *testing.T) {
	c, s := newTestClient(t)
	s.ListItems("/v1/sites", manySites(450))
	items, truncated, err := scanAll[Site](context.Background(), c, "/v1/sites", "", identity[Site])
	if err != nil || len(items) != 450 || truncated {
		t.Fatalf("len %d truncated %v err %v", len(items), truncated, err)
	}
	if n := len(s.Requests()); n != 3 {
		t.Fatalf("%d requests, want 3", n)
	}
	s.ListItems("/v1/sites", manySites(1200))
	items, truncated, err = scanAll[Site](context.Background(), c, "/v1/sites", "", identity[Site])
	if err != nil || len(items) != ScanLimit || !truncated {
		t.Fatalf("len %d truncated %v err %v", len(items), truncated, err)
	}
}

func TestScanAllExactlyAtLimit(t *testing.T) {
	c, s := newTestClient(t)
	s.ListItems("/v1/sites", manySites(ScanLimit))
	items, truncated, err := scanAll[Site](context.Background(), c, "/v1/sites", "", identity[Site])
	if err != nil || len(items) != ScanLimit || truncated {
		t.Fatalf("len %d truncated %v err %v", len(items), truncated, err)
	}
}

func TestListPageAndFilter(t *testing.T) {
	c, s := newTestClient(t)
	s.ListItems("/v1/sites", manySites(10))
	p, err := listPage[Site](context.Background(), c, "/v1/sites", ListOptions{Offset: 2, Limit: 3, Filter: FilterEq("internalReference", "s4")}, identity[Site])
	if err != nil {
		t.Fatal(err)
	}
	if p.TotalCount != 1 || p.Count != 0 || p.Offset != 2 {
		t.Fatalf("page %+v", p)
	}
	q := s.Requests()[0].Query
	if q.Get("filter") != "internalReference.eq('s4')" || q.Get("offset") != "2" || q.Get("limit") != "3" {
		t.Fatalf("query %v", q)
	}
	p, _ = listPage[Site](context.Background(), c, "/v1/sites", ListOptions{Limit: 3}, identity[Site])
	if p.Count != 3 || p.TotalCount != 10 || len(p.Data) != 3 {
		t.Fatalf("page %+v", p)
	}
}

func TestFilterEqEscapesQuotes(t *testing.T) {
	if got := FilterEq("name", "o'brien"); got != "name.eq('o''brien')" {
		t.Fatal(got)
	}
}

func TestSitePathEscapes(t *testing.T) {
	c := New(http.DefaultClient, "h", "a/b", nil)
	if got := c.sitePath("devices", "x/y"); got != "/v1/sites/a%2Fb/devices/x%2Fy" {
		t.Fatal(got)
	}
	if c.SiteID() != "a/b" {
		t.Fatal("SiteID")
	}
}

func TestVersionAtLeast(t *testing.T) {
	cases := map[string]bool{
		"11.0.104": true, "11.0.105": true, "11.1.0": true, "12": true, "11.0.104-beta": true,
		"11.0.103": false, "10.9.999": false, "11": false, "": false, "abc": false,
	}
	for v, want := range cases {
		if got := VersionAtLeast(v); got != want {
			t.Errorf("VersionAtLeast(%q) = %v", v, got)
		}
	}
}

func TestLoggerDefault(t *testing.T) {
	var buf bytes.Buffer
	c := New(http.DefaultClient, "h", "s", slog.New(slog.NewTextHandler(&buf, nil)))
	if c.logger == nil {
		t.Fatal("nil logger")
	}
}
