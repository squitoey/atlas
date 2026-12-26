package baseline

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/squitoey/atlas/internal/lint/rule"
)

const Path = ".atlas/lint-baseline"

type Key struct {
	Path string
	Rule string
}

type Counts map[Key]int

type Shrink struct {
	Key
	From int
	To   int
}

func Count(findings []rule.Finding) Counts {
	counts := Counts{}
	for _, f := range findings {
		counts[Key{Path: f.Path, Rule: f.Rule}]++
	}
	return counts
}

func Read(root string) (Counts, bool, error) {
	body, err := os.ReadFile(filepath.Join(root, Path))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	counts := Counts{}
	n := 0
	for line := range strings.Lines(string(body)) {
		n++
		line = strings.TrimSuffix(line, "\n")
		if line == "" {
			continue
		}
		fields := strings.Split(line, "\t")
		if len(fields) != 3 {
			return nil, false, fmt.Errorf("%s:%d: want path<TAB>rule<TAB>count", Path, n)
		}
		count, err := strconv.Atoi(fields[2])
		if err != nil || count < 1 {
			return nil, false, fmt.Errorf("%s:%d: count %q is not a positive number", Path, n, fields[2])
		}
		counts[Key{Path: fields[0], Rule: fields[1]}] = count
	}
	return counts, true, nil
}

func Write(root string, findings []rule.Finding) error {
	counts := Count(findings)
	keys := sortedKeys(counts)
	var b strings.Builder
	for _, k := range keys {
		fmt.Fprintf(&b, "%s\t%s\t%d\n", k.Path, k.Rule, counts[k])
	}
	file := filepath.Join(root, Path)
	if err := os.MkdirAll(filepath.Dir(file), 0o750); err != nil {
		return err
	}
	return os.WriteFile(file, []byte(b.String()), 0o600)
}

func Compare(base Counts, findings []rule.Finding) (over []rule.Finding, shrink []Shrink) {
	now := Count(findings)
	for _, f := range findings {
		k := Key{Path: f.Path, Rule: f.Rule}
		if now[k] > base[k] {
			over = append(over, f)
		}
	}
	for _, k := range sortedKeys(base) {
		if now[k] < base[k] {
			shrink = append(shrink, Shrink{Key: k, From: base[k], To: now[k]})
		}
	}
	return over, shrink
}

func sortedKeys(counts Counts) []Key {
	keys := make([]Key, 0, len(counts))
	for k := range counts {
		keys = append(keys, k)
	}
	slices.SortFunc(keys, func(a, b Key) int {
		return cmp.Or(cmp.Compare(a.Path, b.Path), cmp.Compare(a.Rule, b.Rule))
	})
	return keys
}
