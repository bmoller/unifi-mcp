package fakeunifi

import (
	"embed"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bmoller/unifi-mcp/internal/transport"
)

const basePath = "/proxy/network/integration"

// SiteID is the ID of the site in the default fixtures. It is the ID that the Network application
// gives the site named "default", and it is the same on every console. Unrelated public reports
// from different consoles show this value, for example
// https://github.com/ubiquiti-community/terraform-provider-unifi/issues/771 (UDR Pro) and
// https://github.com/ruaan-deysel/ha-unifi-insights/issues/140 (Dream Machine Beast). It does not
// identify an installation. Other sites have IDs that are specific to the console.
const SiteID = "88f7af54-98f8-306a-a1c7-c9349722b1f6"

//go:embed testdata/*.json
var fixtures embed.FS

// Load returns the named fixture from testdata.
func Load(t testing.TB, name string) []byte {
	t.Helper()
	b, err := fixtures.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatalf("fixture %s: %v", name, err)
	}
	return b
}

// Request is one request that reached the fake controller.
type Request struct {
	Method string
	Path   string
	Query  url.Values
}

// Server is a fake UniFi Network controller served over TLS.
type Server struct {
	t       testing.TB
	srv     *httptest.Server
	mu      sync.Mutex
	routes  map[string]http.HandlerFunc
	reqs    []Request
	latency time.Duration

	inFlight, maxInFlight int
}

// New starts a fake controller with routes for /v1/info and /v1/sites.
func New(t testing.TB) *Server {
	t.Helper()
	s := &Server{t: t, routes: map[string]http.HandlerFunc{}}
	s.srv = httptest.NewUnstartedServer(http.HandlerFunc(s.serve))
	// Certificate capture aborts handshakes on purpose; those errors are expected.
	s.srv.Config.ErrorLog = log.New(io.Discard, "", 0)
	s.srv.StartTLS()
	t.Cleanup(s.srv.Close)
	s.Fixture("/v1/info", "info.json")
	s.List("/v1/sites", "sites.json")
	return s
}

// Host returns the host:port of the fake controller.
func (s *Server) Host() string { return strings.TrimPrefix(s.srv.URL, "https://") }

// Pin returns the public-key pin of the fake controller's certificate.
func (s *Server) Pin() transport.Pin { return transport.SPKIPin(s.srv.Certificate()) }

// HTTPClient returns a pinned client that sends APIKey.
func (s *Server) HTTPClient() *http.Client {
	c, err := transport.New([]transport.Pin{s.Pin()}, APIKey)
	if err != nil {
		s.t.Fatal(err)
	}
	return c
}

// SetLatency delays every response by d.
func (s *Server) SetLatency(d time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.latency = d
}

// Handle registers h for the API path (for example /v1/sites/{id}/devices).
func (s *Server) Handle(path string, h http.HandlerFunc) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.routes[path] = h
}

// JSON registers a fixed response.
func (s *Server) JSON(path string, status int, body []byte) {
	s.Handle(path, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write(body)
	})
}

// Fixture registers a 200 response with the named fixture.
func (s *Server) Fixture(path, name string) {
	s.JSON(path, http.StatusOK, Load(s.t, name))
}

// Error registers an error response in the controller error format.
func (s *Server) Error(path string, status int, code string) {
	s.JSON(path, status, ErrorBody(status, code, path))
}

// List registers a paged list endpoint. The fixture is a JSON array of items.
func (s *Server) List(path, name string) {
	var items []json.RawMessage
	if err := json.Unmarshal(Load(s.t, name), &items); err != nil {
		s.t.Fatalf("fixture %s: %v", name, err)
	}
	s.ListItems(path, items)
}

