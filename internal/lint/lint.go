package lint

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/squitoey/atlas/internal/gitscan"
	"github.com/squitoey/atlas/internal/lint/deprecated"
	"github.com/squitoey/atlas/internal/lint/markdown"
	"github.com/squitoey/atlas/internal/lint/nocomments"
	"github.com/squitoey/atlas/internal/lint/rule"
	"github.com/squitoey/atlas/internal/lint/schemadebt"
	"github.com/squitoey/atlas/internal/lint/shellcheck"
	"github.com/squitoey/atlas/internal/lint/stricttypescript"
	"github.com/squitoey/atlas/internal/lint/testbehavior"
)

const MarkdownAllowlist = ".atlas/markdown-allowlist"

func Run(root string) ([]rule.Finding, error) {
	extra, err := readGlobs(filepath.Join(root, MarkdownAllowlist))
	if err != nil {
		return nil, err
	}
	rules := []rule.Rule{nocomments.Rule{}, markdown.New(extra), testbehavior.Rule{}}
	repoRules := []rule.RepoRule{stricttypescript.Rule{}, deprecated.Rule{}, schemadebt.Rule{}}
	names, err := gitscan.Files(root)
	if err != nil {
		return nil, err
	}
	var findings []rule.Finding
	var files []rule.File
	for _, name := range names {
		if skipped(name) {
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
	required, err := shellcheck.ReadRequired(root)
	if err != nil {
		return nil, err
	}
	shell, err := shellcheck.Check(root, files, required)
	if err != nil {
		return nil, err
	}
	findings = append(findings, shell...)
	slices.SortStableFunc(findings, func(a, b rule.Finding) int {
		return cmp.Or(cmp.Compare(a.Path, b.Path), cmp.Compare(a.Line, b.Line), cmp.Compare(a.Rule, b.Rule))
	})
	return findings, nil
}

var skippedDirs = []string{"testdata", "node_modules"}

func skipped(name string) bool {
	for _, dir := range strings.Split(path.Dir(name), "/") {
		if slices.Contains(skippedDirs, dir) {
			return true
		}
	}
	return false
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
		if err := markdown.ValidGlob(glob); err != nil {
			return nil, fmt.Errorf("%s: bad pattern %q: %w", MarkdownAllowlist, glob, err)
		}
		globs = append(globs, glob)
	}
	return globs, nil
}
