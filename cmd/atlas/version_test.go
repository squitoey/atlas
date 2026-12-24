package main

import (
	"bytes"
	"testing"
)

func TestVersionPrintsTheReleaseVersionStampedAtBuild(t *testing.T) {
	old := version
	version = "1.2.3"
	t.Cleanup(func() { version = old })
	var stdout, stderr bytes.Buffer
	if code := run([]string{"version"}, &stdout, &stderr); code != 0 {
		t.Fatalf("exit %d, stderr %q", code, stderr.String())
	}
	if got, want := stdout.String(), "atlas 1.2.3\n"; got != want {
		t.Fatalf("stdout %q, want %q", got, want)
	}
}

func TestVersionWithoutAStampSaysDev(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := run([]string{"version"}, &stdout, &stderr); code != 0 {
		t.Fatalf("exit %d, stderr %q", code, stderr.String())
	}
	if got, want := stdout.String(), "atlas dev\n"; got != want {
		t.Fatalf("stdout %q, want %q", got, want)
	}
}
