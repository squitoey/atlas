package shellcheck

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/squitoey/atlas/internal/lint/rule"
)

const (
	ID            = "shellcheck"
	Config        = ".atlas/shellcheck"
	Required      = "required"
	Binary        = "shellcheck"
	SkipMessage   = "atlas lint: shellcheck is not on PATH, so shell scripts were not checked; install it, or write " + Required + " in " + Config + " to fail instead"
	MissingPrefix = "shellcheck is not on PATH and " + Config + " requires it"
)

var shebang = regexp.MustCompile(`^#!\s*(?:\S*/)?(?:env\s+(?:-\S+\s+)*)?(?:sh|bash|dash|ksh)\b`)

func ReadRequired(root string) (bool, error) {
	body, err := os.ReadFile(filepath.Join(root, Config))
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	switch v := strings.TrimSpace(string(body)); v {
	case "":
		return false, nil
	case Required:
		return true, nil
	default:
		return false, fmt.Errorf("%s: want %q or nothing, got %q", Config, Required, v)
	}
}

func IsShell(f rule.File) bool {
	if f.Symlink {
		return false
	}
	switch path.Ext(f.Path) {
	case ".sh", ".bash":
		return true
	case "":
		first, _, _ := bytes.Cut(f.Src, []byte("\n"))
		return shebang.Match(first)
	}
	return false
}

type report struct {
	Comments []struct {
		File    string `json:"file"`
		Line    int    `json:"line"`
		Level   string `json:"level"`
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"comments"`
}

func Check(root string, files []rule.File, required bool) ([]rule.Finding, error) {
	var scripts []string
	for _, f := range files {
		if IsShell(f) {
			scripts = append(scripts, f.Path)
		}
	}
	if len(scripts) == 0 {
		return nil, nil
	}
	bin, err := exec.LookPath(Binary)
	if err != nil {
		if required {
			return nil, fmt.Errorf("%s; install shellcheck to check %d shell file(s)", MissingPrefix, len(scripts))
		}
		return []rule.Finding{{Rule: ID, Message: SkipMessage, Notice: true, Skipped: true}}, nil
	}
	args := append([]string{"-S", "warning", "-f", "json1", "--"}, scripts...)
	cmd := exec.Command(bin, args...)
	cmd.Dir = root
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err = cmd.Run()
	var exit *exec.ExitError
	if err != nil && (!errors.As(err, &exit) || exit.ExitCode() != 1) {
		return nil, fmt.Errorf("shellcheck: %w: %s", err, strings.TrimSpace(stderr.String()))
	}
	var r report
	if err := json.Unmarshal(stdout.Bytes(), &r); err != nil {
		return nil, fmt.Errorf("shellcheck output does not parse: %w", err)
	}
	findings := make([]rule.Finding, 0, len(r.Comments))
	for _, c := range r.Comments {
		findings = append(findings, rule.Finding{
			Path:    filepath.ToSlash(c.File),
			Line:    c.Line,
			Rule:    ID,
			Message: fmt.Sprintf("SC%d (%s): %s", c.Code, c.Level, c.Message),
		})
	}
	return findings, nil
}
