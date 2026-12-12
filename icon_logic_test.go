package main

import "testing"

func TestTopicIconChanges(t *testing.T) {
	for _, c := range []struct {
		name       string
		enabled    bool
		src, dst   int
		a, b       int64
		ca, cb     int
		edit, warn bool
	}{
		{"replace", true, 10, 20, 123, 456, 1, 1, true, false},
		{"add", true, 10, 20, 123, 0, 1, 1, true, false},
		{"remove", true, 10, 20, 0, 456, 1, 1, true, false},
		{"unchanged", true, 10, 20, 123, 123, 1, 1, false, false},
		{"default same", true, 10, 20, 0, 0, 1, 1, false, false},
		{"default color differs", true, 10, 20, 0, 0, 1, 2, false, true},
		{"remove with color mismatch", true, 10, 20, 0, 456, 1, 2, true, true},
		{"custom color irrelevant", true, 10, 20, 123, 123, 1, 2, false, false},
		{"general source", true, 1, 20, 123, 456, 1, 2, false, false},
		{"general destination", true, 10, 1, 123, 456, 1, 2, false, false},
		{"unmapped", true, 10, 0, 123, 456, 1, 2, false, false},
		{"disabled", false, 10, 20, 123, 456, 1, 2, false, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			edit, warn := topicIconChanges(c.enabled, c.src, c.dst, c.a, c.b, c.ca, c.cb)
			if edit != c.edit || warn != c.warn {
				t.Fatalf("got (%t,%t), want (%t,%t)", edit, warn, c.edit, c.warn)
			}
		})
	}
}

func TestTopicNameChanges(t *testing.T) {
	for _, c := range []struct {
		name     string
		enabled  bool
		src, dst int
		a, b     string
		want     bool
	}{
		{"rename", true, 10, 20, "Películas", "Movies", true},
		{"case", true, 10, 20, "Movies", "movies", true},
		{"unchanged", true, 10, 20, "Movies", "Movies", false},
		{"disabled", false, 10, 20, "Movies", "Old", false},
		{"unmapped", true, 10, 0, "Movies", "Old", false},
		{"empty", true, 10, 20, "", "Old", false},
		{"general", true, 1, 1, "Principal", "General", true},
		{"general mismatch", true, 1, 20, "Principal", "General", false},
		{"target general mismatch", true, 10, 1, "Movies", "General", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := topicNameChanges(c.enabled, c.src, c.dst, c.a, c.b); got != c.want {
				t.Fatalf("got %t want %t", got, c.want)
			}
		})
	}
}
