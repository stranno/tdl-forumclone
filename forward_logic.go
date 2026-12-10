package main

import (
	"crypto/sha256"
	"fmt"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

type forwardFilter struct {
	Extensions      string `json:"extensions"`
	Min             int64  `json:"min_bytes"`
	Max             int64  `json:"max_bytes"`
	MatchPatterns   string `json:"match_patterns,omitempty"`
	ExcludePatterns string `json:"exclude_patterns,omitempty"`
}

func parseForwardFilter(ext string, min, max int64) (forwardFilter, error) {
	f := forwardFilter{Min: min, Max: max}
	if min < 0 || max < 0 || (max > 0 && min > max) {
		return f, fmt.Errorf("invalid size range")
	}
	if ext == "" {
		return f, nil
	}
	seen := map[string]bool{}
	for _, e := range strings.Split(ext, ",") {
		e = strings.TrimPrefix(strings.ToLower(strings.TrimSpace(e)), ".")
		if e == "" || strings.ContainsAny(e, " /\\*?\t\r\n.") {
			return f, fmt.Errorf("invalid file extension %q", e)
		}
		seen[e] = true
	}
	var keys []string
	for e := range seen {
		keys = append(keys, e)
	}
	sort.Strings(keys)
	f.Extensions = strings.Join(keys, ",")
	return f, nil
}

// Keep the scope comparable and backwards compatible with v0.3.0 JSON.
// A canonical, newline-separated string represents a set of glob patterns.
func normalizeFilenamePatterns(patterns []string) (string, error) {
	seen := map[string]bool{}
	var normalized []string
	for _, pattern := range patterns {
		if pattern == "" || strings.ContainsAny(pattern, "/\r\n\x00") {
			return "", fmt.Errorf("invalid filename glob %q: use a nonempty filename pattern, not a path", pattern)
		}
		pattern = strings.ToLower(pattern)
		if _, err := path.Match(pattern, ""); err != nil {
			return "", fmt.Errorf("invalid filename glob %q: %w", pattern, err)
		}
		if !seen[pattern] {
			seen[pattern] = true
			normalized = append(normalized, pattern)
		}
	}
	sort.Strings(normalized)
	return strings.Join(normalized, "\n"), nil
}

func (f forwardFilter) withPatterns(includes, excludes []string) (forwardFilter, error) {
	var err error
	f.MatchPatterns, err = normalizeFilenamePatterns(includes)
	if err != nil {
		return f, fmt.Errorf("--match: %w", err)
	}
	f.ExcludePatterns, err = normalizeFilenamePatterns(excludes)
	if err != nil {
		return f, fmt.Errorf("--exclude: %w", err)
	}
	return f, nil
}

func anyFilenamePattern(patterns, name string) bool {
	if patterns == "" {
		return false
	}
	for _, pattern := range strings.Split(patterns, "\n") {
		if matched, err := path.Match(pattern, name); err == nil && matched {
			return true
		}
	}
	return false
}

func (f forwardFilter) matches(name string, size int64) bool {
	if f.MatchPatterns != "" || f.ExcludePatterns != "" {
		lower := strings.ToLower(name)
		if f.MatchPatterns != "" && !anyFilenamePattern(f.MatchPatterns, lower) {
			return false
		}
		if anyFilenamePattern(f.ExcludePatterns, lower) {
			return false
		}
	}
	if f.Extensions != "" {
		ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(name)), ".")
		if ext == "" || !strings.Contains(","+f.Extensions+",", ","+ext+",") {
			return false
		}
	}
	if size < 0 {
		return f.Min == 0 && f.Max == 0
	}
	return size >= f.Min && (f.Max == 0 || size <= f.Max)
}

type forwardScope struct {
	Account     int64         `json:"account"`
	Source      int64         `json:"source"`
	Destination int64         `json:"destination"`
	Selector    string        `json:"selector"`
	New         bool          `json:"new"`
	All         bool          `json:"all"`
	KeepAuthor  bool          `json:"keep_author"`
	Filter      forwardFilter `json:"filter"`
}
type channelState struct {
	Scope    forwardScope `json:"scope"`
	Seed     int64        `json:"seed"`
	Target   int          `json:"target_topic"`
	Creating bool         `json:"creating_topic"`
	Last     int          `json:"last_message"`
	Pending  *batch       `json:"pending_batch,omitempty"`
}

func forwardStateName(s forwardScope) string {
	// Filters/author are deliberately not in the filename: a changed filter must
	// fail the scope check, rather than silently start a duplicate migration.
	hash := sha256.Sum256([]byte(fmt.Sprintf("%s/%t", s.Selector, s.New)))
	return fmt.Sprintf("forward-%d-%d-%d-%x.json", s.Account, s.Source, s.Destination, hash[:12])
}
func (s channelState) check(scope forwardScope) error {
	if s.Scope != scope || s.Seed == 0 || s.Target < 0 || s.Last < 0 {
		return fmt.Errorf("state does not match account/source/destination/selection/filter/options or is invalid")
	}
	if s.Creating && s.Target != 0 {
		return fmt.Errorf("invalid creation checkpoint")
	}
	if s.Target == 0 && (s.Last != 0 || s.Pending != nil) {
		return fmt.Errorf("missing destination for checkpoint")
	}
	if s.Pending != nil {
		b := s.Pending
		if b.Topic != 1 || len(b.IDs) == 0 || len(b.IDs) > 100 {
			return fmt.Errorf("invalid pending batch")
		}
		last := s.Last
		for _, id := range b.IDs {
			if id <= last {
				return fmt.Errorf("invalid pending message order")
			}
			last = id
		}
	}
	return nil
}
func (s channelState) messageRandomID(id int) int64 {
	return randomID(s.Scope.Account, s.Scope.Source, s.Scope.Destination, fmt.Sprintf("channel-forward-v3/%d/%d", s.Seed, s.Target), id)
}
