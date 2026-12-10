package main

import "testing"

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
