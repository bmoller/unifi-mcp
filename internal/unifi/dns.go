package unifi

import "context"

// DNSPolicy is one DNS policy (data-model.md § 2.10). Type selects which value fields are set.
type DNSPolicy struct {
	ID               string `json:"id"`
	Type             string `json:"type"`
	Enabled          bool   `json:"enabled"`
	Domain           string `json:"domain,omitempty"`
	Origin           string `json:"origin,omitempty"`
	IPv4Address      string `json:"ipv4Address,omitempty"`
	IPv6Address      string `json:"ipv6Address,omitempty"`
	TargetDomain     string `json:"targetDomain,omitempty"`
	MailServerDomain string `json:"mailServerDomain,omitempty"`
	Text             string `json:"text,omitempty"`
	ServerDomain     string `json:"serverDomain,omitempty"`
	IPAddress        string `json:"ipAddress,omitempty"`
	TTLSeconds       *int   `json:"ttlSeconds,omitempty"`
	Priority         *int   `json:"priority,omitempty"`
	Service          string `json:"service,omitempty"`
	Protocol         string `json:"protocol,omitempty"`
	Port             *int   `json:"port,omitempty"`
	Weight           *int   `json:"weight,omitempty"`
}

type dnsPolicyWire struct {
	DNSPolicy
	Metadata entityMetadata `json:"metadata"`
}

func (p *dnsPolicyWire) validate(w *enumWarner) error {
	if err := validateUUID("id", p.ID); err != nil {
		return err
	}
	if err := validateRequired("type", p.Type); err != nil {
		return err
	}
	w.check("dnsPolicy.type", p.Type, "A_RECORD", "AAAA_RECORD", "CNAME_RECORD", "MX_RECORD",
		"TXT_RECORD", "SRV_RECORD", "FORWARD_DOMAIN")
	p.Metadata.check(w, "dnsPolicy.metadata.origin")
	for field, v := range map[string]string{"ipv4Address": p.IPv4Address, "ipv6Address": p.IPv6Address, "ipAddress": p.IPAddress} {
		if err := validateIP(field, v, false); err != nil {
			return err
		}
	}
	return nil
}

func (p dnsPolicyWire) policy() DNSPolicy {
	out := p.DNSPolicy
	out.Origin = p.Metadata.Origin
	return out
}

// ListDNSPolicies returns one page of DNS policies.
func (c *Client) ListDNSPolicies(ctx context.Context, o ListOptions) (Page[DNSPolicy], error) {
	return listPage[dnsPolicyWire](ctx, c, c.sitePath("dns", "policies"), o, dnsPolicyWire.policy)
}
