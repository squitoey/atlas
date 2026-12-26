package maintain

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const fullConfig = `rollbar project acme/web
rollbar min-level error
rollbar environment production
rollbar environment staging

posthog host https://analytics.example.com
posthog project 7
posthog insight 41 Checkout completed
posthog insight 42 Sign up funnel
posthog drop-threshold 35%
`

func TestParseReadsEveryLineForm(t *testing.T) {
	cfg, err := Parse(fullConfig)
	if err != nil {
		t.Fatal(err)
	}
	r := cfg.Rollbar
	if r == nil || r.Project != "acme/web" || r.MinLevel != "error" || !slices.Equal(r.Environments, []string{"production", "staging"}) {
		t.Fatalf("rollbar %+v", r)
	}
	p := cfg.PostHog
	if p == nil || p.Host != "https://analytics.example.com" || p.Project != "7" || p.DropThreshold != 35 {
		t.Fatalf("posthog %+v", p)
	}
	want := []Insight{{ID: "41", Label: "Checkout completed"}, {ID: "42", Label: "Sign up funnel"}}
	if !slices.Equal(p.Insights, want) {
		t.Fatalf("insights %+v, want %+v", p.Insights, want)
	}
}

func TestParseDefaultsMinLevelToWarningAndThresholdToTwenty(t *testing.T) {
	cfg, err := Parse("rollbar project a/b\nposthog host https://h.example.com/\nposthog project 1\nposthog insight 2 Two\nposthog drop-threshold 12.5\n")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Rollbar.MinLevel != "warning" {
		t.Fatalf("min level %q", cfg.Rollbar.MinLevel)
	}
	if cfg.PostHog.DropThreshold != 12.5 || cfg.PostHog.Host != "https://h.example.com" {
		t.Fatalf("posthog %+v", cfg.PostHog)
	}
	cfg, err = Parse("posthog host https://h.example.com\nposthog project 1\nposthog insight 2 Two\n")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Rollbar != nil || cfg.PostHog.DropThreshold != DefaultDropThreshold {
		t.Fatalf("cfg %+v %+v", cfg.Rollbar, cfg.PostHog)
	}
}

func TestParseRefusesBadLinesNamingTheLine(t *testing.T) {
	ok := "rollbar project a/b\n"
	cases := map[string]struct{ src, want string }{
		"unknown service":       {"sentry project x\n", "line 1: unknown service"},
		"too short":             {"rollbar project\n", "line 1: \"rollbar project\" needs"},
		"project without slash": {"rollbar project web\n", "<account>/<project>"},
		"project twice":         {ok + "rollbar project c/d\n", "line 2: rollbar project is set twice"},
		"bad level":             {ok + "rollbar min-level loud\n", "min-level must be"},
		"level twice":           {ok + "rollbar min-level error\nrollbar min-level info\n", "line 3: rollbar min-level is set twice"},
		"two environments":      {ok + "rollbar environment a b\n", "takes one value"},
		"unknown rollbar":       {ok + "rollbar token abc\n", "unknown rollbar setting"},
		"http host":             {"posthog host http://h.example.com\n", "https URL"},
		"host with path":        {"posthog host https://h.example.com/api\n", "https URL"},
		"text project":          {"posthog project seven\n", "numeric project id"},
		"insight without label": {"posthog insight 4 \n", "numeric insight id and a label"},
		"insight text id":       {"posthog insight four Four\n", "numeric insight id"},
		"insight twice":         {"posthog insight 4 A\nposthog insight 4 B\n", "line 2: posthog insight 4 is listed twice"},
		"threshold zero":        {"posthog drop-threshold 0%\n", "above 0 and below 100"},
		"threshold hundred":     {"posthog drop-threshold 100\n", "above 0 and below 100"},
		"threshold text":        {"posthog drop-threshold lots\n", "above 0 and below 100"},
		"unknown posthog":       {"posthog key abc\n", "unknown posthog setting"},
		"empty":                 {"\n\n", "names no service"},
		"rollbar no project":    {"rollbar min-level error\n", "rollbar needs a project line"},
		"posthog no host":       {"posthog project 1\nposthog insight 2 Two\n", "posthog needs a host line"},
		"posthog no project":    {"posthog host https://h.example.com\nposthog insight 2 Two\n", "posthog needs a project line"},
		"posthog no insight":    {"posthog host https://h.example.com\nposthog project 1\n", "at least one insight"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := Parse(c.src)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("err %v, want it to contain %q", err, c.want)
			}
		})
	}
}

func TestLoadNamesTheMissingConfigFile(t *testing.T) {
	_, err := Load(t.TempDir())
	if err == nil || !strings.Contains(err.Error(), "no "+ConfigPath) {
		t.Fatalf("err %v", err)
	}
}

func TestLoadReadsTheRepositoryConfig(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, ".atlas"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ConfigPath), []byte(fullConfig), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(dir)
	if err != nil || cfg.Rollbar == nil || cfg.PostHog == nil {
		t.Fatalf("cfg %+v err %v", cfg, err)
	}
}
