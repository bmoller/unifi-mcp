package unifi

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/bmoller/unifi-mcp/internal/testutil/fakeunifi"
)

func TestWANs(t *testing.T) {
	c, s := newInventoryClient(t)
	p, err := c.ListWANs(context.Background(), ListOptions{Limit: 1})
	if err != nil {
		t.Fatal(err)
	}
	if p.TotalCount != 2 || p.Data[0].Name != "Internet 1" {
		t.Fatalf("page %+v", p)
	}
	noCanary(t, p)
	all, err := c.ScanWANs(context.Background())
	if err != nil || len(all) != 2 {
		t.Fatalf("all %v, err %v", all, err)
	}
	s.ListItems(fakeunifi.SitePath("wans"), []json.RawMessage{json.RawMessage(`{"id":"x","name":"n"}`)})
	if _, err := c.ScanWANs(context.Background()); category(t, err) != CategoryControllerError {
		t.Fatal("invalid WAN accepted")
	}
	s.ListItems(fakeunifi.SitePath("wans"), []json.RawMessage{json.RawMessage(`{"id":"` + fakeunifi.SwitchID + `"}`)})
	if _, err := c.ScanWANs(context.Background()); category(t, err) != CategoryControllerError {
		t.Fatal("WAN without name accepted")
	}
}
