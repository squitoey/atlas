package maintain

import (
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const ConfigPath = ".atlas/maintain"

const DefaultDropThreshold = 20.0

var levelRank = map[string]int{"debug": 10, "info": 20, "warning": 30, "error": 40, "critical": 50}

type Config struct {
	Rollbar *RollbarConfig
	PostHog *PostHogConfig
}

type RollbarConfig struct {
	Project      string
	MinLevel     string
	Environments []string
}

type PostHogConfig struct {
	Host          string
	Project       string
	Insights      []Insight
	DropThreshold float64
}

type Insight struct {
	ID    string
	Label string
}

func Load(root string) (Config, error) {
	body, err := os.ReadFile(filepath.Join(root, ConfigPath))
	if errors.Is(err, fs.ErrNotExist) {
		return Config{}, fmt.Errorf("no %s: list the services to sweep there, one setting per line", ConfigPath)
	}
	if err != nil {
		return Config{}, err
	}
	return Parse(string(body))
}

func Parse(src string) (Config, error) {
	var cfg Config
	n := 0
	for raw := range strings.Lines(src) {
		n++
		fields := strings.Fields(raw)
		if len(fields) == 0 {
			continue
		}
		if err := cfg.apply(fields); err != nil {
			return Config{}, fmt.Errorf("%s line %d: %w", ConfigPath, n, err)
		}
	}
	if err := cfg.complete(); err != nil {
		return Config{}, fmt.Errorf("%s: %w", ConfigPath, err)
	}
	return cfg, nil
}

func (c *Config) apply(f []string) error {
	if len(f) < 3 {
		return fmt.Errorf("%q needs a service, a setting and a value", strings.Join(f, " "))
	}
	switch f[0] {
	case "rollbar":
		if c.Rollbar == nil {
			c.Rollbar = &RollbarConfig{}
		}
		return c.Rollbar.apply(f[1], f[2:])
	case "posthog":
		if c.PostHog == nil {
			c.PostHog = &PostHogConfig{}
		}
		return c.PostHog.apply(f[1], f[2:])
	}
	return fmt.Errorf("unknown service %q; atlas maintain reads rollbar and posthog", f[0])
}

func one(setting string, v []string) (string, error) {
	if len(v) != 1 {
		return "", fmt.Errorf("%s takes one value, got %d", setting, len(v))
	}
	return v[0], nil
}

func setOnce(dst *string, setting, value string) error {
	if *dst != "" {
		return fmt.Errorf("%s is set twice", setting)
	}
	*dst = value
	return nil
}

func (r *RollbarConfig) apply(setting string, v []string) error {
	switch setting {
	case "project":
		p, err := one("rollbar project", v)
		if err != nil {
			return err
		}
		parts := strings.Split(p, "/")
		if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
			return fmt.Errorf("rollbar project must be <account>/<project> as in the item links, got %q", p)
		}
		return setOnce(&r.Project, "rollbar project", p)
	case "min-level":
		l, err := one("rollbar min-level", v)
		if err != nil {
			return err
		}
		if _, ok := levelRank[l]; !ok {
			return fmt.Errorf("rollbar min-level must be debug, info, warning, error or critical, got %q", l)
		}
		return setOnce(&r.MinLevel, "rollbar min-level", l)
	case "environment":
		e, err := one("rollbar environment", v)
		if err != nil {
			return err
		}
		r.Environments = append(r.Environments, e)
		return nil
	}
	return fmt.Errorf("unknown rollbar setting %q; use project, min-level or environment", setting)
}

func digits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func (p *PostHogConfig) apply(setting string, v []string) error {
	switch setting {
	case "host":
		h, err := one("posthog host", v)
		if err != nil {
			return err
		}
		u, err := url.Parse(h)
		if err != nil || u.Scheme != "https" || u.Host == "" || (u.Path != "" && u.Path != "/") || u.RawQuery != "" {
			return fmt.Errorf("posthog host must be an https URL with no path, got %q", h)
		}
		return setOnce(&p.Host, "posthog host", "https://"+u.Host)
	case "project":
		id, err := one("posthog project", v)
		if err != nil {
			return err
		}
		if !digits(id) {
			return fmt.Errorf("posthog project must be the numeric project id, got %q", id)
		}
		return setOnce(&p.Project, "posthog project", id)
	case "insight":
		if len(v) < 2 || !digits(v[0]) {
			return errors.New("posthog insight takes a numeric insight id and a label")
		}
		for _, in := range p.Insights {
			if in.ID == v[0] {
				return fmt.Errorf("posthog insight %s is listed twice", v[0])
			}
		}
		p.Insights = append(p.Insights, Insight{ID: v[0], Label: strings.Join(v[1:], " ")})
		return nil
	case "drop-threshold":
		t, err := one("posthog drop-threshold", v)
		if err != nil {
			return err
		}
		if p.DropThreshold != 0 {
			return errors.New("posthog drop-threshold is set twice")
		}
		n, err := strconv.ParseFloat(strings.TrimSuffix(t, "%"), 64)
		if err != nil || n <= 0 || n >= 100 {
			return fmt.Errorf("posthog drop-threshold must be a percentage above 0 and below 100, such as 20%%, got %q", t)
		}
		p.DropThreshold = n
		return nil
	}
	return fmt.Errorf("unknown posthog setting %q; use host, project, insight or drop-threshold", setting)
}

func (c *Config) complete() error {
	if c.Rollbar == nil && c.PostHog == nil {
		return errors.New("names no service; add rollbar or posthog lines")
	}
	if r := c.Rollbar; r != nil {
		if r.Project == "" {
			return errors.New("rollbar needs a project line: rollbar project <account>/<project>")
		}
		if r.MinLevel == "" {
			r.MinLevel = "warning"
		}
	}
	if p := c.PostHog; p != nil {
		switch {
		case p.Host == "":
			return errors.New("posthog needs a host line: posthog host <https url>")
		case p.Project == "":
			return errors.New("posthog needs a project line: posthog project <id>")
		case len(p.Insights) == 0:
			return errors.New("posthog needs at least one insight line: posthog insight <id> <label>")
		}
		if p.DropThreshold == 0 {
			p.DropThreshold = DefaultDropThreshold
		}
	}
	return nil
}
