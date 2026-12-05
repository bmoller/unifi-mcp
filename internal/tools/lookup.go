package tools

import (
	"net/netip"
	"strings"

	"github.com/bmoller/unifi-mcp/internal/unifi"
)

// matches applies the lookup rules of data-model.md § 2.4. mac must already be normalized.
func (l lookup) matches(name, mac, ip string) bool {
	switch {
	case l.mac != "":
		return mac == l.mac
	case l.ip.IsValid():
		a, err := netip.ParseAddr(ip)
		return err == nil && a == l.ip
	default:
		return strings.Contains(strings.ToLower(name), strings.ToLower(l.name))
	}
}

// lookupPage filters items with l, then applies the offset and limit of o to the matches
// (research.md R11). truncated reports that the scan stopped at the scan limit.
func lookupPage[T any](items []T, truncated bool, o unifi.ListOptions, l lookup, keys func(T) (name, mac, ip string)) unifi.Page[T] {
	matched := []T{}
	for _, it := range items {
		if l.matches(keys(it)) {
			matched = append(matched, it)
		}
	}
	data := []T{}
	if o.Offset < len(matched) {
		end := min(o.Offset+o.Limit, len(matched))
		data = matched[o.Offset:end]
	}
	return unifi.Page[T]{
		Offset: int64(o.Offset), Limit: o.Limit, Count: len(data),
		TotalCount: int64(len(matched)), Truncated: truncated, Data: data,
	}
}

// listWithLookup returns one page from list, or a server-side lookup over scan when l is set.
func listWithLookup[T any](
	o unifi.ListOptions, l lookup,
	list func(unifi.ListOptions) (unifi.Page[T], error),
	scan func(filter string) ([]T, bool, error),
	keys func(T) (name, mac, ip string),
) (unifi.Page[T], error) {
	if !l.set {
		return list(o)
	}
	items, truncated, err := scan(o.Filter)
	if err != nil {
		return unifi.Page[T]{}, err
	}
	return lookupPage(items, truncated, o, l, keys), nil
}
