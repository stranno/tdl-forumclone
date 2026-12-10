package main

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"sort"
	"strconv"
	"strings"
)

type item struct {
	ID, Topic int
	Album     int64
}
type batch struct {
	Topic int   `json:"topic"`
	IDs   []int `json:"ids"`
}

func rawID(s string) (int64, error) {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "-100") {
		s = s[4:]
	}
	n, e := strconv.ParseInt(s, 10, 64)
	if e != nil || n <= 0 {
		return 0, fmt.Errorf("invalid group ID: %q", s)
	}
	return n, nil
}
func randomID(account, src, dst int64, kind string, id int) int64 {
	h := sha256.Sum256([]byte(fmt.Sprintf("tdl-forumclone/v1/%d/%d/%d/%s/%d", account, src, dst, kind, id)))
	n := int64(binary.LittleEndian.Uint64(h[:8]))
	if n == 0 {
		return 1
	}
	return n
}

// Keep albums together even across history pages. Reject unusual interleaving
// rather than silently breaking chronological order or splitting an album.
func batches(items []item, limit int) ([]batch, error) {
	if limit < 1 || limit > 100 {
		return nil, fmt.Errorf("invalid batch limit")
	}
	sort.Slice(items, func(i, j int) bool { return items[i].ID < items[j].ID })
	var out []batch
	seen := map[int64]bool{}
	for i := 0; i < len(items); {
		x := items[i]
		j := i + 1
		if x.Album != 0 {
			if seen[x.Album] {
				return nil, fmt.Errorf("interleaved album %d", x.Album)
			}
			seen[x.Album] = true
			for j < len(items) && items[j].Album == x.Album {
				if items[j].Topic != x.Topic {
					return nil, fmt.Errorf("album spans topics")
				}
				j++
			}
		} else {
			for j < len(items) && j-i < limit && items[j].Album == 0 && items[j].Topic == x.Topic {
				j++
			}
		}
		if j-i > 100 {
			return nil, fmt.Errorf("album exceeds API batch limit")
		}
		b := batch{Topic: x.Topic}
		for _, m := range items[i:j] {
			b.IDs = append(b.IDs, m.ID)
		}
		out = append(out, b)
		i = j
	}
	return out, nil
}
