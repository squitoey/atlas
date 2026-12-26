package maintain

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"
)

func posthogConfig(t *testing.T, host, extra string) Config {
	t.Helper()
	cfg, err := Parse("posthog host " + host + "\nposthog project 7\nposthog insight 41 Checkout completed\n" + extra)
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

func dailySeries(label string, values ...float64) string {
	days := make([]string, len(values))
	data := make([]string, len(values))
	start := time.Date(2026, 12, 27, 0, 0, 0, 0, time.UTC).AddDate(0, 0, -len(values))
	for i, v := range values {
		days[i] = `"` + start.AddDate(0, 0, i).Format("2006-01-02") + `"`
		data[i] = fmt.Sprint(v)
	}
	return fmt.Sprintf(`{"label":%q,"data":[%s],"days":[%s]}`, label, strings.Join(data, ","), strings.Join(days, ","))
}

func insightBody(series ...string) string {
	return `{"id":41,"short_id":"aB3dE5fG","result":[` + strings.Join(series, ",") + `]}`
}

const insightPath = "/api/projects/7/insights/41/"

func TestPostHogComparesTheLastCompleteWindowWithThePreviousOne(t *testing.T) {
	f := newFake(t, map[string]string{insightPath: fixture(t, "posthog_trends_insight.json")})
	got, err := Sweep(context.Background(), posthogConfig(t, f.srv.URL, ""), f.options(bothTokens))
	if err != nil {
		t.Fatal(err)
	}
	req := f.requests[0]
	if req.method != http.MethodGet || req.query != "refresh=blocking" || req.header.Get("Authorization") != "Bearer posthog-read" {
		t.Fatalf("request %+v", req)
	}
	if len(got) != 1 {
		t.Fatalf("findings %+v", got)
	}
	g := got[0]
	if g.Source != "posthog" || g.Key != "posthog-insight-41" || g.Level != "drop" || g.Count != 70 {
		t.Fatalf("finding %+v", g)
	}
	if g.Title != "Checkout completed fell 30%: 100 to 70" {
		t.Fatalf("title %q", g.Title)
	}
	if !g.FirstSeen.Equal(time.Date(2026, 12, 25, 0, 0, 0, 0, time.UTC)) || !g.LastSeen.Equal(time.Date(2026, 12, 26, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("window %s to %s", g.FirstSeen, g.LastSeen)
	}
	if g.Link != f.srv.URL+"/project/7/insights/aB3dE5fG" {
		t.Fatalf("link %q", g.Link)
	}
}

func TestPostHogIgnoresTheIncompleteCurrentInterval(t *testing.T) {
	f := newFake(t, map[string]string{insightPath: insightBody(dailySeries("x", 100, 100, 100, 1))})
	got, err := Sweep(context.Background(), posthogConfig(t, f.srv.URL, ""), f.options(bothTokens))
	if err != nil || len(got) != 0 {
		t.Fatalf("findings %+v err %v", got, err)
	}
}

func TestPostHogFlagsADropAtTheThresholdAndNotOneBelowIt(t *testing.T) {
	cases := []struct {
		name      string
		extra     string
		current   float64
		wantFound bool
	}{
		{"default 20 percent, drop of 20", "", 80, true},
		{"default 20 percent, drop of 19", "", 81, false},
		{"configured 50 percent, drop of 30", "posthog drop-threshold 50%\n", 70, false},
		{"configured 50 percent, drop of 50", "posthog drop-threshold 50%\n", 50, true},
		{"a rise is never a drop", "", 150, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newFake(t, map[string]string{insightPath: insightBody(dailySeries("x", 100, 100, c.current, 3))})
			got, err := Sweep(context.Background(), posthogConfig(t, f.srv.URL, c.extra), f.options(bothTokens))
			if err != nil {
				t.Fatal(err)
			}
			if (len(got) == 1) != c.wantFound {
				t.Fatalf("findings %+v, want found %v", got, c.wantFound)
			}
		})
	}
}

func TestPostHogWindowCoversAsManyPointsAsSinceSpans(t *testing.T) {
	f := newFake(t, map[string]string{insightPath: insightBody(dailySeries("x", 50, 50, 50, 50, 50, 50, 50, 10, 10, 10, 10, 10, 10, 10, 0))})
	opt := f.options(bothTokens)
	opt.Since = 7 * 24 * time.Hour
	got, err := Sweep(context.Background(), posthogConfig(t, f.srv.URL, ""), opt)
	if err != nil || len(got) != 1 {
		t.Fatalf("findings %+v err %v", got, err)
	}
	if got[0].Title != "Checkout completed fell 80%: 350 to 70" || !got[0].FirstSeen.Equal(time.Date(2026, 12, 19, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("finding %+v", got[0])
	}
}

func TestPostHogReadsHourlyPoints(t *testing.T) {
	body := insightBody(`{"label":"x","data":[40,10,0],"days":["2026-12-26 08:00:00","2026-12-26 09:00:00","2026-12-26 10:00:00"]}`)
	f := newFake(t, map[string]string{insightPath: body})
	opt := f.options(bothTokens)
	opt.Since = time.Hour
	got, err := Sweep(context.Background(), posthogConfig(t, f.srv.URL, ""), opt)
	if err != nil || len(got) != 1 || got[0].Count != 10 {
		t.Fatalf("findings %+v err %v", got, err)
	}
}

func TestPostHogKeysEachSeriesOfAMultiSeriesInsight(t *testing.T) {
	f := newFake(t, map[string]string{insightPath: insightBody(dailySeries("web", 100, 100, 50, 0), dailySeries("app", 100, 100, 100, 0))})
	got, err := Sweep(context.Background(), posthogConfig(t, f.srv.URL, ""), f.options(bothTokens))
	if err != nil || len(got) != 1 {
		t.Fatalf("findings %+v err %v", got, err)
	}
	if got[0].Key != "posthog-insight-41-series-0" || !strings.HasPrefix(got[0].Title, "Checkout completed web fell 50%") {
		t.Fatalf("finding %+v", got[0])
	}
}

func TestPostHogRefusesAStepsFunnelBecauseItHasNoValuesOverTime(t *testing.T) {
	body := `{"id":41,"short_id":"x","result":[{"name":"viewed","order":0,"count":100},{"name":"paid","order":1,"count":40}]}`
	f := newFake(t, map[string]string{insightPath: body})
	_, err := Sweep(context.Background(), posthogConfig(t, f.srv.URL, ""), f.options(bothTokens))
	if err == nil || !strings.Contains(err.Error(), "posthog insight 41 (Checkout completed) has no values over time") {
		t.Fatalf("err %v", err)
	}
}

func TestPostHogReportsAnHTTPFailureAndAMissingInsight(t *testing.T) {
	f := newFake(t, map[string]string{insightPath: insightBody()})
	f.status = http.StatusForbidden
	_, err := Sweep(context.Background(), posthogConfig(t, f.srv.URL, ""), f.options(bothTokens))
	if err == nil || !strings.Contains(err.Error(), "posthog answered HTTP 403 for "+insightPath) {
		t.Fatalf("err %v", err)
	}
	f = newFake(t, map[string]string{})
	_, err = Sweep(context.Background(), posthogConfig(t, f.srv.URL, ""), f.options(bothTokens))
	if err == nil || !strings.Contains(err.Error(), "HTTP 404") {
		t.Fatalf("err %v", err)
	}
}
