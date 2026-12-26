package proof

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
)

var ErrNotRed = errors.New("the tests pass before the fix too, so they do not prove the bug; no red proof written")

type testFile struct {
	path string
	mode os.FileMode
	blob string
}

func Red(dir, base string, paths []string, stdout, stderr io.Writer) (string, error) {
	if len(paths) == 0 {
		return "", errors.New("name the test files that show the bug")
	}
	if err := requireClean(dir); err != nil {
		return "", err
	}
	command, err := testCommand(dir, Fast)
	if err != nil {
		return "", err
	}
	tree, err := treeOf(dir, "HEAD")
	if err != nil {
		return "", err
	}
	baseCommit, err := git(dir, "rev-parse", "--verify", base+"^{commit}")
	if err != nil {
		return "", fmt.Errorf("no commit before the fix at %s: %w", base, err)
	}
	baseTree, err := treeOf(dir, baseCommit)
	if err != nil {
		return "", err
	}
	files, err := testFiles(dir, paths)
	if err != nil {
		return "", err
	}
	if err := runOnBase(dir, baseCommit, command, files, stdout, stderr); err != nil {
		return "", err
	}
	n, _ := readNote(dir, tree)
	n.red = strings.Join(paths, " ") + " failed-before " + baseTree
	if err := writeNote(dir, n); err != nil {
		return "", err
	}
	return tree, nil
}

func testFiles(dir string, paths []string) ([]testFile, error) {
	files := make([]testFile, 0, len(paths))
	for _, p := range paths {
		if p == "" || strings.ContainsAny(p, " \t\r\n") || path.IsAbs(p) || path.Clean(p) != p || p == ".." || strings.HasPrefix(p, "../") {
			return nil, fmt.Errorf("test path %q must be a clean path from the repository root with no spaces", p)
		}
		entry, err := git(dir, "ls-tree", "--full-tree", "HEAD", "--", p)
		if err != nil {
			return nil, err
		}
		meta, name, _ := strings.Cut(entry, "\t")
		fields := strings.Fields(meta)
		if name != p || len(fields) != 3 || fields[1] != "blob" {
			return nil, fmt.Errorf("test path %q is not a file committed at HEAD", p)
		}
		mode := os.FileMode(0o644)
		if fields[0] == "100755" {
			mode = 0o755
		}
		files = append(files, testFile{path: p, mode: mode, blob: fields[2]})
	}
	return files, nil
}

func runOnBase(dir, baseCommit, command string, files []testFile, stdout, stderr io.Writer) (err error) {
	tmp, err := os.MkdirTemp("", "atlas-proof-red-")
	if err != nil {
		return err
	}
	defer func() {
		if rmErr := removeTemp(tmp); err == nil {
			err = rmErr
		}
	}()
	worktree := filepath.Join(tmp, "base")
	if _, err := git(dir, "worktree", "add", "-q", "--detach", worktree, baseCommit); err != nil {
		return err
	}
	defer func() {
		if _, rmErr := git(dir, "worktree", "remove", "--force", worktree); err == nil {
			err = rmErr
		}
	}()
	for _, f := range files {
		body, err := gitBytes(dir, "cat-file", "blob", f.blob)
		if err != nil {
			return err
		}
		target := filepath.Join(worktree, filepath.FromSlash(f.path))
		if err := os.MkdirAll(filepath.Dir(target), 0o750); err != nil {
			return err
		}
		if err := os.WriteFile(target, body, f.mode); err != nil {
			return err
		}
		if err := os.Chmod(target, f.mode); err != nil {
			return err
		}
	}
	runErr := runCommand(dir, worktree, command, stdout, stderr)
	var exit *exec.ExitError
	switch {
	case runErr == nil:
		return ErrNotRed
	case errors.As(runErr, &exit):
		return nil
	}
	return runErr
}

func removeTemp(tmp string) error {
	if tmp == "" || !strings.Contains(filepath.Base(tmp), "atlas-proof-red-") {
		return fmt.Errorf("refusing to remove %q: not a red-proof temp directory", tmp)
	}
	return os.RemoveAll(tmp)
}

func gitBytes(dir string, args ...string) ([]byte, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
	}
	return stdout.Bytes(), nil
}
