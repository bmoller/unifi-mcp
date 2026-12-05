package tools

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"sync"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bmoller/unifi-mcp/internal/testutil/fakeunifi"
	"github.com/bmoller/unifi-mcp/internal/unifi"
)

type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

type harness struct {
	fake    *fakeunifi.Server
	session *mcp.ClientSession
	logs    *syncBuffer
}

func newHarness(t *testing.T) *harness {
	return newHarnessWith(t, nil)
}

// newHarnessWith starts the server with the fake controller and all fixtures. extra may add
// tools before the client connects.
func newHarnessWith(t *testing.T, extra func(*mcp.Server)) *harness {
	t.Helper()
	fake := fakeunifi.New(t)
	installFixtures(t, fake)
	logs := &syncBuffer{}
	logger := slog.New(slog.NewTextHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	client := unifi.New(fake.HTTPClient(), fake.Host(), fakeunifi.SiteID, logger)
	srv := NewServer(Deps{Client: client, SiteName: "Default", Logger: logger}, "test")
	if extra != nil {
		extra(srv)
	}
	st, ct := mcp.NewInMemoryTransports()
	ctx := context.Background()
	ss, err := srv.Connect(ctx, st, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ss.Close() })
	c := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "v0"}, nil)
	cs, err := c.Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cs.Close() })
	return &harness{fake: fake, session: cs, logs: logs}
}

func (h *harness) call(t *testing.T, name string, args map[string]any) *mcp.CallToolResult {
	t.Helper()
	if args == nil {
		args = map[string]any{}
	}
	res, err := h.session.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return res
}

// ok calls the tool, requires success, and decodes the structured content into out.
func (h *harness) ok(t *testing.T, name string, args map[string]any, out any) {
	t.Helper()
	res := h.call(t, name, args)
	if res.IsError {
		t.Fatalf("%s(%v) failed: %s", name, args, contentText(res))
	}
	b, err := json.Marshal(res.StructuredContent)
	if err != nil {
		t.Fatal(err)
	}
	if out != nil {
		if err := json.Unmarshal(b, out); err != nil {
			t.Fatal(err)
		}
	}
}

// fails calls the tool, requires a tool error, and returns its category.
func (h *harness) fails(t *testing.T, name string, args map[string]any) ToolError {
	t.Helper()
	res := h.call(t, name, args)
	if !res.IsError {
		t.Fatalf("%s(%v) succeeded, want error", name, args)
	}
	var te ToolError
	b, _ := json.Marshal(res.StructuredContent)
	if err := json.Unmarshal(b, &te); err != nil || te.Category == "" {
		t.Fatalf("%s: error without structured content: %s", name, contentText(res))
	}
	return te
}

func contentText(res *mcp.CallToolResult) string {
	var s string
	for _, c := range res.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			s += tc.Text
		}
	}
	return s
}

// installFixtures registers the fixture routes that every tool test uses.
func installFixtures(t *testing.T, fake *fakeunifi.Server) {
	t.Helper()
	for _, f := range fixtureInstallers {
		f(fake)
	}
}

// fixtureInstallers is extended by the test file of each tool group.
var fixtureInstallers []func(*fakeunifi.Server)
