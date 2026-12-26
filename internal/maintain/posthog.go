package maintain

import (
	"context"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"time"
)

const PostHogInsightDocs = "https://posthog.com/docs/api/insights"

type posthogInsight struct {
	ShortID string          `json:"short_id"`
	Result  []posthogSeries `json:"result"`
}

type posthogSeries struct {
	Label string    `json:"label"`
	Data  []float64 `json:"data"`
	Days  []string  `json:"days"`
}

var posthogDayLayouts = []string{time.RFC3339, "2006-01-02 15:04:05", "2006-01-02T15:04:05", "2006-01-02"}

func parseDay(s string) (time.Time, error) {
	for _, l := range posthogDayLayouts {
		if t, err := time.Parse(l, s); err == nil {
			return t.UTC(), nil
		}
	}
	return time.Time{}, fmt.Errorf("unreadable point time %q", s)
}

type windowChange struct {
	current, previous float64
	start, end        time.Time
}

func compareWindows(s posthogSeries, since time.Duration, now time.Time) (windowChange, bool, error) {
	if len(s.Days) != len(s.Data) {
		return windowChange{}, false, fmt.Errorf("series %q has %d times for %d values", s.Label, len(s.Days), len(s.Data))
	}
	if len(s.Days) < 2 {
		return windowChange{}, false, nil
	}
	times := make([]time.Time, len(s.Days))
	for i, d := range s.Days {
		t, err := parseDay(d)
		if err != nil {
			return windowChange{}, false, err
		}
		times[i] = t
	}
	interval := times[1].Sub(times[0])
	if interval <= 0 {
		return windowChange{}, false, fmt.Errorf("series %q points are not in time order", s.Label)
	}
	complete := 0
	for _, t := range times {
		if !t.Add(interval).After(now) {
			complete++
		}
	}
	n := max(1, int(math.Round(float64(since)/float64(interval))))
	if complete < 2*n {
		return windowChange{}, false, nil
	}
	var w windowChange
	for i := complete - 2*n; i < complete; i++ {
		if i < complete-n {
			w.previous += s.Data[i]
		} else {
			w.current += s.Data[i]
		}
	}
	w.start = times[complete-n]
	w.end = times[complete-1].Add(interval)
	return w, true, nil
}

func sweepPostHog(ctx context.Context, cfg PostHogConfig, token string, opt Options) ([]Finding, error) {
	header := http.Header{"Authorization": {"Bearer " + token}}
	var out []Finding
	for _, in := range cfg.Insights {
		path := fmt.Sprintf("/api/projects/%s/insights/%s/", cfg.Project, in.ID)
		var got posthogInsight
		if err := getJSON(ctx, opt.Client, "posthog", cfg.Host+path+"?"+url.Values{"refresh": {"blocking"}}.Encode(), header, &got); err != nil {
			return nil, err
		}
		for i, s := range got.Result {
			if len(s.Days) == 0 {
				return nil, fmt.Errorf("posthog insight %s (%s) has no values over time, as a steps funnel does; show it as a trend or as conversion over time so atlas can compare windows (%s)", in.ID, in.Label, PostHogInsightDocs)
			}
			w, ok, err := compareWindows(s, opt.Since, opt.Now)
			if err != nil {
				return nil, fmt.Errorf("posthog insight %s (%s): %w", in.ID, in.Label, err)
			}
			if !ok || w.previous <= 0 {
				continue
			}
			drop := (w.previous - w.current) / w.previous * 100
			if drop < cfg.DropThreshold {
				continue
			}
			key := "posthog-insight-" + in.ID
			label := in.Label
			if len(got.Result) > 1 {
				key = fmt.Sprintf("%s-series-%d", key, i)
				label = in.Label + " " + s.Label
			}
			out = append(out, Finding{
				Source:    "posthog",
				Key:       key,
				Title:     fmt.Sprintf("%s fell %.0f%%: %s to %s", label, drop, num(w.previous), num(w.current)),
				Level:     "drop",
				Count:     int(math.Round(w.current)),
				FirstSeen: w.start,
				LastSeen:  w.end,
				Link:      fmt.Sprintf("%s/project/%s/insights/%s", cfg.Host, cfg.Project, got.ShortID),
				label:     label,
			})
		}
	}
	return out, nil
}

func num(f float64) string {
	if f == math.Trunc(f) {
		return fmt.Sprintf("%.0f", f)
	}
	return fmt.Sprintf("%.1f", f)
}
