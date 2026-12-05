package tools

import (
	"testing"

	"github.com/bmoller/unifi-mcp/internal/unifi"
)

func init() {
	toolCases = append(toolCases, toolCase{"list_dns_policies", nil})
}

func TestListDNSPolicies(t *testing.T) {
	h := newHarness(t)
	var p unifi.Page[unifi.DNSPolicy]
	h.ok(t, "list_dns_policies", nil, &p)
	if p.TotalCount != 7 {
		t.Fatalf("page %+v", p)
	}
	by := map[string]unifi.DNSPolicy{}
	for _, d := range p.Data {
		by[d.Type] = d
	}
	if a := by["A_RECORD"]; a.IPv4Address != "192.168.1.5" || *a.TTLSeconds != 300 || a.Origin != "USER_DEFINED" {
		t.Fatalf("A %+v", a)
	}
	if srv := by["SRV_RECORD"]; srv.ServerDomain == "" || *srv.Port != 5060 || *srv.Weight != 5 || srv.Protocol != "_tcp" || srv.Service != "_sip" {
		t.Fatalf("SRV %+v", srv)
	}
	if mx := by["MX_RECORD"]; mx.MailServerDomain == "" || *mx.Priority != 10 || mx.TTLSeconds != nil {
		t.Fatalf("MX %+v", mx)
	}
	if fwd := by["FORWARD_DOMAIN"]; fwd.IPAddress != "10.0.0.53" {
		t.Fatalf("forward %+v", fwd)
	}
	if by["TXT_RECORD"].Text == "" || by["CNAME_RECORD"].TargetDomain == "" || by["AAAA_RECORD"].IPv6Address != "fd00::5" {
		t.Fatalf("records %+v", by)
	}
}
