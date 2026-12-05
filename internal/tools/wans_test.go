package tools

import (
	"testing"

	"github.com/bmoller/unifi-mcp/internal/unifi"
)

func init() {
	toolCases = append(toolCases, toolCase{"list_wans", nil})
}

func TestListWANs(t *testing.T) {
	h := newHarness(t)
	var p unifi.Page[unifi.WAN]
	h.ok(t, "list_wans", nil, &p)
	if p.TotalCount != 2 || p.Data[1].Name != "Internet 2" {
		t.Fatalf("page %+v", p)
	}
	h.wantValidation(t, "list_wans", map[string]any{"offset": -5})
}
