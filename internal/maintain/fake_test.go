package maintain

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

var sweepNow = time.Date(2026, 12, 26, 10, 30, 0, 0, time.UTC)

type request struct {
	method, path, query string
	header              http.Header
}

type fakeServices struct {
	srv       *httptest.Server
	mu        sync.Mutex
	requests  []request
	responses map[string]string
	status    int
}

func fixture(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func newFake(t *testing.T, responses map[string]string) *fakeServices {
	t.Helper()
	f := &fakeServices{responses: responses, status: http.StatusOK}
	f.srv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.requests = append(f.requests, request{r.Method, r.URL.Path, r.URL.RawQuery, r.Header.Clone()})
		status := f.status
		f.mu.Unlock()
		body, ok := f.responses[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeServices) options(env map[string]string) Options {
	return Options{
		Since:       24 * time.Hour,
		Now:         sweepNow,
		Client:      f.srv.Client(),
		Getenv:      func(k string) string { return env[k] },
		RollbarBase: f.srv.URL,
	}
}

var bothTokens = map[string]string{RollbarTokenEnv: "rollbar-read", PostHogTokenEnv: "posthog-read"}
