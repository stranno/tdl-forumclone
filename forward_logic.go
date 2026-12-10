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
	FromTopic   int           `json:"from_topic,omitempty"`
}
type channelState struct {
	Scope    forwardScope `json:"scope"`
	Seed     int64        `json:"seed"`
	Target   int          `json:"target_topic"`
	Creating bool         `json:"creating_topic"`
	Last     int          `json:"last_message"`
	Pending  *batch       `json:"pending_batch,omitempty"`
	Window   int          `json:"name_window,omitempty"`
	Done     map[int]bool `json:"name_done,omitempty"`
}

func forwardStateName(s forwardScope) string {
	// Filters/author are deliberately not in the filename: a changed filter must
	// fail the scope check, rather than silently start a duplicate migration.
	key := fmt.Sprintf("%s/%t", s.Selector, s.New)
	if s.FromTopic > 0 {
		key += fmt.Sprintf("/from-topic:%d", s.FromTopic)
	}
	hash := sha256.Sum256([]byte(key))
	return fmt.Sprintf("forward-%d-%d-%d-%x.json", s.Account, s.Source, s.Destination, hash[:12])
}
func (s channelState) check(scope forwardScope) error {
	if s.Scope != scope || s.Seed == 0 || s.Target < 0 || s.Last < 0 {
		return fmt.Errorf("state does not match account/source/destination/selection/filter/options or is invalid")
	}
	if s.Window < 0 || (s.Window != 0 && s.Window <= s.Last) || (s.Window == 0 && len(s.Done) != 0) {
		return fmt.Errorf("invalid name-order checkpoint")
	}
	for id, yes := range s.Done {
		if !yes || id <= s.Last || id > s.Window {
			return fmt.Errorf("invalid completed name-order message %d", id)
		}
	}
	if s.Creating && s.Target != 0 {
		return fmt.Errorf("invalid creation checkpoint")
	}
	if s.Target == 0 && (s.Last != 0 || s.Pending != nil || s.Window != 0) {
		return fmt.Errorf("missing destination for checkpoint")
	}
	if s.Pending != nil {
		b := s.Pending
		if b.Topic != 1 || len(b.IDs) == 0 || len(b.IDs) > 100 {
			return fmt.Errorf("invalid pending batch")
		}
		last := s.Last
		for _, id := range b.IDs {
			if id <= last || s.Done[id] || (s.Window > 0 && id > s.Window) {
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

// Date checkpoints remain compatible with older versions. An in-progress name
// window must be finished in name order before changing order.
func (s channelState) checkOrder(order string) error {
	if s.Window > 0 && order != "name" {
		return fmt.Errorf("resume active name-order window with --sort name")
	}
	if s.Window == 0 && s.Pending != nil && order != "date" {
		return fmt.Errorf("recover pending chronological batch with --sort date first")
	}
	return nil
}
func (s channelState) completed(id int) bool { return id <= s.Last || s.Done[id] }
func (s *channelState) commitBatch(b batch) {
	if s.Window > 0 {
		if s.Done == nil {
			s.Done = make(map[int]bool)
		}
		for _, id := range b.IDs {
			s.Done[id] = true
		}
	} else {
		s.Last = b.IDs[len(b.IDs)-1]
	}
	s.Pending = nil
}
func (s *channelState) finishWindow() {
	if s.Window > 0 {
		s.Last = s.Window
		s.Window = 0
		s.Done = nil
	}
}

type mediaRow struct {
	item item
	name string
	size int64
	kind string
}

// Compare digit runs by magnitude without converting to fixed-width integers.
// Leading zeros and letter case are ignored; message ID breaks equivalent names.
func naturalCompare(a, b string) int {
	a, b = strings.ToLower(a), strings.ToLower(b)
	digit := func(c byte) bool { return c >= '0' && c <= '9' }
	for len(a) > 0 && len(b) > 0 {
		if digit(a[0]) && digit(b[0]) {
			i, j := 0, 0
			for i < len(a) && digit(a[i]) {
				i++
			}
			for j < len(b) && digit(b[j]) {
				j++
			}
			x, y := strings.TrimLeft(a[:i], "0"), strings.TrimLeft(b[:j], "0")
			if len(x) < len(y) {
				return -1
			}
			if len(x) > len(y) {
				return 1
			}
			if c := strings.Compare(x, y); c != 0 {
				return c
			}
			a, b = a[i:], b[j:]
			continue
		}
		if a[0] < b[0] {
			return -1
		}
		if a[0] > b[0] {
			return 1
		}
		a, b = a[1:], b[1:]
	}
	return strings.Compare(a, b)
}

// Keep albums atomic and their internal ID order unchanged. In name mode send
// each ordinary message separately: MTProto need not respect arbitrary ID order.
func planForward(rows []mediaRow, order string, limit int) ([]batch, []mediaRow, error) {
	if order != "date" && order != "name" {
		return nil, nil, fmt.Errorf("invalid sort")
	}
	items := make([]item, 0, len(rows))
	byID := make(map[int]mediaRow, len(rows))
	for _, r := range rows {
		items = append(items, r.item)
		byID[r.item.ID] = r
	}
	if order == "name" {
		limit = 1
	}
	work, err := batches(items, limit)
	if err != nil {
		return nil, nil, err
	}
	if order == "name" {
		type keyed struct {
			b    batch
			name string
		}
		groups := make([]keyed, 0, len(work))
		for _, b := range work {
			key := ""
			for _, id := range b.IDs {
				n := byID[id].name
				if n != "" && (key == "" || naturalCompare(n, key) < 0) {
					key = n
				}
			}
			groups = append(groups, keyed{b, key})
		}
		sort.SliceStable(groups, func(i, j int) bool {
			x, y := groups[i], groups[j]
			if (x.name == "") != (y.name == "") {
				return x.name != ""
			}
			if c := naturalCompare(x.name, y.name); c != 0 {
				return c < 0
			}
			return x.b.IDs[0] < y.b.IDs[0]
		})
		for i, g := range groups {
			work[i] = g.b
		}
	}
	ordered := make([]mediaRow, 0, len(rows))
	for _, b := range work {
		for _, id := range b.IDs {
			ordered = append(ordered, byID[id])
		}
	}
	return work, ordered, nil
}
