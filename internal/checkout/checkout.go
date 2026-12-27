package checkout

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

const tempPrefix = "atlas-checkout-"

type Tree struct {
	repo string
	tmp  string
	dir  string
}

func Detached(repo, rev string) (*Tree, error) {
	tmp, err := os.MkdirTemp("", tempPrefix)
	if err != nil {
		return nil, err
	}
	t := &Tree{repo: repo, tmp: tmp, dir: filepath.Join(tmp, "tree")}
	if err := git(repo, "worktree", "add", "-q", "--detach", t.dir, rev); err != nil {
		return nil, errors.Join(err, removeTemp(tmp))
	}
	return t, nil
}

func (t *Tree) Dir() string {
	return t.dir
}

func (t *Tree) Remove() error {
	err := git(t.repo, "worktree", "remove", "--force", t.dir)
	return errors.Join(err, removeTemp(t.tmp))
}

func removeTemp(tmp string) error {
	if tmp == "" || !strings.HasPrefix(filepath.Base(tmp), tempPrefix) {
		return fmt.Errorf("refusing to remove %q: not an atlas temporary checkout", tmp)
	}
	return os.RemoveAll(tmp)
}

func git(dir string, args ...string) error {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = withoutRepositoryEnv()
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
	}
	return nil
}

func withoutRepositoryEnv() []string {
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
