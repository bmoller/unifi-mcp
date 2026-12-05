package unifi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/bmoller/unifi-mcp/internal/transport"
)

type errorFixture struct {
	Case       string          `json:"case"`
	HTTPStatus int             `json:"httpStatus"`
	Body       json.RawMessage `json:"body"`
}

// Expected categories for the probe cases (research.md R17). Update after each probe run.
// limit-above-maximum is absent: the controller caps limit at 200 and returns HTTP 200.
var wantProbeCategory = map[string]Category{
	"no-api-key":       CategoryAuthentication,
	"wrong-api-key":    CategoryAuthentication,
	"malformed-uuid":   CategoryValidation,
	"unknown-uuid":     CategoryNotFound,
	"bad-filter":       CategoryValidation,
	"unknown-endpoint": CategoryNotFound,
}

func TestClassifyProbeFixtures(t *testing.T) {
	files, err := filepath.Glob("testdata/errors/*.json")
	if err != nil || len(files) == 0 {
		t.Fatalf("no error fixtures: %v", err)
	}
	seen := map[string]bool{}
	for _, f := range files {
		raw, err := os.ReadFile(f) //nolint:gosec // test fixture path
		if err != nil {
			t.Fatal(err)
		}
		var fx errorFixture
		if err := json.Unmarshal(raw, &fx); err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		if fx.Case == "limit-above-maximum" {
			var page struct {
				Limit int `json:"limit"`
			}
			_ = json.Unmarshal(fx.Body, &page)
			if fx.HTTPStatus != 200 || page.Limit != MaxPageSize {
				t.Errorf("%s: HTTP %d, limit %d; want HTTP 200 with limit capped at %d",
					fx.Case, fx.HTTPStatus, page.Limit, MaxPageSize)
			}
			seen[fx.Case] = true
			continue
		}
		want, ok := wantProbeCategory[fx.Case]
		if !ok {
			t.Errorf("%s: no expected category for case %q", f, fx.Case)
			continue
		}
		seen[fx.Case] = true
		got := classifyStatus(fx.HTTPStatus, fx.Body, slog.New(slog.DiscardHandler))
		if got.Category != want {
			t.Errorf("%s: category %s, want %s", fx.Case, got.Category, want)
		}
	}
	for c := range wantProbeCategory {
		if !seen[c] {
			t.Errorf("no fixture for probe case %q", c)
		}
	}
	if !seen["limit-above-maximum"] {
		t.Error(`no fixture for probe case "limit-above-maximum"`)
	}
}

func TestClassifyStatusTable(t *testing.T) {
	cases := []struct {
		status int
		code   string
		want   Category
	}{
		{401, "", CategoryAuthentication},
		{400, "api.authentication.missing-credentials", CategoryAuthentication},
		{403, "", CategoryAuthorization},
		{400, "api.request.invalid", CategoryValidation},
		{422, "", CategoryValidation},
		{404, "", CategoryNotFound},
		{429, "", CategoryControllerError},
		{500, "", CategoryControllerError},
		{502, "", CategoryControllerError},
		{418, "", CategoryControllerError},
	}
	for _, tc := range cases {
		body := fmt.Sprintf(`{"statusCode":%d,"code":%q,"message":"SECRET-MESSAGE"}`, tc.status, tc.code)
		got := classifyStatus(tc.status, []byte(body), slog.New(slog.DiscardHandler))
		if got.Category != tc.want {
			t.Errorf("%d %q: %s, want %s", tc.status, tc.code, got.Category, tc.want)
		}
		if strings.Contains(got.Message, "SECRET-MESSAGE") {
			t.Errorf("%d: controller message leaked", tc.status)
		}
	}
}

func TestClassifyStatusTolerantDecoding(t *testing.T) {
	for _, body := range []string{
		`{"statusCode":"400","code":"api.authentication.x"}`,
		`{"statusCode":400,"code":"api.authentication.x"}`,
		`{"statusCode":400,"code":12}`,
		`not json`,
		``,
	} {
		got := classifyStatus(400, []byte(body), slog.New(slog.DiscardHandler))
		if strings.Contains(body, "api.authentication") && got.Category != CategoryAuthentication {
			t.Errorf("%s: %s", body, got.Category)
		}
		if !strings.Contains(body, "api.authentication") && got.Category != CategoryValidation {
			t.Errorf("%s: %s", body, got.Category)
		}
	}
}

func TestClassifyStatusLogsCodeAndRequestIDOnly(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug}))
	_ = classifyStatus(404, []byte(`{"code":"api.x","message":"MSG-TEXT","requestId":"rid-1"}`), logger)
	if !strings.Contains(buf.String(), "api.x") || !strings.Contains(buf.String(), "rid-1") {
		t.Fatalf("log lacks code or requestId: %s", buf.String())
	}
	if strings.Contains(buf.String(), "MSG-TEXT") {
		t.Fatal("log contains controller message")
	}
}

func TestClassifyTransport(t *testing.T) {
	pe := &transport.PinMismatchError{Presented: transport.Pin{1}, Expected: []transport.Pin{{2}}}
	cases := []struct {
		err  error
		want Category
		msg  string
	}{
		{pe, CategoryConnection, transport.Pin{1}.String()},
		{fmt.Errorf("wrap: %w", transport.ErrMethodNotAllowed), CategoryControllerError, "read requests"},
		{context.DeadlineExceeded, CategoryConnection, "in time"},
		{context.Canceled, CategoryConnection, "cancelled"},
		{errors.New("dial tcp: refused"), CategoryConnection, "cannot connect"},
	}
	for _, tc := range cases {
		got := classifyTransport(tc.err)
		if got.Category != tc.want || !strings.Contains(got.Message, tc.msg) {
			t.Errorf("%v: %s %q", tc.err, got.Category, got.Message)
		}
		if !errors.Is(got, tc.err) {
			t.Errorf("%v: Unwrap lost the cause", tc.err)
		}
	}
	if NewError(CategoryNotFound, "x").Error() != "x" {
		t.Error("Error()")
	}
	if invalidResponse(errors.New("e")).Category != CategoryControllerError {
		t.Error("invalidResponse")
	}
}
