package repoconfig

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
)

const (
	EvidenceConfig = ".atlas/evidence"
	GlossaryConfig = ".atlas/glossary"
)

func EvidenceDir(root string) (string, error) {
	return OnePath(root, EvidenceConfig, "evidence folder")
}

func GlossaryFile(root string) (string, error) {
	return OnePath(root, GlossaryConfig, "glossary file")
}

func OnePath(root, config, what string) (string, error) {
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
		return "", fmt.Errorf("%s must name one %s inside the repository, got %q", config, what, paths[0])
	}
	return p, nil
}
