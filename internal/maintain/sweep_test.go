package maintain

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestSweepNamesTheMissingTokenBeforeCallingAnything(t *testing.T) {
	f := newFake(t, map[string]string{})
	cfg := mustParse(t, fullConfig)
	cases := map[string]struct {
		env  map[string]string
		want string
	}{
		"rollbar": {map[string]string{PostHogTokenEnv: "p"}, "rollbar is configured in .atlas/maintain but ATLAS_ROLLBAR_TOKEN is not set"},
		"posthog": {map[string]string{RollbarTokenEnv: "r"}, "posthog is configured in .atlas/maintain but ATLAS_POSTHOG_TOKEN is not set"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := Sweep(context.Background(), cfg, f.options(c.env))
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("err %v, want %q", err, c.want)
			}
			if len(f.requests) != 0 {
				t.Fatalf("called %+v before checking tokens", f.requests)
			}
		})
	}
}

func TestSweepNeedsNoTokenForAServiceThatIsNotConfigured(t *testing.T) {
	f := newFake(t, map[string]string{RollbarTopActiveItems: `{"err":0,"result":[]}`})
	_, err := Sweep(context.Background(), mustParse(t, "rollbar project a/b\n"), f.options(map[string]string{RollbarTokenEnv: "r"}))
	if err != nil {
		t.Fatal(err)
	}
}

func TestSweepRefusesANonPositiveSince(t *testing.T) {
	f := newFake(t, map[string]string{})
	opt := f.options(bothTokens)
	opt.Since = 0
	if _, err := Sweep(context.Background(), mustParse(t, "rollbar project a/b\n"), opt); err == nil {
		t.Fatal("since 0 accepted")
	}
}

func TestSweepOnlySendsGetRequestsAndCorrelatesAnErrorWithADropOnTheSamePath(t *testing.T) {
	f := newFake(t, map[string]string{
		RollbarTopActiveItems: fixture(t, "rollbar_top_active_items.json"),
		insightPath:           fixture(t, "posthog_trends_insight.json"),
	})
	cfg := mustParse(t, "rollbar project acme/web\nposthog host "+f.srv.URL+"\nposthog project 7\nposthog insight 41 Checkout completed\n")
	got, err := Sweep(context.Background(), cfg, f.options(bothTokens))
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range f.requests {
		if r.method != http.MethodGet {
			t.Fatalf("sent %s %s; the sweep is read-only", r.method, r.path)
		}
	}
	byKey := map[string]Finding{}
	for _, g := range got {
		byKey[g.Key] = g
	}
	if c := byKey["rollbar-item-2071"].Correlates; !slices.Equal(c, []string{"posthog-insight-41"}) {
		t.Fatalf("rollbar correlates %v", c)
	}
	if c := byKey["posthog-insight-41"].Correlates; !slices.Equal(c, []string{"rollbar-item-2071"}) {
		t.Fatalf("posthog correlates %v", c)
	}
	if c := byKey["rollbar-item-2080"].Correlates; c == nil || len(c) != 0 {
		t.Fatalf("unrelated item correlates %v", c)
	}
	body, err := json.Marshal(byKey["rollbar-item-2080"])
	if err != nil {
		t.Fatal(err)
	}
	want := `{"source":"rollbar","key":"rollbar-item-2080","title":"Slow query on search","level":"warning","count":230,"first_seen":"2026-12-25T11:00:00Z","last_seen":"2026-12-26T09:00:00Z","link":"https://rollbar.com/acme/web/items/1011/","correlates":[]}`
	if string(body) != want {
		t.Fatalf("json %s\nwant %s", body, want)
	}
}

func at(h int) time.Time { return time.Date(2026, 12, 25, h, 0, 0, 0, time.UTC) }

func TestCorrelateNeedsBothOverlappingWindowsAndASharedToken(t *testing.T) {
	cases := []struct {
		name        string
		title       string
		first, last time.Time
		want        bool
	}{
		{"same path, overlapping", "500 on /checkout/pay", at(3), at(5), true},
		{"same path, touching at the edge", "500 on /checkout/pay", at(10), at(12), true},
		{"same path, before the drop", "500 on /checkout/pay", at(0), at(1), false},
		{"other path, overlapping", "500 on /search", at(3), at(5), false},
		{"only ignored words shared", "Error: the null", at(3), at(5), false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			fs := []Finding{
				{Source: "rollbar", Key: "r", Title: c.title, FirstSeen: c.first, LastSeen: c.last},
				{Source: "posthog", Key: "p", label: "Checkout error: the null funnel", FirstSeen: at(2), LastSeen: at(10)},
			}
			Correlate(fs)
			if got := len(fs[0].Correlates) == 1 && len(fs[1].Correlates) == 1; got != c.want {
				t.Fatalf("correlated %v, want %v: %+v", got, c.want, fs)
			}
		})
	}
}

func TestCorrelateNeverPairsTwoFindingsFromTheSameTool(t *testing.T) {
	fs := []Finding{
		{Source: "rollbar", Key: "a", Title: "checkout failed", FirstSeen: at(1), LastSeen: at(5), label: "checkout failed"},
		{Source: "rollbar", Key: "b", Title: "checkout slow", FirstSeen: at(1), LastSeen: at(5), label: "checkout slow"},
	}
	Correlate(fs)
	if len(fs[0].Correlates)+len(fs[1].Correlates) != 0 {
		t.Fatalf("paired %+v", fs)
	}
}

func TestSummaryListsEachFindingWithItsKeyAndCorrelates(t *testing.T) {
	got := Summary([]Finding{
		{Source: "rollbar", Key: "rollbar-item-1", Level: "error", Title: "boom", Count: 3, Correlates: []string{"posthog-insight-2"}},
		{Source: "posthog", Key: "posthog-insight-2", Level: "drop", Title: "Pay fell 40%: 10 to 6", Count: 6},
	}, 24*time.Hour)
	want := "atlas maintain: 2 finding(s) in the last 24h0m0s\n" +
		"- rollbar-item-1 rollbar error: boom (3), correlates posthog-insight-2\n" +
		"- posthog-insight-2 posthog drop: Pay fell 40%: 10 to 6 (6)\n"
	if got != want {
		t.Fatalf("summary %q\nwant %q", got, want)
	}
}
