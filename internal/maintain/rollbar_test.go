package maintain

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"
)

func mustParse(t *testing.T, src string) Config {
	t.Helper()
	cfg, err := Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

func TestRollbarReadsTheTopActiveItemsReportFromDocsRollbarComReferenceGetTopActiveItems(t *testing.T) {
	f := newFake(t, map[string]string{RollbarTopActiveItems: fixture(t, "rollbar_top_active_items.json")})
	cfg := mustParse(t, "rollbar project acme/web\nrollbar environment production\nrollbar environment staging\n")
	got, err := Sweep(context.Background(), cfg, f.options(bothTokens))
	if err != nil {
		t.Fatal(err)
	}
	if len(f.requests) != 1 {
		t.Fatalf("requests %+v", f.requests)
	}
	req := f.requests[0]
	if req.method != http.MethodGet || req.path != RollbarTopActiveItems {
		t.Fatalf("request %s %s", req.method, req.path)
	}
	if req.query != "environments=production%2Cstaging&hours=24" {
		t.Fatalf("query %q", req.query)
	}
	if tok := req.header.Get("X-Rollbar-Access-Token"); tok != "rollbar-read" {
		t.Fatalf("token header %q", tok)
	}
	if len(got) != 2 {
		t.Fatalf("findings %+v", got)
	}
	e := got[0]
	want := Finding{
		Source:     "rollbar",
		Key:        "rollbar-item-2071",
		Title:      "TypeError in /checkout/pay: cannot read total",
		Level:      "error",
		Count:      13,
		FirstSeen:  time.Date(2026, 12, 25, 16, 0, 0, 0, time.UTC),
		LastSeen:   time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC),
		Link:       "https://rollbar.com/acme/web/items/1007/",
		Correlates: []string{},
		label:      "TypeError in /checkout/pay: cannot read total",
	}
	if e.Key != want.Key || e.Title != want.Title || e.Level != want.Level || e.Count != want.Count ||
		!e.FirstSeen.Equal(want.FirstSeen) || !e.LastSeen.Equal(want.LastSeen) || e.Link != want.Link || e.Source != want.Source {
		t.Fatalf("got %+v\nwant %+v", e, want)
	}
	if got[1].Key != "rollbar-item-2080" || got[1].Level != "warning" || got[1].Count != 230 {
		t.Fatalf("second %+v", got[1])
	}
}

func TestRollbarDropsItemsBelowTheMinimumLevelAndItemsWithNoOccurrencesInTheWindow(t *testing.T) {
	f := newFake(t, map[string]string{RollbarTopActiveItems: fixture(t, "rollbar_top_active_items.json")})
	got, err := Sweep(context.Background(), mustParse(t, "rollbar project a/b\nrollbar min-level error\n"), f.options(bothTokens))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Key != "rollbar-item-2071" {
		t.Fatalf("findings %+v", got)
	}
	got, err = Sweep(context.Background(), mustParse(t, "rollbar project a/b\nrollbar min-level info\n"), f.options(bothTokens))
	if err != nil {
		t.Fatal(err)
	}
	keys := make([]string, 0, len(got))
	for _, g := range got {
		keys = append(keys, g.Key)
	}
	if strings.Join(keys, " ") != "rollbar-item-2071 rollbar-item-2080 rollbar-item-2090" {
		t.Fatalf("keys %v", keys)
	}
}

func TestRollbarSinceRoundsUpToWholeHoursWithinTheReportLimit(t *testing.T) {
	f := newFake(t, map[string]string{RollbarTopActiveItems: `{"err":0,"result":[]}`})
	opt := f.options(bothTokens)
	opt.Since = 90 * time.Minute
	if _, err := Sweep(context.Background(), mustParse(t, "rollbar project a/b\n"), opt); err != nil {
		t.Fatal(err)
	}
	if f.requests[0].query != "hours=2" {
		t.Fatalf("query %q", f.requests[0].query)
	}
	opt.Since = 169 * time.Hour
	_, err := Sweep(context.Background(), mustParse(t, "rollbar project a/b\n"), opt)
	if err == nil || !strings.Contains(err.Error(), "1 to 168 hours") {
		t.Fatalf("err %v", err)
	}
}

func TestRollbarReportsAnErrorBodyAndAnHTTPFailure(t *testing.T) {
	f := newFake(t, map[string]string{RollbarTopActiveItems: `{"err":1,"message":"invalid access token"}`})
	_, err := Sweep(context.Background(), mustParse(t, "rollbar project a/b\n"), f.options(bothTokens))
	if err == nil || !strings.Contains(err.Error(), "rollbar refused the top active items report") {
		t.Fatalf("err %v", err)
	}
	f.status = http.StatusUnauthorized
	_, err = Sweep(context.Background(), mustParse(t, "rollbar project a/b\n"), f.options(bothTokens))
	if err == nil || !strings.Contains(err.Error(), "rollbar answered HTTP 401") {
		t.Fatalf("err %v", err)
	}
}
