package terms_test

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/squitoey/atlas/internal/terms"
)

func TestFindMatchesTermsWhateverTheirCase(t *testing.T) {
	list, err := terms.Parse("Acme Corp\nwidget.example\n")
	if err != nil {
		t.Fatal(err)
	}
	got := list.Find("clean line\nbuilt for ACME corp\nsee https://WIDGET.example/x and acme corp\n")
	want := []terms.Match{{Line: 2, Term: 1}, {Line: 3, Term: 1}, {Line: 3, Term: 2}}
	if !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestFindReturnsNothingForCleanText(t *testing.T) {
	list, err := terms.Parse("acme\n")
	if err != nil {
		t.Fatal(err)
	}
	if got := list.Find("nothing private here\n"); len(got) != 0 {
		t.Fatalf("got %v, want no matches", got)
	}
}

func TestParseRefusesAListWithNoTermsSoTheCheckFailsClosed(t *testing.T) {
	_, err := terms.Parse("\n   \n")
	if !errors.Is(err, terms.ErrNoTerms) {
		t.Fatalf("got %v, want ErrNoTerms", err)
	}
}

func TestLoadPrefersTheEnvironmentSoCIReadsItsSecret(t *testing.T) {
	t.Setenv(terms.EnvList, "from-env\n")
	t.Setenv("XDG_CONFIG_HOME", writeList(t, "from-file\n"))
	list, err := terms.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Find("from-env")) != 1 || len(list.Find("from-file")) != 0 {
		t.Fatal("expected the environment list, not the file")
	}
}

func TestLoadReadsTheConfigFileWhenTheEnvironmentIsUnset(t *testing.T) {
	unsetEnv(t, terms.EnvList)
	t.Setenv("XDG_CONFIG_HOME", writeList(t, "from-file\n"))
	list, err := terms.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Find("from-file")) != 1 {
		t.Fatal("expected the file list")
	}
}

func TestLoadFailsClosedWhenNoListExists(t *testing.T) {
	unsetEnv(t, terms.EnvList)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if _, err := terms.Load(); !errors.Is(err, terms.ErrNoTerms) {
		t.Fatalf("got %v, want ErrNoTerms", err)
	}
}

func TestLoadFailsClosedWhenTheEnvironmentListIsEmpty(t *testing.T) {
	t.Setenv(terms.EnvList, "")
	if _, err := terms.Load(); !errors.Is(err, terms.ErrNoTerms) {
		t.Fatalf("got %v, want ErrNoTerms", err)
	}
}

func writeList(t *testing.T, body string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "atlas"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "atlas", "private-terms"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

func unsetEnv(t *testing.T, key string) {
	t.Helper()
	t.Setenv(key, "")
	if err := os.Unsetenv(key); err != nil {
		t.Fatal(err)
	}
}
