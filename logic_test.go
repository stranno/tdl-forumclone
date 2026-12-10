package main

import (
	"reflect"
	"testing"
)

func TestRawID(t *testing.T) {
	for _, s := range []string{"1234567890", "-1001234567890", " 1234567890 "} {
		n, e := rawID(s)
		if e != nil || n != 1234567890 {
			t.Fatalf("%q: %v %v", s, n, e)
		}
	}
	for _, s := range []string{"", "0", "-12", "@group", "-100"} {
		if _, e := rawID(s); e == nil {
			t.Fatalf("accepted %q", s)
		}
	}
}
func TestBatchesOrderAndAlbums(t *testing.T) {
	items := []item{{9, 1, 0}, {6, 2, 100}, {5, 2, 100}, {1, 1, 0}, {3, 1, 0}, {4, 2, 100}, {8, 2, 0}}
	got, e := batches(items, 2)
	if e != nil {
		t.Fatal(e)
	}
	want := []batch{{1, []int{1, 3}}, {2, []int{4, 5, 6}}, {2, []int{8}}, {1, []int{9}}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v want %#v", got, want)
	}
}
func TestAlbumInterleave(t *testing.T) {
	if _, e := batches([]item{{1, 1, 123}, {2, 2, 0}, {3, 1, 123}}, 10); e == nil {
		t.Fatal("interleaved album accepted")
	}
}
func TestAlbumTopicMismatch(t *testing.T) {
	if _, e := batches([]item{{1, 1, 123}, {2, 2, 123}}, 10); e == nil {
		t.Fatal("album spanning topics accepted")
	}
}
func TestRandomID(t *testing.T) {
	a := randomID(1, 2, 3, "forward", 4)
	if a == 0 || a != randomID(1, 2, 3, "forward", 4) || a == randomID(1, 2, 3, "topic", 4) || a == randomID(1, 2, 4, "forward", 4) || a == randomID(9, 2, 3, "forward", 4) {
		t.Fatal("bad id")
	}
}
func TestInvalidBatchLimits(t *testing.T) {
	for _, n := range []int{0, 101} {
		if _, e := batches(nil, n); e == nil {
			t.Fatal("accepted invalid limit")
		}
	}
}
