package runner

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/tungstengo/parity/scenario"
)

// app returns a test server that answers each path with the given status.
func app(t *testing.T, statuses map[string]int) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		status, ok := statuses[r.URL.Path]
		if !ok {
			status = http.StatusNotFound
		}
		if status >= 300 && status < 400 {
			w.Header().Set("Location", "/elsewhere")
		}
		w.WriteHeader(status)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func run(t *testing.T, oldApp, newApp *httptest.Server, steps ...scenario.Step) Result {
	t.Helper()
	cfg := &scenario.Config{
		Old: scenario.Side{URL: oldApp.URL},
		New: scenario.Side{URL: newApp.URL},
	}
	return New(cfg).Run(context.Background(), &scenario.Scenario{Name: "test", Steps: steps})
}

func TestRunMatchingApps(t *testing.T) {
	routes := map[string]int{"/": 200, "/posts": 200, "/login": 302}
	res := run(t, app(t, routes), app(t, routes),
		scenario.Step{Get: "/"},
		scenario.Step{Get: "posts"},
		scenario.Step{Get: "/login", Expect: &scenario.Expect{Status: 302}},
		scenario.Step{Get: "/missing"},
	)

	if res.Failed() {
		t.Fatalf("expected no differences, got %+v", res.Steps)
	}
	if len(res.Steps) != 4 {
		t.Fatalf("ran %d steps, want 4", len(res.Steps))
	}
	if got := res.Steps[2].NewStatus; got != 302 {
		t.Fatalf("redirect was followed: status %d, want 302", got)
	}
}

func TestRunFindsStatusDifference(t *testing.T) {
	res := run(t,
		app(t, map[string]int{"/": 200, "/posts": 200}),
		app(t, map[string]int{"/": 200, "/posts": 500}),
		scenario.Step{Get: "/"},
		scenario.Step{Get: "/posts"},
	)

	if !res.Failed() {
		t.Fatal("expected a difference")
	}
	if !res.Steps[0].Passed() {
		t.Fatalf("step 1 should pass: %+v", res.Steps[0])
	}

	s := res.Steps[1]
	if s.OldStatus != 200 || s.NewStatus != 500 {
		t.Fatalf("statuses = %d/%d, want 200/500", s.OldStatus, s.NewStatus)
	}
	if len(s.Diffs) != 1 || s.Diffs[0] != "status: old 200, new 500" {
		t.Fatalf("diffs = %q", s.Diffs)
	}
}

func TestRunExpectStatus(t *testing.T) {
	routes := map[string]int{"/": 200}
	res := run(t, app(t, routes), app(t, routes),
		scenario.Step{Get: "/", Expect: &scenario.Expect{Status: 302}},
	)

	diffs := res.Steps[0].Diffs
	want := []string{"expect: old status 200, want 302", "expect: new status 200, want 302"}
	if strings.Join(diffs, "|") != strings.Join(want, "|") {
		t.Fatalf("diffs = %q, want %q", diffs, want)
	}
}

func TestRunStopsOnRequestError(t *testing.T) {
	down := app(t, nil)
	down.Close()

	res := run(t, app(t, map[string]int{"/": 200}), down,
		scenario.Step{Get: "/"},
		scenario.Step{Get: "/"},
	)

	if len(res.Steps) != 1 {
		t.Fatalf("ran %d steps after an error, want 1", len(res.Steps))
	}
	if err := res.Steps[0].Err; err == nil || !strings.HasPrefix(err.Error(), "new:") {
		t.Fatalf("err = %v, want a new-side error", err)
	}
}
