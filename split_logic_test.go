package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"io"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestSplitLimits(t *testing.T) {
	for gb, want := range map[int]int64{2: 2_097_152_000, 4: 4_194_304_000} {
		n, err := splitByteLimit(gb)
		if err != nil || n != want || n/(512*1024) != int64(gb)*2000 {
			t.Fatalf("%d: %d %v", gb, n, err)
		}
	}
	for _, gb := range []int{-1, 0, 1, 3, 5, 8} {
		if _, err := splitByteLimit(gb); err == nil {
			t.Fatalf("accepted %d", gb)
		}
	}
}
func TestSplitBoundaries(t *testing.T) {
	for _, lim := range []int64{2 * telegramGB, 4 * telegramGB} {
		for _, tc := range []struct{ size, want, last int64 }{{1, 1, 1}, {lim - 1, 1, lim - 1}, {lim, 1, lim}, {lim + 1, 2, 1}, {2 * lim, 2, lim}, {2*lim + 123, 3, 123}} {
			f := localFile{Path: "video.mp4", Size: tc.size}
			if n := uploadPartCount(f.Size, lim); n != tc.want {
				t.Fatalf("size %d: %d != %d", tc.size, n, tc.want)
			}
			p := uploadPartAt(f, lim, tc.want-1)
			if p.Size != tc.last || p.Offset+p.Size != f.Size {
				t.Fatalf("bad final range: %+v", p)
			}
			if tc.want == 1 && p.Name != "video.mp4" {
				t.Fatalf("unsplit renamed: %s", p.Name)
			}
		}
	}
}
func TestSplitNamesAndLargeOffsets(t *testing.T) {
	f := localFile{Path: filepath.Join("folder", "vídeo - fiesta.mp4"), Size: 12*telegramGB + 123}
	p := uploadPartAt(f, 4*telegramGB, 2)
	if p.Name != "vídeo - fiesta.mp4.003" || p.Offset != 8*telegramGB || p.Size != 4*telegramGB {
		t.Fatalf("%+v", p)
	}
	f.Size = math.MaxInt64
	n := uploadPartCount(f.Size, 4*telegramGB)
	last := uploadPartAt(f, 4*telegramGB, n-1)
	if last.Offset+last.Size != f.Size || last.Size <= 0 {
		t.Fatalf("%+v", last)
	}
	f.Size = 2001
	if got := uploadPartAt(f, 2, 999).Name; got != "vídeo - fiesta.mp4.1000" {
		t.Fatal(got)
	}
}
func TestSplitActualFileRoundTrip(t *testing.T) {
	data := make([]byte, 10003)
	for i := range data {
		data[i] = byte(i*31 + i/7)
	}
	path := filepath.Join(t.TempDir(), "archivo.7z")
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var rebuilt bytes.Buffer
	var names []string
	err = forEachUploadPart(context.Background(), localFile{Path: path, Size: int64(len(data))}, 4000, f, func(p uploadPart, r io.Reader) error {
		names = append(names, p.Name)
		n, err := io.Copy(&rebuilt, r)
		if err != nil {
			return err
		}
		if n != p.Size {
			return io.ErrUnexpectedEOF
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(names, []string{"archivo.7z.001", "archivo.7z.002", "archivo.7z.003"}) {
		t.Fatal(names)
	}
	if sha256.Sum256(rebuilt.Bytes()) != sha256.Sum256(data) {
		t.Fatal("hash differs")
	}
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil || len(entries) != 1 {
		t.Fatalf("temporary files: %v %v", entries, err)
	}
}
func TestSplitStopsOnFailedPart(t *testing.T) {
	var sent []int64
	fail := errors.New("simulated send failure")
	err := forEachUploadPart(context.Background(), localFile{Path: "file", Size: 9}, 2, bytes.NewReader(make([]byte, 9)), func(p uploadPart, r io.Reader) error {
		sent = append(sent, p.Number)
		if p.Number == 2 {
			return fail
		}
		return nil
	})
	if !errors.Is(err, fail) || !reflect.DeepEqual(sent, []int64{1, 2}) {
		t.Fatalf("%v %v", sent, err)
	}
}
func TestSplitStopsOnCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	calls := 0
	err := forEachUploadPart(ctx, localFile{Path: "file", Size: 9}, 2, bytes.NewReader(make([]byte, 9)), func(p uploadPart, r io.Reader) error { calls++; cancel(); return nil })
	if !errors.Is(err, context.Canceled) || calls != 1 {
		t.Fatalf("%d %v", calls, err)
	}
}
func TestSplitBatchBarriers(t *testing.T) {
	files := []localFile{{Size: 1}, {Size: 2}, {Size: 11}, {Size: 3}, {Size: 4}, {Size: 5}, {Size: 12}, {Size: 6}}
	var ends []int
	for start := 0; start < len(files); {
		start = uploadBatchEnd(files, start, 3, 10)
		ends = append(ends, start)
	}
	if !reflect.DeepEqual(ends, []int{2, 3, 6, 7, 8}) {
		t.Fatal(ends)
	}
	for start := range files {
		if got := uploadBatchEnd(files, start, 1, 10); got != start+1 {
			t.Fatal(got)
		}
	}
}
func TestSplitUnchangedSmallFile(t *testing.T) {
	data := []byte("abcde")
	calls := 0
	err := forEachUploadPart(context.Background(), localFile{Path: "test.mp4", Size: 5}, 5, bytes.NewReader(data), func(p uploadPart, r io.Reader) error {
		calls++
		got, err := io.ReadAll(r)
		if err != nil {
			return err
		}
		if p.Name != "test.mp4" || p.Total != 1 || !bytes.Equal(got, data) {
			t.Fatalf("%+v %q", p, got)
		}
		return nil
	})
	if err != nil || calls != 1 {
		t.Fatalf("%d %v", calls, err)
	}
}
