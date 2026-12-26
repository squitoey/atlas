package maintain

import (
	"cmp"
	"context"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	DefaultRollbarBase    = "https://api.rollbar.com"
	RollbarTopActiveItems = "/api/1/reports/top_active_items"
	RollbarTopActiveDocs  = "https://docs.rollbar.com/reference/get-top-active-items"
	rollbarMaxHours       = 168
)

type rollbarResponse struct {
	Err     int    `json:"err"`
	Message string `json:"message"`
	Result  []struct {
		Item struct {
			ID                      int64  `json:"id"`
			Counter                 int64  `json:"counter"`
			Environment             string `json:"environment"`
			LastOccurrenceTimestamp int64  `json:"last_occurrence_timestamp"`
			Level                   int    `json:"level"`
			Title                   string `json:"title"`
		} `json:"item"`
		Counts []int `json:"counts"`
	} `json:"result"`
}

func levelName(rank int) string {
	best := ""
	for name, r := range levelRank {
		if r <= rank && (best == "" || r > levelRank[best]) {
			best = name
		}
	}
	if best == "" {
		return "debug"
	}
	return best
}

func rollbarHours(since time.Duration) (int, error) {
	h := int((since + time.Hour - 1) / time.Hour)
	if h < 1 || h > rollbarMaxHours {
		return 0, fmt.Errorf("rollbar reports cover 1 to %d hours (%s), so --since %s is out of range", rollbarMaxHours, RollbarTopActiveDocs, since)
	}
	return h, nil
}

func sweepRollbar(ctx context.Context, cfg RollbarConfig, token string, opt Options) ([]Finding, error) {
	hours, err := rollbarHours(opt.Since)
	if err != nil {
		return nil, err
	}
	q := url.Values{"hours": {strconv.Itoa(hours)}}
	if len(cfg.Environments) > 0 {
		q.Set("environments", strings.Join(cfg.Environments, ","))
	}
	base := cmp.Or(opt.RollbarBase, DefaultRollbarBase)
	var resp rollbarResponse
	header := http.Header{"X-Rollbar-Access-Token": {token}}
	if err := getJSON(ctx, opt.Client, "rollbar", base+RollbarTopActiveItems+"?"+q.Encode(), header, &resp); err != nil {
		return nil, err
	}
	if resp.Err != 0 {
		return nil, fmt.Errorf("rollbar refused the top active items report (%s): err %d", RollbarTopActiveDocs, resp.Err)
	}
	minRank := levelRank[cfg.MinLevel]
	var out []Finding
	for _, r := range resp.Result {
		if r.Item.Level < minRank {
			continue
		}
		total, first := 0, -1
		for i, c := range r.Counts {
			total += c
			if c > 0 && first < 0 {
				first = i
			}
		}
		if total == 0 {
			continue
		}
		start := opt.Now.Truncate(time.Hour).Add(-time.Duration(len(r.Counts)-1) * time.Hour)
		out = append(out, Finding{
			Source:    "rollbar",
			Key:       "rollbar-item-" + strconv.FormatInt(r.Item.ID, 10),
			Title:     r.Item.Title,
			Level:     levelName(r.Item.Level),
			Count:     total,
			FirstSeen: start.Add(time.Duration(first) * time.Hour).UTC(),
			LastSeen:  time.Unix(r.Item.LastOccurrenceTimestamp, 0).UTC(),
			Link:      fmt.Sprintf("https://rollbar.com/%s/items/%d/", cfg.Project, r.Item.Counter),
			label:     r.Item.Title,
		})
	}
	slices.SortStableFunc(out, func(a, b Finding) int {
		return cmp.Or(cmp.Compare(levelRank[b.Level], levelRank[a.Level]), cmp.Compare(b.Count, a.Count))
	})
	return out, nil
}
