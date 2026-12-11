package main

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func putFile(t *testing.T, root, name string) string {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte("test"), 0600); err != nil {
		t.Fatal(err)
	}
	return p
}
func TestTopicTitles(t *testing.T) {
	for _, s := range []string{"Películas", "Anime 日本語", strings.Repeat("a", 128)} {
		if err := validTitle(s); err != nil {
			t.Fatal(err)
		}
	}
	for _, s := range []string{"", " ", "a\nb", strings.Repeat("a", 129), string([]byte{0xff})} {
		if validTitle(s) == nil {
			t.Fatalf("accepted %q", s)
		}
	}
}
func TestExactTopicSelection(t *testing.T) {
	choices := []topicChoice{{2, "Anime", false}, {3, "anime", false}, {4, "Closed", true}}
	c, e := selectTopic("Anime", choices)
	if e != nil || c.ID != 2 {
		t.Fatal(c, e)
	}
	c, e = selectTopic("ANIME", choices)
	if e != nil || c.ID != 0 {
		t.Fatal(c, e)
	}
	c, e = selectTopic("Closed", choices)
	if e != nil || !c.Closed {
		t.Fatal(c, e)
	}
	if _, e = selectTopic("Anime", append(choices, topicChoice{5, "Anime", false})); e == nil {
		t.Fatal("ambiguous title accepted")
	}
}
func TestCollectFiles(t *testing.T) {
	root := t.TempDir()
	a := putFile(t, root, "a.txt")
	b := putFile(t, root, "nested/b.txt")
	files, e := collectFiles([]string{root, a}, true)
	if e != nil {
		t.Fatal(e)
	}
	if len(files) != 2 || files[0].Path != a || files[1].Path != b || files[0].Size != 4 {
		t.Fatal(files)
	}
	files, e = collectFiles([]string{root}, false)
	if e != nil || len(files) != 1 || files[0].Path != a {
		t.Fatal(files, e)
	}
}
func TestFolderPlans(t *testing.T) {
	root := t.TempDir()
	a := putFile(t, root, "Anime/a.mkv")
	b := putFile(t, root, "Anime/season 1/b.mkv")
	c := putFile(t, root, "Musica/a.mp3")
	d := putFile(t, root, "readme.txt")
	if e := os.Mkdir(filepath.Join(root, "Empty"), 0700); e != nil {
		t.Fatal(e)
	}
	plans, e := planFolders(root, true, "Loose")
	if e != nil {
		t.Fatal(e)
	}
	actual := map[string][]string{}
	for _, p := range plans {
		actual[p.Title] = []string{}
		for _, f := range p.Files {
			actual[p.Title] = append(actual[p.Title], f.Path)
		}
	}
	want := map[string][]string{"Anime": {a, b}, "Musica": {c}, "Loose": {d}, "Empty": {}}
	if !reflect.DeepEqual(actual, want) {
		t.Fatalf("got %#v want %#v", actual, want)
	}
	plans, e = planFolders(root, false, "Loose")
	if e != nil || len(plans[0].Files) != 1 {
		t.Fatal(plans, e)
	}
}
func TestRootTopicDefaultAndCollision(t *testing.T) {
	root := filepath.Join(t.TempDir(), "Collection")
	putFile(t, root, "a.txt")
	p, e := planFolders(root, true, "")
	if e != nil || len(p) != 1 || p[0].Title != "Collection" {
		t.Fatal(p, e)
	}
	putFile(t, root, "Collection/b.txt")
	if _, e = planFolders(root, true, ""); e == nil {
		t.Fatal("root collision accepted")
	}
	if _, e = planFolders(root, true, "Loose"); e != nil {
		t.Fatal(e)
	}
}
func TestInvalidPaths(t *testing.T) {
	root := t.TempDir()
	if _, e := collectFiles([]string{filepath.Join(root, "missing")}, true); e == nil {
		t.Fatal("missing file accepted")
	}
	if _, e := planFolders(root, true, ""); e == nil {
		t.Fatal("empty root accepted")
	}
	p := filepath.Join(root, "empty.txt")
	if e := os.WriteFile(p, nil, 0600); e != nil {
		t.Fatal(e)
	}
	if _, e := collectFiles([]string{p}, true); e == nil {
		t.Fatal("empty file accepted")
	}
	if _, e := planFolders(p, true, ""); e == nil {
		t.Fatal("file accepted as directory")
	}
}
func TestSymlinkRejected(t *testing.T) {
	root := t.TempDir()
	p := putFile(t, root, "original.txt")
	l := filepath.Join(root, "link.txt")
	if e := os.Symlink(p, l); e != nil {
		t.Skipf("symlink not available: %v", e)
	}
	if _, e := collectFiles([]string{root}, true); e == nil {
		t.Fatal("symlink accepted")
	}
}

func TestLocalUploadRoute(t *testing.T) {
	for _, tc := range []struct {
		name, mode, title      string
		topic                  int
		folders, forum, direct bool
		implicit               int
		bad                    bool
	}{
		{"direct channel/group", "upload", "", 0, false, false, true, 0, false},
		{"implicit General", "upload", "", 0, false, true, false, 1, false},
		{"explicit ID", "upload", "", 42, false, true, false, 0, false},
		{"explicit title", "upload", "Videos", 0, false, true, false, 0, false},
		{"folders", "upload", "", 0, true, true, false, 0, false},
		{"create", "create", "Videos", 0, false, true, false, 0, false},
		{"reject nonforum title", "upload", "Videos", 0, false, false, false, 0, true},
		{"reject nonforum ID", "upload", "", 42, false, false, false, 0, true},
		{"reject nonforum folders", "upload", "", 0, true, false, false, 0, true},
		{"reject nonforum create", "create", "Videos", 0, false, false, false, 0, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d, id, err := localUploadRoute(tc.mode, tc.title, tc.topic, tc.folders, tc.forum)
			if d != tc.direct || id != tc.implicit || (err != nil) != tc.bad {
				t.Fatalf("got %v, %d, %v", d, id, err)
			}
		})
	}
}
