package lint

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/squitoey/atlas/internal/gitscan"
	"github.com/squitoey/atlas/internal/lint/markdown"
	"github.com/squitoey/atlas/internal/lint/nocomments"
	"github.com/squitoey/atlas/internal/lint/rule"
	"github.com/squitoey/atlas/internal/lint/schemadebt"
)

const MarkdownAllowlist = ".atlas/markdown-allowlist"

func Run(root string) ([]rule.Finding, error) {
	extra, err := readGlobs(filepath.Join(root, MarkdownAllowlist))
	if err != nil {
		return nil, err
	}
	rules := []rule.Rule{nocomments.Rule{}, markdown.New(extra)}
	repoRules := []rule.RepoRule{schemadebt.Rule{}}
	names, err := gitscan.Files(root)
	if err != nil {
		return nil, err
	}
	var findings []rule.Finding
	var files []rule.File
	for _, name := range names {
		if inTestdata(name) {
			continue
		}
		f, err := load(root, name)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		files = append(files, f)
		for _, r := range rules {
			findings = append(findings, r.Check(f)...)
		}
	}
	for _, r := range repoRules {
		findings = append(findings, r.CheckRepo(files)...)
	}
	return findings, nil
}

func inTestdata(name string) bool {
	return slices.Contains(strings.Split(path.Dir(name), "/"), "testdata")
}

func load(root, name string) (rule.File, error) {
	full := filepath.Join(root, filepath.FromSlash(name))
	info, err := os.Lstat(full)
	if err != nil {
		return rule.File{}, err
	}
	if info.Mode()&fs.ModeSymlink != 0 {
		return rule.File{Path: name, Symlink: true}, nil
	}
	src, err := os.ReadFile(full)
	if err != nil {
		return rule.File{}, err
	}
	return rule.File{Path: name, Src: src}, nil
}

func readGlobs(file string) ([]string, error) {
	body, err := os.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var globs []string
	for line := range strings.Lines(string(body)) {
		glob := strings.TrimSpace(line)
		if glob == "" {
			continue
		}
		if _, err := path.Match(glob, ""); err != nil {
			return nil, fmt.Errorf("%s: bad pattern %q: %w", MarkdownAllowlist, glob, err)
		}
		globs = append(globs, glob)
	}
	return globs, nil
}
