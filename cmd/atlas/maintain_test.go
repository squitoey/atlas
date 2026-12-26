package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/squitoey/atlas/internal/maintain"
)

func maintainRepo(t *testing.T, config string) {
	t.Helper()
	dir := t.TempDir()
	t.Chdir(dir)
	if config == "" {
		return
	}
	if err := os.MkdirAll(filepath.Join(dir, ".atlas"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, maintain.ConfigPath), []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
}

func fakeRollbar(t *testing.T, body string) maintainEnv {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != maintain.RollbarTopActiveItems {
			http.Error(w, "unexpected", http.StatusBadRequest)
			return
		}
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return maintainEnv{
		client:      srv.Client(),
		getenv:      func(k string) string { return map[string]string{maintain.RollbarTokenEnv: "r"}[k] },
		now:         func() time.Time { return time.Date(2026, 12, 26, 10, 30, 0, 0, time.UTC) },
		rollbarBase: srv.URL,
	}
}

const oneItem = `{"err":0,"result":[{"item":{"id":5,"counter":9,"level":40,"title":"boom","last_occurrence_timestamp":1798279200},"counts":[0,2]}]}`

func TestMaintainSweepWritesTheFindingsToOutAndTheSummaryToStdout(t *testing.T) {
	maintainRepo(t, "rollbar project a/b\n")
	out := filepath.Join(t.TempDir(), "findings.json")
	var stdout, stderr bytes.Buffer
	if code := runMaintainWith(fakeRollbar(t, oneItem), []string{"sweep", "--since", "2h", "--out", out}, &stdout, &stderr); code != 0 {
		t.Fatalf("exit %d; stderr %q", code, stderr.String())
	}
	if want := "atlas maintain: 1 finding(s) in the last 2h0m0s\n- rollbar-item-5 rollbar error: boom (2)\n"; stdout.String() != want {
		t.Fatalf("stdout %q, want %q", stdout.String(), want)
	}
	body, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	var got []maintain.Finding
	if err := json.Unmarshal(body, &got); err != nil || len(got) != 1 || got[0].Key != "rollbar-item-5" {
		t.Fatalf("findings %s err %v", body, err)
	}
}

func TestMaintainSweepPrintsAnEmptyListAsJSONWhenNothingIsFound(t *testing.T) {
	maintainRepo(t, "rollbar project a/b\n")
	var stdout, stderr bytes.Buffer
	if code := runMaintainWith(fakeRollbar(t, `{"err":0,"result":[]}`), []string{"sweep"}, &stdout, &stderr); code != 0 {
		t.Fatalf("exit %d; stderr %q", code, stderr.String())
	}
	if stdout.String() != "[]\n" || !strings.HasPrefix(stderr.String(), "atlas maintain: 0 finding(s)") {
		t.Fatalf("stdout %q stderr %q", stdout.String(), stderr.String())
	}
}

func TestMaintainSweepExitsTwoOnAMissingConfigOrToken(t *testing.T) {
	maintainRepo(t, "")
	var stdout, stderr bytes.Buffer
	if code := runMaintainWith(fakeRollbar(t, oneItem), []string{"sweep"}, &stdout, &stderr); code != 2 || !strings.Contains(stderr.String(), "no .atlas/maintain") {
		t.Fatalf("exit %d stderr %q", code, stderr.String())
	}
	maintainRepo(t, "rollbar project a/b\n")
	env := fakeRollbar(t, oneItem)
	env.getenv = func(string) string { return "" }
	stderr.Reset()
	if code := runMaintainWith(env, []string{"sweep"}, &stdout, &stderr); code != 2 || !strings.Contains(stderr.String(), "ATLAS_ROLLBAR_TOKEN is not set") {
		t.Fatalf("exit %d stderr %q", code, stderr.String())
	}
}

func TestMaintainRefusesAnUnknownSubcommandOrArgument(t *testing.T) {
	for _, args := range [][]string{{"maintain"}, {"maintain", "fix"}, {"maintain", "sweep", "extra"}, {"maintain", "sweep", "--since", "soon"}} {
		var stdout, stderr bytes.Buffer
		if code := run(args, &stdout, &stderr); code != 2 {
			t.Fatalf("%v: exit %d", args, code)
		}
	}
}
