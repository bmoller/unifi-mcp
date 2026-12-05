package main

import (
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"testing"
)

func TestHelp(t *testing.T) {
	cases := map[string][]string{
		"program short": {"-h"},
		"program long":  {"--help"},
		"serve short":   {"serve", "-h"},
		"serve long":    {"serve", "--help"},
		"setup short":   {"setup", "-h"},
		"setup long":    {"setup", "--help"},
		"version short": {"version", "-h"},
		"version long":  {"version", "--help"},
	}
	for name, args := range cases {
		t.Run(name, func(t *testing.T) {
			ta := newTestApp("")
			if code := ta.run(args); code != exitOK {
				t.Fatalf("exit %d: %s", code, ta.errOut)
			}
			if !strings.Contains(ta.out.String(), "Usage: unifi-mcp") {
				t.Fatalf("no usage: %q", ta.out)
			}
		})
	}
}

func TestVersion(t *testing.T) {
	for _, args := range [][]string{{"-V"}, {"--version"}, {"version"}} {
		ta := newTestApp("")
		if code := ta.run(args); code != exitOK {
			t.Fatalf("%v: exit %d", args, code)
		}
		out := ta.out.String()
		if !strings.Contains(out, "unifi-mcp "+programVersion()) || !strings.Contains(out, runtime.Version()) || !strings.Contains(out, "11.0.104") {
			t.Fatalf("%v: %q", args, out)
		}
	}
}

func TestUsageErrors(t *testing.T) {
	for _, args := range [][]string{
		nil, {"--bogus"}, {"bogus"}, {"serve", "--bogus"}, {"serve", "extra"}, {"serve", "--log-level", "loud"},
		{"setup", "--bogus"}, {"setup", "extra"}, {"version", "--bogus"}, {"version", "extra"},
		{"setup", "--pin", "nope"}, {"setup", "--host", "https://x"},
		{"setup", "-p", "sha256//" + strings.Repeat("A", 43) + "=", "-p", "sha256//" + strings.Repeat("B", 43) + "=", "-p", "sha256//" + strings.Repeat("C", 43) + "="},
	} {
		ta := newTestApp("")
		if code := ta.run(args); code != exitUsage {
			t.Errorf("%v: exit %d, want %d", args, code, exitUsage)
		}
		if ta.errOut.Len() == 0 {
			t.Errorf("%v: no message on standard error", args)
		}
	}
}

func TestConfigFlag(t *testing.T) {
	path := filepath.Join(t.TempDir(), "custom.json")
	for _, flag := range []string{"-c", "--config"} {
		ta := newTestApp("")
		if code := ta.run([]string{flag, path, "serve"}); code != exitFailure {
			t.Fatalf("exit %d", code)
		}
		if !strings.Contains(ta.errOut.String(), "custom.json") {
			t.Fatalf("config path not used: %s", ta.errOut)
		}
	}
}

func TestConfigDirectoryUnavailable(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("HOME", "")
	ta := newTestApp("")
	if code := ta.run([]string{"serve"}); code != exitFailure {
		t.Fatalf("exit %d", code)
	}
}

func TestResolveVersion(t *testing.T) {
	tagged := &debug.BuildInfo{Main: debug.Module{Version: "v1.2.3"}}
	devel := &debug.BuildInfo{Main: debug.Module{Version: "(devel)"}}
	cases := map[string]struct {
		override string
		info     *debug.BuildInfo
		ok       bool
		want     string
	}{
		"override wins":        {"v9.9.9", tagged, true, "v9.9.9"},
		"module version":       {"", tagged, true, "v1.2.3"},
		"devel build":          {"", devel, true, "dev"},
		"empty module version": {"", &debug.BuildInfo{}, true, "dev"},
		"no build info":        {"", nil, false, "dev"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			if got := resolveVersion(c.override, c.info, c.ok); got != c.want {
				t.Fatalf("got %q, want %q", got, c.want)
			}
		})
	}
}
