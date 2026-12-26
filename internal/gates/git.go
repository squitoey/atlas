package gates

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

const tempPrefix = "atlas-head-"

func cleanEnv() []string {
	out, err := exec.Command("git", "rev-parse", "--local-env-vars").Output()
	if err != nil {
		return os.Environ()
	}
	local := strings.Fields(string(out))
	env := make([]string, 0, len(os.Environ()))
	for _, kv := range os.Environ() {
		if name, _, _ := strings.Cut(kv, "="); !slices.Contains(local, name) {
			env = append(env, kv)
		}
	}
	return env
}

func git(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = cleanEnv()
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
	}
	return strings.TrimSpace(stdout.String()), nil
}

func publishedFile(dir, ref, name string) (string, bool, error) {
	listed, err := git(dir, "ls-tree", "--name-only", ref, "--", name)
	if err != nil {
		return "", false, err
	}
	if listed != name {
		return "", false, nil
	}
	body, err := git(dir, "cat-file", "blob", ref+":"+name)
	return body, err == nil, err
}

type HeadTree struct {
	repo string
	tmp  string
	dir  string
}

func Checkout(repo, sha string) (*HeadTree, error) {
	tmp, err := os.MkdirTemp("", tempPrefix)
	if err != nil {
		return nil, err
	}
	h := &HeadTree{repo: repo, tmp: tmp, dir: filepath.Join(tmp, "head")}
	if _, err := git(repo, "worktree", "add", "-q", "--detach", h.dir, sha); err != nil {
		return nil, errors.Join(err, removeTemp(tmp))
	}
	return h, nil
}

func (h *HeadTree) Dir() string {
	return h.dir
}

func (h *HeadTree) Remove() error {
	_, err := git(h.repo, "worktree", "remove", "--force", h.dir)
	return errors.Join(err, removeTemp(h.tmp))
}

func removeTemp(tmp string) error {
	if tmp == "" || !strings.HasPrefix(filepath.Base(tmp), tempPrefix) {
		return fmt.Errorf("refusing to remove %q: not an atlas head checkout", tmp)
	}
	return os.RemoveAll(tmp)
}
