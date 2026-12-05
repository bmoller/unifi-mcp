package unifi

import (
	"bytes"
	"fmt"
	"log/slog"
	"strings"
	"testing"
)

// The UUID in these tests is the default-site ID that is the same on every console; see
// fakeunifi.SiteID.
func TestIsUUID(t *testing.T) {
	if !IsUUID("88f7af54-98f8-306a-a1c7-c9349722b1f6") || !IsUUID("88F7AF54-98F8-306A-A1C7-C9349722B1F6") {
		t.Fatal("valid UUID rejected")
	}
	for _, s := range []string{"", "default", "88f7af54-98f8-306a-a1c7-c9349722b1f", "88f7af5498f8306aa1c7c9349722b1f6", "../../v1/x"} {
		if IsUUID(s) {
			t.Errorf("IsUUID(%q) = true", s)
		}
	}
}

func TestNormalizeMAC(t *testing.T) {
	for _, in := range []string{"AA:BB:CC:00:11:22", "aa-bb-cc-00-11-22", "aabbcc001122", "AABBCC001122"} {
		got, ok := NormalizeMAC(in)
		if !ok || got != "aa:bb:cc:00:11:22" {
			t.Errorf("NormalizeMAC(%q) = %q, %v", in, got, ok)
		}
	}
	for _, in := range []string{"", "aa:bb:cc:00:11", "zz:bb:cc:00:11:22", "aa.bb.cc.00.11.22", "aa:bb:cc:00:11:22:33"} {
		if _, ok := NormalizeMAC(in); ok {
			t.Errorf("NormalizeMAC(%q) accepted", in)
		}
	}
}

func TestFieldValidators(t *testing.T) {
	if validateUUID("id", "x") == nil || validateUUID("id", "88f7af54-98f8-306a-a1c7-c9349722b1f6") != nil {
		t.Error("validateUUID")
	}
	if validateOptionalUUID("id", "") != nil || validateOptionalUUID("id", "x") == nil {
		t.Error("validateOptionalUUID")
	}
	if validateRequired("name", "") == nil || validateRequired("name", "a") != nil {
		t.Error("validateRequired")
	}
	if validateIP("ip", "", false) != nil || validateIP("ip", "", true) == nil || validateIP("ip", "10.0.0.1", true) != nil ||
		validateIP("ip", "fe80::1", true) != nil || validateIP("ip", "10.0.0.256", true) == nil {
		t.Error("validateIP")
	}
	m := "AA-BB-CC-00-11-22"
	if normalizeMACField("mac", &m, true) != nil || m != "aa:bb:cc:00:11:22" {
		t.Error("normalizeMACField")
	}
	empty := ""
	if normalizeMACField("mac", &empty, false) != nil || normalizeMACField("mac", &empty, true) == nil {
		t.Error("normalizeMACField empty")
	}
	if validateTime("t", "") != nil || validateTime("t", "2026-12-05T01:02:03Z") != nil || validateTime("t", "yesterday") == nil {
		t.Error("validateTime")
	}
}

func TestEnumWarnerWarnsOnce(t *testing.T) {
	var buf bytes.Buffer
	w := &enumWarner{logger: slog.New(slog.NewTextHandler(&buf, nil))}
	w.check("state", "ONLINE", "ONLINE", "OFFLINE")
	w.check("state", "")
	w.check("state", "NEW_STATE", "ONLINE")
	w.check("state", "NEW_STATE", "ONLINE")
	if n := strings.Count(buf.String(), "NEW_STATE"); n != 1 {
		t.Fatalf("%d warnings, want 1: %s", n, buf.String())
	}
	(&enumWarner{}).check("state", "X", "Y")
}

func TestEnumWarnerBounded(t *testing.T) {
	var logs bytes.Buffer
	w := &enumWarner{logger: slog.New(slog.NewTextHandler(&logs, nil))}
	for i := range maxEnumWarnings + 50 {
		w.check("f", fmt.Sprintf("value-%d", i))
	}
	if len(w.seen) != maxEnumWarnings {
		t.Fatalf("%d entries", len(w.seen))
	}
	logs.Reset()
	w = &enumWarner{logger: slog.New(slog.NewTextHandler(&logs, nil))}
	w.check("f", strings.Repeat("A", 1000))
	if strings.Contains(logs.String(), strings.Repeat("A", maxLoggedValue+1)) {
		t.Fatal("long value logged in full")
	}
}

func TestRawStringOnlyStrings(t *testing.T) {
	if rawString([]byte(`"api.x"`)) != "api.x" || rawString([]byte(`{"a":1}`)) != "" || rawString(nil) != "" {
		t.Fatal("rawString")
	}
}
