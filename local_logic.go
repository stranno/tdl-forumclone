package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf8"
)

type localFile struct {
	Path    string
	Size    int64
	ModTime int64
}
type topicPlan struct {
	Title string
	ID    int
	Files []localFile
}
type topicChoice struct {
	ID     int
	Title  string
	Closed bool
}

func validTitle(s string) error {
	if !utf8.ValidString(s) || strings.TrimSpace(s) == "" || utf8.RuneCountInString(s) > 128 || strings.ContainsAny(s, "\r\n\x00") {
		return fmt.Errorf("invalid topic title %q (must contain 1-128 characters, no newline)", s)
	}
	return nil
}

// Exact match only. An ambiguous title must never silently select a topic.
func selectTopic(title string, choices []topicChoice) (topicChoice, error) {
	var found topicChoice
	for _, c := range choices {
		if c.Title != title {
			continue
		}
		if found.ID != 0 {
			return topicChoice{}, fmt.Errorf("multiple topics named %q; specify --topic ID for upload or use --new for create", title)
		}
		found = c
	}
	return found, nil
}

// All paths are checked before any Telegram write. Do not follow symlinks.
func collectFiles(paths []string, recursive bool) ([]localFile, error) {
	seen := map[string]bool{}
	var result []localFile
	add := func(path string, d fs.DirEntry) error {
		if d.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("symbolic link not supported: %s", path)
		}
		if d.IsDir() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("not a regular file: %s", path)
		}
		if info.Size() == 0 {
			return fmt.Errorf("empty file not supported: %s", path)
		}
		if !seen[path] {
			seen[path] = true
			result = append(result, localFile{path, info.Size(), info.ModTime().UnixNano()})
		}
		return nil
	}
	for _, p := range paths {
		abs, err := filepath.Abs(p)
		if err != nil {
			return nil, err
		}
		err = filepath.WalkDir(abs, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() && path != abs && !recursive {
				return filepath.SkipDir
			}
			return add(path, d)
		})
		if err != nil {
			return nil, err
		}
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Path < result[j].Path })
	return result, nil
}

func planFolders(root string, recursive bool, rootTitle string) ([]topicPlan, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	info, err := os.Lstat(abs)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, errors.New("--folders-as-topics requires a directory")
	}
	entries, err := os.ReadDir(abs)
	if err != nil {
		return nil, err
	}
	var plans []topicPlan
	var rootFiles []string
	for _, d := range entries {
		path := filepath.Join(abs, d.Name())
		if d.Type()&os.ModeSymlink != 0 {
			return nil, fmt.Errorf("symbolic link not supported: %s", path)
		}
		if !d.IsDir() {
			rootFiles = append(rootFiles, path)
			continue
		}
		if err := validTitle(d.Name()); err != nil {
			return nil, err
		}
		files, err := collectFiles([]string{path}, recursive)
		if err != nil {
			return nil, err
		}
		plans = append(plans, topicPlan{Title: d.Name(), Files: files})
	}
	if len(rootFiles) > 0 {
		if rootTitle == "" {
			rootTitle = filepath.Base(abs)
		}
		if err := validTitle(rootTitle); err != nil {
			return nil, err
		}
		for _, p := range plans {
			if p.Title == rootTitle {
				return nil, fmt.Errorf("root topic %q collides with a subfolder; set --root-topic to a distinct name", rootTitle)
			}
		}
		files, err := collectFiles(rootFiles, false)
		if err != nil {
			return nil, err
		}
		plans = append(plans, topicPlan{Title: rootTitle, Files: files})
	}
	if len(plans) == 0 {
		return nil, errors.New("no files or subfolders in root directory")
	}
	sort.Slice(plans, func(i, j int) bool { return plans[i].Title < plans[j].Title })
	return plans, nil
}

// A zero topic is a direct, non-forum destination. General is topic 1.
func localUploadRoute(mode, title string, topic int, folders, forum bool) (direct bool, implicitTopic int, err error) {
	specific := mode == "create" || title != "" || topic != 0 || folders
	if !forum {
		if specific {
			return false, 0, errors.New("topic options require a forum destination")
		}
		return true, 0, nil
	}
	if !specific {
		return false, 1, nil
	}
	return false, 0, nil
}
