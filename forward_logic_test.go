package main

import (
	"encoding/json"
	"testing"
)

func TestForwardFilterNormalization(t *testing.T) {
	f, err := parseForwardFilter(" .MKV,mp4, MKV ", 10, 100)
	if err != nil || f.Extensions != "mkv,mp4" {
		t.Fatalf("%+v %v", f, err)
	}
	if !f.matches("Film.MKV", 10) || !f.matches("Film.mp4", 100) || f.matches("Film.avi", 50) || f.matches("Film.mp4", 101) || f.matches("Film.mp4", 9) {
		t.Fatal("wrong filter match")
	}
}
func TestForwardFilterInvalid(t *testing.T) {
	for _, s := range []string{"mp4,", "*.mkv", "a/b", ".", "a.b"} {
		if _, err := parseForwardFilter(s, 0, 0); err == nil {
			t.Fatalf("accepted %q", s)
		}
	}
	if _, err := parseForwardFilter("", 100, 10); err == nil {
		t.Fatal("invalid range accepted")
	}
	if _, err := parseForwardFilter("", -1, 0); err == nil {
		t.Fatal("negative size accepted")
	}
}
func TestForwardFilterUnknownSize(t *testing.T) {
	f, _ := parseForwardFilter("jpg", 0, 0)
	if !f.matches("photo_1.jpg", -1) {
		t.Fatal("photo should match jpg")
	}
	f, _ = parseForwardFilter("", 0, 100)
	if f.matches("photo_1.jpg", -1) {
		t.Fatal("unknown size matched bound")
	}
	f, _ = parseForwardFilter("", 0, 0)
	if !f.matches("document_1", -1) {
		t.Fatal("unfiltered unknown-size item excluded")
	}
}
func TestForwardStateScope(t *testing.T) {
	scope := forwardScope{Account: 1, Source: 2, Destination: 3, Selector: "auto"}
	s := channelState{Scope: scope, Seed: 123, Target: 150, Last: 8}
	if err := s.check(scope); err != nil {
		t.Fatal(err)
	}
	modified := scope
	modified.Filter.Min = 5
	if s.check(modified) == nil {
		t.Fatal("changed filter accepted")
	}
	if forwardStateName(scope) != forwardStateName(modified) {
		t.Fatal("filter change should be detected in same state")
	}
	modified = scope
	modified.Selector = "id:150"
	if forwardStateName(scope) == forwardStateName(modified) {
		t.Fatal("selector collision")
	}
}
func TestForwardPendingValidation(t *testing.T) {
	scope := forwardScope{Account: 1, Source: 2, Destination: 3, Selector: "auto"}
	s := channelState{Scope: scope, Seed: 123, Target: 150, Last: 8, Pending: &batch{Topic: 1, IDs: []int{9, 10}}}
	if err := s.check(scope); err != nil {
		t.Fatal(err)
	}
	for _, bad := range [][]int{{}, {8, 10}, {10, 9}, {9, 9}} {
		s.Pending.IDs = bad
		if s.check(scope) == nil {
			t.Fatalf("accepted %v", bad)
		}
	}
	s.Pending = nil
	s.Creating = true
	if s.check(scope) == nil {
		t.Fatal("creation with target accepted")
	}
}
func TestForwardRandomIDIsolation(t *testing.T) {
	s := channelState{Scope: forwardScope{Account: 1, Source: 2, Destination: 3}, Seed: 123, Target: 150}
	a := s.messageRandomID(99)
	if a == 0 || a != s.messageRandomID(99) || a == s.messageRandomID(100) {
		t.Fatal("unstable or duplicate random ID")
	}
	s.Target = 151
	if a == s.messageRandomID(99) {
		t.Fatal("target not isolated")
	}
	s.Target = 150
	s.Seed = 124
	if a == s.messageRandomID(99) {
		t.Fatal("copy not isolated")
	}
}

func TestFilenameGlobPrefixAndCase(t *testing.T) {
	f, err := (forwardFilter{}).withPatterns([]string{"Fiesta*"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"fiesta - 021312.mp4", "FIESTA.MKV", "Fiesta", "fiesta de León.mp4"} {
		if !f.matches(name, 0) {
			t.Errorf("expected match: %q", name)
		}
	}
	for _, name := range []string{"otra fiesta.mp4", "fies.mp4", "", "video.mp4"} {
		if f.matches(name, 0) {
			t.Errorf("unexpected match: %q", name)
		}
	}
}

func TestFilenameGlobIncludeExcludeAndSize(t *testing.T) {
	f, err := parseForwardFilter("mp4,mkv", 10, 100)
	if err != nil {
		t.Fatal(err)
	}
	f, err = f.withPatterns([]string{"fiesta*", "viaje*"}, []string{"*preview*", "*TRAILER*"})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name string
		size int64
		want bool
	}{
		{"Fiesta.mp4", 10, true}, {"viaje.MKV", 100, true}, {"fiesta - Preview.mp4", 50, false},
		{"viaje - trailer.mkv", 50, false}, {"fiesta.jpg", 50, false}, {"fiesta.mp4", 9, false},
		{"viaje.mp4", 101, false}, {"fiesta.mp4", -1, false}, {"otra.mp4", 50, false},
	} {
		if got := f.matches(c.name, c.size); got != c.want {
			t.Errorf("%q (%d): got %v, want %v", c.name, c.size, got, c.want)
		}
	}
}

