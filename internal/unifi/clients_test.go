package unifi

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/bmoller/unifi-mcp/internal/testutil/fakeunifi"
)

func TestListClientsFlattensTypes(t *testing.T) {
	c, _ := newInventoryClient(t)
	p, err := c.ListClients(context.Background(), ListOptions{Limit: 50})
	if err != nil {
		t.Fatal(err)
	}
	if p.TotalCount != 5 || p.Count != 5 {
		t.Fatalf("page %+v", p)
	}
	byType := map[string]ConnectedClient{}
	for _, cl := range p.Data {
		byType[cl.Type] = cl
	}
	wired := byType["WIRED"]
	if wired.MACAddress != "aa:bb:cc:00:11:22" || wired.UplinkDeviceID != fakeunifi.SwitchID || wired.AccessType != "DEFAULT" {
		t.Fatalf("wired %+v", wired)
	}
	if w := byType["WIRELESS"]; w.MACAddress == "" || w.AccessType == "" {
		t.Fatalf("wireless %+v", w)
	}
	vpn := byType["VPN"]
	if vpn.MACAddress != "" || vpn.UplinkDeviceID != "" || vpn.IPAddress != "10.8.0.2" {
		t.Fatalf("vpn %+v", vpn)
	}
	if tp := byType["TELEPORT"]; tp.ConnectedAt != "" || tp.Name != "Travel Laptop" {
		t.Fatalf("teleport %+v", tp)
	}
	noCanary(t, p)
}

func TestGetClient(t *testing.T) {
	c, _ := newInventoryClient(t)
	cl, err := c.GetClient(context.Background(), fakeunifi.VPNClientID)
	if err != nil {
		t.Fatal(err)
	}
	if cl.Type != "VPN" || cl.UplinkDeviceID != "" {
		t.Fatalf("client %+v", cl)
	}
	noCanary(t, cl)
	_, err = c.GetClient(context.Background(), fakeunifi.MissingID)
	if got := category(t, err); got != CategoryNotFound {
		t.Fatalf("category %s", got)
	}
}

func TestScanClients(t *testing.T) {
	c, _ := newInventoryClient(t)
	items, truncated, err := c.ScanClients(context.Background(), FilterEq("type", "WIRELESS"))
	if err != nil || truncated || len(items) != 2 {
		t.Fatalf("items %d, truncated %v, err %v", len(items), truncated, err)
	}
}

func TestCountClientsByType(t *testing.T) {
	c, s := newInventoryClient(t)
	n, err := c.CountClientsByType(context.Background(), "WIRELESS")
	if err != nil || n != 2 {
		t.Fatalf("n %d, err %v", n, err)
	}
	q := s.Requests()[0].Query
	if q.Get("limit") != "0" || q.Get("filter") != "type.eq('WIRELESS')" {
		t.Fatalf("query %v", q)
	}
}

func TestClientValidation(t *testing.T) {
	cases := map[string]string{
		"bad id":          `{"type":"VPN","id":"x","name":"n","access":{"type":"DEFAULT"}}`,
		"no type":         `{"id":"` + fakeunifi.VPNClientID + `","name":"n","access":{}}`,
		"no name":         `{"type":"VPN","id":"` + fakeunifi.VPNClientID + `","access":{}}`,
		"bad ip":          `{"type":"VPN","id":"` + fakeunifi.VPNClientID + `","name":"n","ipAddress":"x","access":{}}`,
		"bad time":        `{"type":"VPN","id":"` + fakeunifi.VPNClientID + `","name":"n","connectedAt":"x","access":{}}`,
		"wired no mac":    `{"type":"WIRED","id":"` + fakeunifi.VPNClientID + `","name":"n","uplinkDeviceId":"` + fakeunifi.SwitchID + `","access":{}}`,
		"wired no uplink": `{"type":"WIRED","id":"` + fakeunifi.VPNClientID + `","name":"n","macAddress":"aa:bb:cc:dd:ee:ff","access":{}}`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			c, s := newTestClient(t)
			s.JSON(fakeunifi.SitePath("clients", fakeunifi.VPNClientID), http.StatusOK, []byte(body))
			_, err := c.GetClient(context.Background(), fakeunifi.VPNClientID)
			if got := category(t, err); got != CategoryControllerError {
				t.Fatalf("category %s", got)
			}
		})
	}
}

func TestUnknownClientTypeKept(t *testing.T) {
	c, s := newTestClient(t)
	item := `{"type":"SATELLITE","id":"` + fakeunifi.VPNClientID + `","name":"n","macAddress":"zz","access":{"type":"DEFAULT"}}`
	s.ListItems(fakeunifi.SitePath("clients"), []json.RawMessage{json.RawMessage(item)})
	p, err := c.ListClients(context.Background(), ListOptions{Limit: 5})
	if err != nil {
		t.Fatal(err)
	}
	if p.Data[0].Type != "SATELLITE" || p.Data[0].MACAddress != "" {
		t.Fatalf("client %+v", p.Data[0])
	}
}
