package unifi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"

	"github.com/bmoller/unifi-mcp/internal/transport"
)

const (
	apiBasePath = "/proxy/network/integration"
	maxBody     = 1 << 20
	maxErrBody  = 64 << 10
	// MaxPageSize is the largest page that the API returns.
	MaxPageSize = 200
	// ScanLimit is the largest number of items that a server-side lookup reads.
	ScanLimit = 1000
	// MinimumVersion is the oldest Network application version that this program supports.
	MinimumVersion = "11.0.104"
)

// Client is a read-only client for one site of the UniFi Network API.
type Client struct {
	http   *http.Client
	base   string
	siteID string
	logger *slog.Logger
	enums  *enumWarner

	versionMu sync.Mutex
	version   string
}

// New returns a client for host and siteID that sends requests with httpClient.
func New(httpClient *http.Client, host, siteID string, logger *slog.Logger) *Client {
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	return &Client{
		http:   httpClient,
		base:   transport.BaseURL(host) + apiBasePath,
		siteID: siteID,
		logger: logger,
		enums:  &enumWarner{logger: logger},
	}
}

// SiteID returns the configured site ID.
func (c *Client) SiteID() string { return c.siteID }

func (c *Client) sitePath(parts ...string) string {
	escaped := make([]string, len(parts))
	for i, p := range parts {
		escaped[i] = url.PathEscape(p)
	}
	return "/v1/sites/" + url.PathEscape(c.siteID) + "/" + strings.Join(escaped, "/")
}

type validator interface {
	validate(*enumWarner) error
}

// get sends one GET request and decodes the response into out. For list endpoints, a 404 on a
// controller older than MinimumVersion becomes CategoryUnsupported.
func (c *Client) get(ctx context.Context, path string, q url.Values, out any, list bool) error {
	u := c.base + path
	if len(q) > 0 {
		u += "?" + q.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil) //nolint:gosec // G704: the host is the operator-configured controller; path segments are escaped
	if err != nil {
		return invalidResponse(err)
	}
	req.Header.Set("Accept", "application/json")
	resp, err := c.http.Do(req) //nolint:gosec // G704: see above
	if err != nil {
		return classifyTransport(err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, maxErrBody))
		e := classifyStatus(resp.StatusCode, body, c.logger)
		if e.Category == CategoryNotFound && list && c.olderThanMinimum(ctx) {
			return NewError(CategoryUnsupported,
				"this controller does not support the request; Network application "+MinimumVersion+" or later is required")
		}
		return e
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
	if err != nil {
		return classifyTransport(err)
	}
	if len(body) > maxBody {
		return invalidResponse(errors.New("response body is larger than 1 MiB"))
	}
	if err := json.Unmarshal(body, out); err != nil {
		return invalidResponse(err)
	}
	if v, ok := out.(validator); ok {
		if err := v.validate(c.enums); err != nil {
			c.logger.Debug("controller response failed validation", "path", path, "reason", err.Error())
			return invalidResponse(err)
		}
	}
	return nil
}

func (c *Client) olderThanMinimum(ctx context.Context) bool {
	v, err := c.applicationVersion(ctx)
	if err != nil {
		return false
	}
	return !versionAtLeast(v, MinimumVersion)
}

func (c *Client) applicationVersion(ctx context.Context) (string, error) {
	c.versionMu.Lock()
	defer c.versionMu.Unlock()
	if c.version != "" {
		return c.version, nil
	}
	info, err := c.GetInfo(ctx)
	if err != nil {
		return "", err
	}
	c.version = info.ApplicationVersion
	return c.version, nil
}

// versionAtLeast compares dotted numeric versions. Non-numeric suffixes are ignored.
func versionAtLeast(v, minimum string) bool {
	a, b := versionParts(v), versionParts(minimum)
	for i := 0; i < len(b); i++ {
		var x int
		if i < len(a) {
			x = a[i]
		}
		if x != b[i] {
			return x > b[i]
		}
	}
	return true
}

