package terms

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const EnvList = "ATLAS_PRIVATE_TERMS"

var ErrNoTerms = errors.New("no private terms: set " + EnvList + " or write one term per line to " + filepath.Join("~", ".config", "atlas", "private-terms"))

type List struct {
	terms []string
}

type Match struct {
	Line int
	Term int
}

func Load() (List, error) {
	if text, ok := os.LookupEnv(EnvList); ok {
		return Parse(text)
	}
	path, err := defaultPath()
	if err != nil {
		return List{}, err
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return List{}, ErrNoTerms
	}
	if err != nil {
		return List{}, fmt.Errorf("read private terms: %w", err)
	}
	return Parse(string(data))
}

func Parse(text string) (List, error) {
	var list List
	for line := range strings.Lines(text) {
		term := strings.ToLower(strings.TrimSpace(line))
		if term != "" {
			list.terms = append(list.terms, term)
		}
	}
	if len(list.terms) == 0 {
		return List{}, ErrNoTerms
	}
	return list, nil
}

func defaultPath() (string, error) {
	if dir := os.Getenv("XDG_CONFIG_HOME"); dir != "" {
		return filepath.Join(dir, "atlas", "private-terms"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("find home directory: %w", err)
	}
	return filepath.Join(home, ".config", "atlas", "private-terms"), nil
}

func (l List) Find(text string) []Match {
	var matches []Match
	number := 0
	for line := range strings.Lines(text) {
		number++
		lower := strings.ToLower(line)
		for i, term := range l.terms {
			if strings.Contains(lower, term) {
				matches = append(matches, Match{Line: number, Term: i + 1})
			}
		}
	}
	return matches
}
