package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"time"
	"unicode/utf8"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bmoller/unifi-mcp/internal/unifi"
)

const (
	toolDeadline = 20 * time.Second
	defaultLimit = 50
	maxNameQuery = 128
)

// ToolError is the structured content of a failed tool call (data-model.md § 2.12).
type ToolError struct {
	Category string `json:"category"`
	Message  string `json:"message"`
}

func falsePtr() *bool { f := false; return &f }

func readOnly() *mcp.ToolAnnotations {
	return &mcp.ToolAnnotations{
		ReadOnlyHint:    true,
		DestructiveHint: falsePtr(),
		IdempotentHint:  true,
		OpenWorldHint:   falsePtr(),
	}
}

// PageArgs are the paging arguments of list tools.
type PageArgs struct {
	Offset int `json:"offset,omitempty" jsonschema:"Number of items to skip. Default 0."`
	Limit  int `json:"limit,omitempty" jsonschema:"Maximum number of items to return, 1 to 200. Default 50."`
}

func (p PageArgs) options() (unifi.ListOptions, error) {
	limit := p.Limit
	if limit == 0 {
		limit = defaultLimit
	}
	if p.Offset < 0 {
		return unifi.ListOptions{}, validationError("offset must be 0 or more")
	}
	if limit < 1 || limit > unifi.MaxPageSize {
		return unifi.ListOptions{}, validationError("limit must be from 1 to 200")
	}
	return unifi.ListOptions{Offset: p.Offset, Limit: limit}, nil
}

// LookupArgs are the server-side lookup filters of list tools. At most one may be set.
type LookupArgs struct {
	MAC  string `json:"mac,omitempty" jsonschema:"Return items with this MAC address. Separators and letter case are ignored."`
	IP   string `json:"ip,omitempty" jsonschema:"Return items with this exact IP address."`
	Name string `json:"name,omitempty" jsonschema:"Return items whose name contains this text, ignoring letter case."`
}

type lookup struct {
	mac  string
	ip   netip.Addr
	name string
	set  bool
}

func (l LookupArgs) parse() (lookup, error) {
	n := 0
	for _, v := range []string{l.MAC, l.IP, l.Name} {
		if v != "" {
			n++
		}
	}
	if n > 1 {
		return lookup{}, validationError("use at most one of mac, ip, and name")
	}
	var out lookup
	switch {
	case l.MAC != "":
		m, ok := unifi.NormalizeMAC(l.MAC)
		if !ok {
			return out, validationError("mac must be 12 hexadecimal digits, optionally separated by : or -")
		}
		out.mac, out.set = m, true
	case l.IP != "":
		a, err := netip.ParseAddr(l.IP)
		if err != nil {
			return out, validationError("ip must be an IPv4 or IPv6 address")
		}
		out.ip, out.set = a, true
	case l.Name != "":
		if utf8.RuneCountInString(l.Name) > maxNameQuery {
			return out, validationError("name must be from 1 to 128 characters")
		}
		out.name, out.set = l.Name, true
	}
	return out, nil
}

func requireUUID(field, v string) error {
	if !unifi.IsUUID(v) {
		return validationError(field + " must be a UUID")
	}
	return nil
}

func validationError(msg string) error {
	return unifi.NewError(unifi.CategoryValidation, msg)
}

func requireEnum(field, v string, allowed ...string) error {
	if v == "" {
		return nil
	}
	for _, a := range allowed {
		if v == a {
			return nil
		}
	}
	return validationError(fmt.Sprintf("%s must be one of %v", field, allowed))
}

// errorResult converts err to a tool result with structured ToolError content.
func errorResult(err error) *mcp.CallToolResult {
	te := ToolError{Category: string(unifi.CategoryControllerError), Message: "the request failed"}
	var ue *unifi.Error
	if errors.As(err, &ue) {
		te = ToolError{Category: string(ue.Category), Message: ue.Message}
	}
	text, _ := json.Marshal(te)
	return &mcp.CallToolResult{
		IsError:           true,
		StructuredContent: te,
		Content:           []mcp.Content{&mcp.TextContent{Text: string(text)}},
	}
}

// addTool registers a read-only tool. fn errors become structured tool errors.
func addTool[In, Out any](s *mcp.Server, name, description string, schema *jsonschema.Schema, fn func(context.Context, In) (Out, error)) {
	tool := &mcp.Tool{Name: name, Description: description, Annotations: readOnly()}
	if schema != nil {
		tool.InputSchema = schema
	}
	mcp.AddTool(s, tool, func(ctx context.Context, _ *mcp.CallToolRequest, in In) (*mcp.CallToolResult, Out, error) {
		ctx, cancel := context.WithTimeout(ctx, toolDeadline)
		defer cancel()
		out, err := fn(ctx, in)
		if err != nil {
			var zero Out
			return errorResult(err), zero, nil
		}
		return nil, out, nil
	})
}

// inputSchema infers the schema of T and adds paging bounds to offset and limit.
func inputSchema[T any]() *jsonschema.Schema {
	s, err := jsonschema.For[T](nil)
	if err != nil {
		panic(fmt.Sprintf("input schema for %T: %v", *new(T), err))
	}
	if p, ok := s.Properties["offset"]; ok {
		p.Minimum = floatPtr(0)
		p.Default = json.RawMessage("0")
	}
	if p, ok := s.Properties["limit"]; ok {
		p.Minimum = floatPtr(1)
		p.Maximum = floatPtr(unifi.MaxPageSize)
		p.Default = json.RawMessage(fmt.Sprint(defaultLimit))
	}
	if p, ok := s.Properties["name"]; ok {
		p.MinLength = intPtr(1)
		p.MaxLength = intPtr(maxNameQuery)
	}
	return s
}

func floatPtr(f float64) *float64 { return &f }
func intPtr(i int) *int           { return &i }

// validationErrors gives SDK argument-validation failures the same structured content as other
// tool errors.
func validationErrors(next mcp.MethodHandler) mcp.MethodHandler {
	return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
		res, err := next(ctx, method, req)
		if method != "tools/call" || err != nil {
			return res, err
		}
		r, ok := res.(*mcp.CallToolResult)
		if !ok || !r.IsError || r.StructuredContent != nil {
			return res, err
		}
		msg := "invalid arguments"
		if len(r.Content) > 0 {
			if tc, ok := r.Content[0].(*mcp.TextContent); ok && tc.Text != "" {
				msg = tc.Text
			}
		}
		te := ToolError{Category: string(unifi.CategoryValidation), Message: msg}
		text, _ := json.Marshal(te)
		r.StructuredContent = te
		r.Content = []mcp.Content{&mcp.TextContent{Text: string(text)}}
		return r, nil
	}
}

// addListTool registers a list tool that takes only the paging arguments.
func addListTool[T any](s *mcp.Server, name, description string, list func(context.Context, unifi.ListOptions) (unifi.Page[T], error)) {
	addTool(s, name, description, inputSchema[PageArgs](),
		func(ctx context.Context, in PageArgs) (unifi.Page[T], error) {
			o, err := in.options()
			if err != nil {
				return unifi.Page[T]{}, err
			}
			return list(ctx, o)
		})
}

// pagingNote is appended to the description of every list tool.
const pagingNote = " Paged with offset (default 0) and limit (default 50, maximum 200). Does not change the network."
