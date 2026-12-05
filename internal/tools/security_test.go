package tools

import (
	"context"
	"encoding/json"
	"net/http"
	"regexp"
	"strings"
	"testing"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bmoller/unifi-mcp/internal/testutil/fakeunifi"
)

// toolCase is one registered tool with valid arguments for the fake controller.
type toolCase struct {
	name string
	args map[string]any
}

// toolCases lists every registered tool. Each story phase adds its tools here.
var toolCases []toolCase

var secretName = regexp.MustCompile(`(?i)pass|secret|psk|presharedkey|password|token|apikey`)

func checkAnnotations(t *testing.T, tool *mcp.Tool) {
	t.Helper()
	a := tool.Annotations
	if a == nil || !a.ReadOnlyHint || a.DestructiveHint == nil || *a.DestructiveHint ||
		!a.IdempotentHint || a.OpenWorldHint == nil || *a.OpenWorldHint {
		t.Errorf("%s: annotations %+v", tool.Name, a)
	}
}

func schemaOf(t *testing.T, v any) *jsonschema.Schema {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var s jsonschema.Schema
	if err := json.Unmarshal(b, &s); err != nil {
		t.Fatal(err)
	}
	return &s
}

func walkPropertyNames(s *jsonschema.Schema, visit func(string)) {
	if s == nil {
		return
	}
	for name, p := range s.Properties {
		visit(name)
		walkPropertyNames(p, visit)
	}
	walkPropertyNames(s.Items, visit)
	walkPropertyNames(s.AdditionalProperties, visit)
	for _, d := range s.Defs {
		walkPropertyNames(d, visit)
	}
	for _, d := range s.Definitions {
		walkPropertyNames(d, visit)
	}
	for _, list := range [][]*jsonschema.Schema{s.AnyOf, s.OneOf, s.AllOf} {
		for _, x := range list {
			walkPropertyNames(x, visit)
		}
	}
}

func TestEveryToolIsListedAndCovered(t *testing.T) {
	h := newHarness(t)
	res, err := h.session.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	covered := map[string]bool{}
	for _, c := range toolCases {
		covered[c.name] = true
	}
	listed := map[string]bool{}
	for _, tool := range res.Tools {
		listed[tool.Name] = true
		if !covered[tool.Name] {
			t.Errorf("tool %s has no entry in toolCases", tool.Name)
		}
		checkAnnotations(t, tool)
		in := schemaOf(t, tool.InputSchema)
		if in.AdditionalProperties == nil || in.AdditionalProperties.Not == nil {
			t.Errorf("%s: input schema allows additional properties", tool.Name)
		}
		if tool.OutputSchema == nil {
			t.Errorf("%s: no output schema", tool.Name)
		}
		walkPropertyNames(schemaOf(t, tool.OutputSchema), func(name string) {
			if secretName.MatchString(name) {
				t.Errorf("%s: output schema property %q looks like a secret", tool.Name, name)
			}
		})
		if strings.TrimSpace(tool.Description) == "" {
			t.Errorf("%s: no description", tool.Name)
		}
	}
	for name := range covered {
		if !listed[name] {
			t.Errorf("toolCases entry %s is not a registered tool", name)
		}
	}
}

func TestEveryToolReadOnlyValidAndCanaryFree(t *testing.T) {
	h := newHarness(t)
	res, err := h.session.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	schemas := map[string]*jsonschema.Resolved{}
	for _, tool := range res.Tools {
		r, err := schemaOf(t, tool.OutputSchema).Resolve(nil)
		if err != nil {
			t.Fatalf("%s: output schema: %v", tool.Name, err)
		}
		schemas[tool.Name] = r
	}
	for _, c := range toolCases {
		t.Run(c.name, func(t *testing.T) {
			h.fake.ResetRequests()
			out := h.call(t, c.name, c.args)
			if out.IsError {
				t.Fatalf("failed: %s", contentText(out))
			}
			b, _ := json.Marshal(out)
			for _, canary := range fakeunifi.Canaries() {
				if strings.Contains(string(b), canary) {
					t.Errorf("output contains canary %q", canary)
				}
			}
			var v any
			sc, _ := json.Marshal(out.StructuredContent)
			_ = json.Unmarshal(sc, &v)
			if err := schemas[c.name].Validate(v); err != nil {
				t.Errorf("output does not match schema: %v", err)
			}
			if len(h.fake.Requests()) == 0 {
				t.Error("no controller request")
			}
			for _, r := range h.fake.Requests() {
				if r.Method != http.MethodGet {
					t.Errorf("%s %s reached the controller", r.Method, r.Path)
				}
			}
		})
	}
	for _, canary := range fakeunifi.Canaries() {
		if strings.Contains(h.logs.String(), canary) {
			t.Errorf("debug log contains canary %q", canary)
		}
	}
}
