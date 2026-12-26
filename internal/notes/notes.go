package notes

import (
	"bytes"
	"fmt"
	"os/exec"
	"strings"
)

func Push(dir, remote string, refs ...string) error {
	var specs []string
	for _, ref := range refs {
		local, err := exists(dir, ref)
		if err != nil {
			return err
		}
		if !local {
			continue
		}
		if err := mergeRemote(dir, remote, ref); err != nil {
			return err
		}
		specs = append(specs, ref+":"+ref)
	}
	if len(specs) == 0 {
		return nil
	}
	_, err := Git(dir, append([]string{"push", "-q", "--no-verify", remote}, specs...)...)
	return err
}

func Fetch(dir, remote string, refs ...string) error {
	for _, ref := range refs {
		if err := mergeRemote(dir, remote, ref); err != nil {
			return err
		}
	}
	return nil
}

func mergeRemote(dir, remote, ref string) error {
	listed, err := Git(dir, "ls-remote", remote, ref)
	if err != nil {
		return err
	}
	if listed == "" {
		return nil
	}
	remoteRef := ref + "-remote"
	if _, err := Git(dir, "fetch", "-q", remote, "+"+ref+":"+remoteRef); err != nil {
		return err
	}
	_, err = Git(dir, "notes", "--ref="+ref, "merge", "-q", "-s", "cat_sort_uniq", remoteRef)
	return err
}

func exists(dir, ref string) (bool, error) {
	out, err := Git(dir, "for-each-ref", "--format=%(refname)", ref)
	if err != nil {
		return false, err
	}
	return out == ref, nil
}

func Git(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
	}
	return strings.TrimSpace(stdout.String()), nil
}
