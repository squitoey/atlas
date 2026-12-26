package migration

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/squitoey/atlas/internal/schema"
)

const (
	ConfigPath     = ".atlas/migrations"
	EvidenceConfig = ".atlas/evidence"
	GlossaryConfig = ".atlas/glossary"
)

type Config struct {
	Paths    []*regexp.Regexp
	Tests    []*regexp.Regexp
	Version  *regexp.Regexp
	Rollback *regexp.Regexp
}

func Load(root string) (*Config, error) {
	body, err := os.ReadFile(filepath.Join(root, ConfigPath))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return Parse(string(body))
}

func Parse(body string) (*Config, error) {
	c := &Config{}
	n := 0
	for line := range strings.Lines(body) {
		n++
		key, value, _ := strings.Cut(strings.TrimSpace(line), " ")
		value = strings.TrimSpace(value)
		if key == "" {
			continue
		}
		if value == "" {
			return nil, fmt.Errorf("%s:%d: %q needs a value", ConfigPath, n, key)
		}
		var err error
		switch key {
		case "path":
			c.Paths = append(c.Paths, Glob(value))
		case "test":
			c.Tests = append(c.Tests, Glob(value))
		case "version":
			c.Version, err = versionPattern(value)
		case "rollback":
			c.Rollback, err = regexp.Compile(value)
		default:
			err = errors.New("want `path <glob>`, `test <glob>`, `version <regex>` or `rollback <regex>`")
		}
		if err != nil {
			return nil, fmt.Errorf("%s:%d: %w", ConfigPath, n, err)
		}
	}
	if len(c.Paths) == 0 {
		return nil, fmt.Errorf("%s: no `path <glob>` line", ConfigPath)
	}
	if c.Version == nil {
		return nil, fmt.Errorf("%s: no `version <regex>` line", ConfigPath)
	}
	return c, nil
}

func versionPattern(value string) (*regexp.Regexp, error) {
	re, err := regexp.Compile(value)
	if err != nil {
		return nil, err
	}
	if re.NumSubexp() != 1 {
		return nil, fmt.Errorf("version %q needs exactly one capture group, has %d", value, re.NumSubexp())
	}
	return re, nil
}

func Glob(glob string) *regexp.Regexp {
	var b strings.Builder
	b.WriteString("^")
	for i := 0; i < len(glob); i++ {
		switch {
		case strings.HasPrefix(glob[i:], "**/"):
			b.WriteString("(?:.*/)?")
			i += 2
		case strings.HasPrefix(glob[i:], "**"):
			b.WriteString(".*")
			i++
		case glob[i] == '*':
			b.WriteString("[^/]*")
		case glob[i] == '?':
			b.WriteString("[^/]")
		default:
			b.WriteString(regexp.QuoteMeta(glob[i : i+1]))
		}
	}
	b.WriteString("$")
	return regexp.MustCompile(b.String())
}

func matchAny(globs []*regexp.Regexp, name string) bool {
	return slices.ContainsFunc(globs, func(g *regexp.Regexp) bool { return g.MatchString(name) })
}

func (c *Config) IsMigration(name string) bool {
	return matchAny(c.Paths, name)
}

func (c *Config) IsTest(name string) bool {
	return matchAny(c.Tests, name)
}

type Version []int

func (v Version) String() string {
	parts := make([]string, 0, len(v))
	for _, n := range v {
		parts = append(parts, strconv.Itoa(n))
	}
	return strings.Join(parts, ".")
}

func (v Version) Compare(o Version) int {
	for i := range max(len(v), len(o)) {
		a, b := 0, 0
		if i < len(v) {
			a = v[i]
		}
		if i < len(o) {
			b = o[i]
		}
		if a != b {
			return cmp.Compare(a, b)
		}
	}
	return 0
}

func (c *Config) VersionOf(name string) (Version, bool) {
	m := c.Version.FindStringSubmatch(path.Base(name))
	if m == nil {
		return nil, false
	}
	var v Version
	for _, part := range strings.FieldsFunc(m[1], func(r rune) bool { return r < '0' || r > '9' }) {
		n, err := strconv.Atoi(part)
		if err != nil {
			return nil, false
		}
		v = append(v, n)
	}
	return v, len(v) > 0
}

func (c *Config) Schema(files map[string]string) *schema.Schema {
	type entry struct {
		path    string
		version Version
		ok      bool
	}
	entries := make([]entry, 0, len(files))
	for name := range files {
		if c.IsMigration(name) {
			v, ok := c.VersionOf(name)
			entries = append(entries, entry{name, v, ok})
		}
	}
	slices.SortFunc(entries, func(a, b entry) int {
		switch {
		case a.ok && !b.ok:
			return -1
		case !a.ok && b.ok:
			return 1
		}
		return cmp.Or(a.version.Compare(b.version), cmp.Compare(a.path, b.path))
	})
	sources := make([]schema.Source, 0, len(entries))
	for _, e := range entries {
		sources = append(sources, schema.Source{Path: e.path, Body: files[e.path]})
	}
	return schema.Build(sources)
}

func EvidenceDir(root string) (string, error) {
	return onePath(root, EvidenceConfig, "evidence folder")
}

func GlossaryFile(root string) (string, error) {
	return onePath(root, GlossaryConfig, "glossary file")
}

func onePath(root, config, what string) (string, error) {
	body, err := os.ReadFile(filepath.Join(root, config))
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	var paths []string
	for l := range strings.Lines(string(body)) {
		if p := strings.TrimSpace(l); p != "" {
			paths = append(paths, p)
		}
	}
	switch len(paths) {
	case 0:
		return "", nil
	case 1:
	default:
		return "", fmt.Errorf("%s names %d paths; it takes one %s", config, len(paths), what)
	}
	p := path.Clean(strings.TrimPrefix(paths[0], "./"))
	if path.IsAbs(p) || p == "." || p == ".." || strings.HasPrefix(p, "../") {
		return "", fmt.Errorf("%s must name a %s inside the repository, got %q", config, what, paths[0])
	}
	return p, nil
}