// ListItems registers a paged list endpoint that serves items. It supports offset, limit, and
// filters of the form property.eq('value').
func (s *Server) ListItems(path string, items []json.RawMessage) {
	s.Handle(path, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		offset, _ := strconv.Atoi(q.Get("offset"))
		limit := 25
		if v := q.Get("limit"); v != "" {
			limit, _ = strconv.Atoi(v)
		}
		if limit > 200 || limit < 0 || offset < 0 {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write(ErrorBody(http.StatusBadRequest, "api.request.invalid-parameter", r.URL.Path))
			return
		}
		matched := items
		if f := q.Get("filter"); f != "" {
			var err error
			matched, err = filterItems(items, f)
			if err != nil {
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write(ErrorBody(http.StatusBadRequest, "api.request.invalid-filter", r.URL.Path))
				return
			}
		}
		page := []json.RawMessage{}
		for i := offset; i < len(matched) && len(page) < limit; i++ {
			page = append(page, matched[i])
		}
		body, _ := json.Marshal(map[string]any{
			"offset": offset, "limit": limit, "count": len(page), "totalCount": len(matched),
			"data": page, "pageCanary": CanaryUnknown,
		})
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(body)
	})
}

var eqFilter = regexp.MustCompile(`^([A-Za-z0-9.]+)\.eq\((?:'((?:[^']|'')*)'|([0-9a-fA-F-]{36}))\)$`)

// filterItems supports property.eq('string'), property.eq(uuid), and and(expr, expr, ...).
func filterItems(items []json.RawMessage, f string) ([]json.RawMessage, error) {
	if inner, ok := strings.CutPrefix(f, "and("); ok && strings.HasSuffix(inner, ")") {
		out := items
		for _, part := range strings.Split(strings.TrimSuffix(inner, ")"), ", ") {
			var err error
			if out, err = filterItems(out, part); err != nil {
				return nil, err
			}
		}
		return out, nil
	}
	m := eqFilter.FindStringSubmatch(f)
	if m == nil {
		return nil, fmt.Errorf("unsupported filter %q", f)
	}
	prop, want := strings.Split(m[1], "."), strings.ReplaceAll(m[2], "''", "'")
	if m[3] != "" {
		want = m[3]
	}
	out := []json.RawMessage{}
	for _, raw := range items {
		var v any
		_ = json.Unmarshal(raw, &v)
		for _, p := range prop {
			obj, ok := v.(map[string]any)
			if !ok {
				v = nil
				break
			}
			v = obj[p]
		}
		if fmt.Sprint(v) == want {
			out = append(out, raw)
		}
	}
	return out, nil
}

// ErrorBody returns an error body in the controller format.
func ErrorBody(status int, code, path string) []byte {
	b, _ := json.Marshal(map[string]any{
		"statusCode":  status,
		"statusName":  http.StatusText(status),
		"code":        code,
		"message":     "controller message " + CanaryUnknown,
		"timestamp":   "2026-12-05T00:00:00Z",
		"requestPath": basePath + path,
		"requestId":   "3fa85f64-5717-4562-b3fc-2c963f66afa6",
	})
	return b
}

// Requests returns every request that reached the fake controller.
func (s *Server) Requests() []Request {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Request(nil), s.reqs...)
}

// ResetRequests clears the request log and the in-flight maximum.
func (s *Server) ResetRequests() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reqs = nil
	s.maxInFlight = 0
}

// MaxInFlight returns the largest number of requests that were in progress at the same time.
func (s *Server) MaxInFlight() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.maxInFlight
}

func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, basePath)
	s.mu.Lock()
	s.reqs = append(s.reqs, Request{Method: r.Method, Path: path, Query: r.URL.Query()})
	h, ok := s.routes[path]
	latency := s.latency
	s.inFlight++
	s.maxInFlight = max(s.maxInFlight, s.inFlight)
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		s.inFlight--
		s.mu.Unlock()
	}()
	if latency > 0 {
		time.Sleep(latency)
	}
	w.Header().Set("Content-Type", "application/json")
	if !strings.HasPrefix(r.URL.Path, basePath+"/") {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	if r.Header.Get("X-API-KEY") != APIKey {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write(ErrorBody(http.StatusUnauthorized, "api.authentication.missing-credentials", path))
		return
	}
	if !ok {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write(ErrorBody(http.StatusNotFound, "api.resource.not-found", path))
		return
	}
	h(w, r)
}