func TestFilenameGlobSyntax(t *testing.T) {
	f, err := (forwardFilter{}).withPatterns([]string{"*fiesta*", "clip-??.mp4", "track[1-3].ogg", "a,b*", "VíDeO*"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"una fiesta.mp4", "clip-01.mp4", "track2.ogg", "a,b.mp4", "vídeo.mp4"} {
		if !f.matches(name, 0) {
			t.Errorf("expected match: %q", name)
		}
	}
	for _, name := range []string{"clip-001.mp4", "track4.ogg", "ab.mp4"} {
		if f.matches(name, 0) {
			t.Errorf("unexpected match: %q", name)
		}
	}
}

func TestFilenameGlobExcludeOnly(t *testing.T) {
	f, err := (forwardFilter{}).withPatterns(nil, []string{"*.tmp", "*preview*"})
	if err != nil {
		t.Fatal(err)
	}
	if !f.matches("film.mp4", -1) || f.matches("Film.TMP", 10) || f.matches("preview.mp4", 10) {
		t.Fatal("incorrect exclusion-only filter")
	}
}

func TestFilenameGlobInvalid(t *testing.T) {
	for _, p := range []string{"", "abc[", "x[", "[z-", "foo\\", "a/b", "a\nb", "a\x00b"} {
		if _, err := (forwardFilter{}).withPatterns([]string{p}, nil); err == nil {
			t.Errorf("accepted include %q", p)
		}
		if _, err := (forwardFilter{}).withPatterns(nil, []string{p}); err == nil {
			t.Errorf("accepted exclude %q", p)
		}
	}
}

func TestFilenameGlobCanonicalScope(t *testing.T) {
	a, err := (forwardFilter{}).withPatterns([]string{"Fiesta*", "viaje*", "fiesta*"}, []string{"*.TMP", "*preview*"})
	if err != nil {
		t.Fatal(err)
	}
	b, err := (forwardFilter{}).withPatterns([]string{"VIAJE*", "fiesta*"}, []string{"*PREVIEW*", "*.tmp"})
	if err != nil {
		t.Fatal(err)
	}
	if a != b {
		t.Fatalf("equivalent filters differ: %+v %+v", a, b)
	}
	scope := forwardScope{Account: 1, Source: 2, Destination: 3, Selector: "auto", Filter: a}
	s := channelState{Scope: scope, Seed: 123, Target: 150, Last: 8}
	data, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	var restored channelState
	if err = json.Unmarshal(data, &restored); err != nil {
		t.Fatal(err)
	}
	equivalent := scope
	equivalent.Filter = b
	if err = restored.check(equivalent); err != nil {
		t.Fatal(err)
	}
	changed := scope
	changed.Filter.ExcludePatterns = ""
	if restored.check(changed) == nil || forwardStateName(scope) != forwardStateName(changed) {
		t.Fatal("changed pattern should fail on same checkpoint")
	}
}

func TestFilenameGlobLegacyState(t *testing.T) {
	// Actual v0.3.0 field layout, with no glob keys.
	data := []byte(`{"scope":{"account":1,"source":2,"destination":3,"selector":"auto","new":false,"all":false,"keep_author":false,"filter":{"extensions":"mp4","min_bytes":0,"max_bytes":0}},"seed":123,"target_topic":150,"creating_topic":false,"last_message":8}`)
	var s channelState
	if err := json.Unmarshal(data, &s); err != nil {
		t.Fatal(err)
	}
	filter, err := parseForwardFilter("mp4", 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	filter, err = filter.withPatterns(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	scope := forwardScope{Account: 1, Source: 2, Destination: 3, Selector: "auto", Filter: filter}
	if err := s.check(scope); err != nil {
		t.Fatal(err)
	}
	if !filter.matches("any.mp4", 0) || filter.matches("any.mkv", 0) {
		t.Fatal("legacy filter behavior changed")
	}
	updated := scope
	updated.Filter, err = filter.withPatterns([]string{"fiesta*"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if s.check(updated) == nil || forwardStateName(scope) != forwardStateName(updated) {
		t.Fatal("adding a glob must not silently restart legacy migration")
	}
}
