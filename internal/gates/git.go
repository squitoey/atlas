package gates

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
)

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
