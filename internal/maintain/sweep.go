package maintain

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode"
)

const (
	RollbarTokenEnv = "ATLAS_ROLLBAR_TOKEN" //nolint:gosec
	PostHogTokenEnv = "ATLAS_POSTHOG_TOKEN" //nolint:gosec
	maxBody         = 32 << 20
)

type Doer interface {
	Do(req *http.Request) (*http.Response, error)
}

type Options struct {
	Since       time.Duration
	Now         time.Time
	Client      Doer
	Getenv      func(string) string
	RollbarBase string
}

type Finding struct {
	Source     string    `json:"source"`
	Key        string    `json:"key"`
	Title      string    `json:"title"`
	Level      string    `json:"level"`
	Count      int       `json:"count"`
	FirstSeen  time.Time `json:"first_seen"`
	LastSeen   time.Time `json:"last_seen"`
	Link       string    `json:"link"`
	Correlates []string  `json:"correlates"`
	label      string
}

func Sweep(ctx context.Context, cfg Config, opt Options) ([]Finding, error) {
	if opt.Since <= 0 {
		return nil, errors.New("--since must be a positive duration such as 24h")
	}
	var rollbarToken, posthogToken string
	if cfg.Rollbar != nil {
		if rollbarToken = opt.Getenv(RollbarTokenEnv); rollbarToken == "" {
			return nil, fmt.Errorf("rollbar is configured in %s but %s is not set; give it a project access token with read scope", ConfigPath, RollbarTokenEnv)
		}
	}
	if cfg.PostHog != nil {
		if posthogToken = opt.Getenv(PostHogTokenEnv); posthogToken == "" {
			return nil, fmt.Errorf("posthog is configured in %s but %s is not set; give it a personal API key with read access to insights", ConfigPath, PostHogTokenEnv)
		}
	}
	var out []Finding
	if cfg.Rollbar != nil {
		f, err := sweepRollbar(ctx, *cfg.Rollbar, rollbarToken, opt)
		if err != nil {
			return nil, err
		}
		out = append(out, f...)
	}
	if cfg.PostHog != nil {
		f, err := sweepPostHog(ctx, *cfg.PostHog, posthogToken, opt)
		if err != nil {
			return nil, err
		}
		out = append(out, f...)
	}
	Correlate(out)
	return out, nil
}

func getJSON(ctx context.Context, client Doer, service, rawURL string, header http.Header, into any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, http.NoBody)
	if err != nil {
		return fmt.Errorf("%s: %w", service, err)
	}
	for k, v := range header {
		req.Header[k] = v
	}
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("%s: %w", service, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s answered HTTP %d for %s", service, resp.StatusCode, req.URL.Path)
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxBody)).Decode(into); err != nil {
		return fmt.Errorf("%s: unreadable response for %s: %w", service, req.URL.Path, err)
	}
	return nil
}

var ignoredTokens = map[string]bool{
	"the": true, "and": true, "for": true, "with": true, "from": true, "into": true,
	"error": true, "exception": true, "undefined": true, "null": true,
}

func tokens(s string) map[string]bool {
	out := map[string]bool{}
	for _, t := range strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	}) {
		if len(t) < 3 || ignoredTokens[t] || digits(t) {
			continue
		}
		out[t] = true
	}
	return out
}

func overlaps(a, b Finding) bool {
	return !a.FirstSeen.After(b.LastSeen) && !b.FirstSeen.After(a.LastSeen)
}

func shareToken(a, b string) bool {
	tb := tokens(b)
	for t := range tokens(a) {
		if tb[t] {
			return true
		}
	}
	return false
}

func Correlate(findings []Finding) {
	for i := range findings {
		if findings[i].Correlates == nil {
			findings[i].Correlates = []string{}
		}
	}
	for i := range findings {
		if findings[i].Source != "rollbar" {
			continue
		}
		for j := range findings {
			if findings[j].Source != "posthog" {
				continue
			}
			if overlaps(findings[i], findings[j]) && shareToken(findings[i].Title, findings[j].label) {
				findings[i].Correlates = append(findings[i].Correlates, findings[j].Key)
				findings[j].Correlates = append(findings[j].Correlates, findings[i].Key)
			}
		}
	}
}

func Summary(findings []Finding, since time.Duration) string {
	var b strings.Builder
	fmt.Fprintf(&b, "atlas maintain: %d finding(s) in the last %s\n", len(findings), since)
	for _, f := range findings {
		fmt.Fprintf(&b, "- %s %s %s: %s (%d)", f.Key, f.Source, f.Level, f.Title, f.Count)
		if len(f.Correlates) > 0 {
			fmt.Fprintf(&b, ", correlates %s", strings.Join(f.Correlates, ", "))
		}
		b.WriteString("\n")
	}
	return b.String()
}