func versionParts(v string) []int {
	var out []int
	for _, p := range strings.Split(v, ".") {
		end := 0
		for end < len(p) && p[end] >= '0' && p[end] <= '9' {
			end++
		}
		n, err := strconv.Atoi(p[:end])
		if err != nil {
			break
		}
		out = append(out, n)
		if end < len(p) {
			break
		}
	}
	return out
}

// VersionAtLeast reports whether v is at least MinimumVersion.
func VersionAtLeast(v string) bool { return versionAtLeast(v, MinimumVersion) }

// Page is one page of a list result (data-model.md § 2.1).
type Page[T any] struct {
	Offset     int64 `json:"offset"`
	Limit      int   `json:"limit"`
	Count      int   `json:"count"`
	TotalCount int64 `json:"totalCount"`
	Truncated  bool  `json:"truncated,omitempty"`
	Data       []T   `json:"data"`
}

type apiPage[T any, PT interface {
	*T
	validator
}] struct {
	Offset     int64 `json:"offset"`
	Limit      int   `json:"limit"`
	Count      int   `json:"count"`
	TotalCount int64 `json:"totalCount"`
	Data       []T   `json:"data"`
}

func (p *apiPage[T, PT]) validate(w *enumWarner) error {
	if p.Offset < 0 || p.Limit < 0 || p.Count < 0 || p.TotalCount < 0 {
		return errors.New("page fields must not be negative")
	}
	for i := range p.Data {
		if err := PT(&p.Data[i]).validate(w); err != nil {
			return fmt.Errorf("item %d: %w", i, err)
		}
	}
	return nil
}

// ListOptions selects one page. Filter must be built with FilterEq from validated values only.
type ListOptions struct {
	Offset int
	Limit  int
	Filter string
}

// FilterEq returns the API filter expression property.eq('value'). Callers must pass only
// validated enum values or UUIDs.
func FilterEq(property, value string) string {
	return property + ".eq('" + strings.ReplaceAll(value, "'", "''") + "')"
}

func listQuery(o ListOptions) url.Values {
	q := url.Values{}
	q.Set("offset", strconv.Itoa(o.Offset))
	q.Set("limit", strconv.Itoa(o.Limit))
	if o.Filter != "" {
		q.Set("filter", o.Filter)
	}
	return q
}

func listPage[T any, PT interface {
	*T
	validator
}, O any](ctx context.Context, c *Client, path string, o ListOptions, conv func(T) O) (Page[O], error) {
	var p apiPage[T, PT]
	if err := c.get(ctx, path, listQuery(o), &p, true); err != nil {
		return Page[O]{}, err
	}
	out := Page[O]{Offset: p.Offset, Limit: p.Limit, Count: len(p.Data), TotalCount: p.TotalCount, Data: make([]O, 0, len(p.Data))}
	for _, item := range p.Data {
		out.Data = append(out.Data, conv(item))
	}
	return out, nil
}

// scanAll reads pages until all items or ScanLimit items are read.
func scanAll[T any, PT interface {
	*T
	validator
}, O any](ctx context.Context, c *Client, path, filter string, conv func(T) O) (items []O, truncated bool, err error) {
	items = []O{}
	for offset := 0; offset < ScanLimit; {
		var p apiPage[T, PT]
		o := ListOptions{Offset: offset, Limit: MaxPageSize, Filter: filter}
		if err := c.get(ctx, path, listQuery(o), &p, true); err != nil {
			return nil, false, err
		}
		for _, item := range p.Data {
			if len(items) == ScanLimit {
				return items, true, nil
			}
			items = append(items, conv(item))
		}
		offset += len(p.Data)
		if len(p.Data) == 0 || int64(offset) >= p.TotalCount {
			return items, false, nil
		}
	}
	return items, true, nil
}

func identity[T any](v T) T { return v }
