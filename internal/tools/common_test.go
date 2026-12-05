package tools

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bmoller/unifi-mcp/internal/unifi"
)

type echoArgs struct {
	PageArgs
	LookupArgs
	ID string `json:"id,omitempty"`
}

type echoOut struct {
	Offset int    `json:"offset"`
	Limit  int    `json:"limit"`
	MAC    string `json:"mac,omitempty"`
	IP     string `json:"ip,omitempty"`
	Name   string `json:"name,omitempty"`
}

func addEcho(s *mcp.Server) {
	addTool(s, "echo", "Test tool.", inputSchema[echoArgs](), func(_ context.Context, in echoArgs) (echoOut, error) {
		o, err := in.options()
		if err != nil {
			return echoOut{}, err
		}
		l, err := in.parse()
		if err != nil {
			return echoOut{}, err
		}
		if in.ID != "" {
			if err := requireUUID("id", in.ID); err != nil {
				return echoOut{}, err
			}
		}
		out := echoOut{Offset: o.Offset, Limit: o.Limit, MAC: l.mac, Name: l.name}
		if l.ip.IsValid() {
			out.IP = l.ip.String()
		}
		return out, nil
	})
	addTool(s, "fail", "Test tool.", nil, func(context.Context, struct{}) (echoOut, error) {
		return echoOut{}, errors.New("plain error with internal detail")
	})
	addTool(s, "fail_typed", "Test tool.", nil, func(context.Context, struct{}) (echoOut, error) {
		return echoOut{}, unifi.NewError(unifi.CategoryNotFound, "the requested item does not exist")
	})
}

func TestPagingDefaultsAndBounds(t *testing.T) {
	h := newHarnessWith(t, addEcho)
	var out echoOut
	h.ok(t, "echo", nil, &out)
	if out.Offset != 0 || out.Limit != 50 {
		t.Fatalf("defaults %+v", out)
	}
	h.ok(t, "echo", map[string]any{"offset": 5, "limit": 200}, &out)
	if out.Offset != 5 || out.Limit != 200 {
		t.Fatalf("%+v", out)
	}
	for _, args := range []map[string]any{
		{"limit": 0}, {"limit": 201}, {"offset": -1}, {"limit": "ten"}, {"unknown": 1},
	} {
		if te := h.fails(t, "echo", args); te.Category != "validation" {
			t.Errorf("%v: category %s", args, te.Category)
		}
	}
	if n := len(h.fake.Requests()); n != 0 {
		t.Fatalf("%d controller requests for local validation", n)
	}
}

func TestLookupValidation(t *testing.T) {
	h := newHarnessWith(t, addEcho)
	var out echoOut
	h.ok(t, "echo", map[string]any{"mac": "AA-BB-CC-00-11-22"}, &out)
	if out.MAC != "aa:bb:cc:00:11:22" {
		t.Fatalf("mac %q", out.MAC)
	}
	h.ok(t, "echo", map[string]any{"ip": "fe80::1"}, &out)
	if out.IP != "fe80::1" {
		t.Fatalf("ip %q", out.IP)
	}
	h.ok(t, "echo", map[string]any{"name": "Phone"}, &out)
	if out.Name != "Phone" {
		t.Fatalf("name %q", out.Name)
	}
	for _, args := range []map[string]any{
		{"mac": "aa:bb", "name": "x"},
		{"mac": "zz:bb:cc:00:11:22"},
		{"ip": "10.0.0.256"},
		{"name": strings.Repeat("x", 129)},
		{"id": "not-a-uuid"},
	} {
		if te := h.fails(t, "echo", args); te.Category != "validation" {
			t.Errorf("%v: category %s", args, te.Category)
		}
	}
}

func TestDirectArgumentChecks(t *testing.T) {
	if _, err := (PageArgs{Limit: 500}).options(); err == nil {
		t.Error("limit 500 accepted")
	}
	if _, err := (PageArgs{Offset: -1}).options(); err == nil {
		t.Error("offset -1 accepted")
	}
	if _, err := (LookupArgs{Name: strings.Repeat("é", 129)}).parse(); err == nil {
		t.Error("long name accepted")
	}
	if requireEnum("type", "", "A") != nil || requireEnum("type", "A", "A") != nil || requireEnum("type", "B", "A") == nil {
		t.Error("requireEnum")
	}
}

func TestErrorResults(t *testing.T) {
	h := newHarnessWith(t, addEcho)
	te := h.fails(t, "fail", nil)
	if te.Category != "controller_error" || strings.Contains(te.Message, "internal detail") {
		t.Fatalf("plain error: %+v", te)
	}
	te = h.fails(t, "fail_typed", nil)
	if te.Category != "not_found" || te.Message != "the requested item does not exist" {
		t.Fatalf("typed error: %+v", te)
	}
}

func TestEchoAnnotations(t *testing.T) {
	h := newHarnessWith(t, addEcho)
	res, err := h.session.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range res.Tools {
		checkAnnotations(t, tool)
	}
}

func TestInputSchemaPanicsOnBadType(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("no panic")
		}
	}()
	inputSchema[chan int]()
}
