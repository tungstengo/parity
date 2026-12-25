package runner

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"

	"github.com/tungstengo/parity/scenario"
)

// fakeLaravel mimics the session, CSRF and login behaviour of a Laravel app.
type fakeLaravel struct {
	csrfHeader    string // header the app reads the token from
	afterLogin    string // where a successful login redirects
	postsRedirect string // where POST /posts redirects

	mu       sync.Mutex
	nextID   int
	tokens   map[string]string // session id → CSRF token
	loggedIn map[string]bool
}

func newFakeLaravel(t *testing.T, configure func(*fakeLaravel)) *httptest.Server {
	t.Helper()
	app := &fakeLaravel{
		csrfHeader:    "X-XSRF-TOKEN",
		afterLogin:    "/dashboard",
		postsRedirect: "/posts?b=2&a=1",
		tokens:        map[string]string{},
		loggedIn:      map[string]bool{},
	}
	if configure != nil {
		configure(app)
	}

	srv := httptest.NewServer(app)
	t.Cleanup(srv.Close)
	return srv
}

func (a *fakeLaravel) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	a.mu.Lock()
	defer a.mu.Unlock()

	id := a.session(w, r)
	redirect := func(path string) {
		// Laravel sends absolute URLs in Location...
		w.Header().Set("Location", "http://"+r.Host+path)
		w.WriteHeader(http.StatusFound)
	}

	if r.Method == http.MethodPost && r.Header.Get(a.csrfHeader) != a.tokens[id] {
		w.WriteHeader(419)
		return
	}

	switch {
	case r.Method == http.MethodGet && r.URL.Path == "/login":
		w.WriteHeader(http.StatusOK)
	case r.Method == http.MethodPost && r.URL.Path == "/login":
		if r.FormValue("email") == "admin@example.com" && r.FormValue("password") == "password" {
			a.loggedIn[id] = true
			redirect(a.afterLogin)
			return
		}
		redirect("/login")
	case r.Method == http.MethodGet && r.URL.Path == "/dashboard":
		if !a.loggedIn[id] {
			redirect("/login")
			return
		}
		w.WriteHeader(http.StatusOK)
	case r.Method == http.MethodPost && r.URL.Path == "/posts":
		if !a.loggedIn[id] {
			redirect("/login")
			return
		}
		redirect(a.postsRedirect)
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

// session returns the request's session id, starting a session and issuing
// an XSRF-TOKEN cookie when there is none. The token ends in "=" so its
// cookie value is URL-encoded, as Laravel's is.
func (a *fakeLaravel) session(w http.ResponseWriter, r *http.Request) string {
	if c, err := r.Cookie("session"); err == nil {
		if _, ok := a.tokens[c.Value]; ok {
			return c.Value
		}
	}

	a.nextID++
	id := fmt.Sprintf("s%d", a.nextID)
	a.tokens[id] = fmt.Sprintf("tok+%d/abc=", a.nextID)

	http.SetCookie(w, &http.Cookie{Name: "session", Value: id, Path: "/"})
	http.SetCookie(w, &http.Cookie{Name: "XSRF-TOKEN", Value: url.QueryEscape(a.tokens[id]), Path: "/"})
	return id
}

var loginSteps = []scenario.Step{
	{Get: "/login"},
	{Post: "/login", Form: map[string]string{"email": "admin@example.com", "password": "password"}, Expect: &scenario.Expect{Status: 302}},
	{Get: "/dashboard", Expect: &scenario.Expect{Status: 200}},
	{Post: "/posts", Form: map[string]string{"title": "Merhaba", "body": "First post"}},
}

func runWith(cfg *scenario.Config, steps ...scenario.Step) Result {
	return New(cfg).Run(context.Background(), &scenario.Scenario{Name: "login", Steps: steps})
}

func cfgFor(oldApp, newApp *httptest.Server) *scenario.Config {
	return &scenario.Config{
		Old: scenario.Side{URL: oldApp.URL},
		New: scenario.Side{URL: newApp.URL},
	}
}

func TestLoginFlowMatches(t *testing.T) {
	newApp := newFakeLaravel(t, func(a *fakeLaravel) { a.postsRedirect = "/posts?a=1&b=2" })
	res := runWith(cfgFor(newFakeLaravel(t, nil), newApp), loginSteps...)

	if res.Failed() {
		t.Fatalf("expected no differences, got %+v", res.Steps)
	}
	if len(res.Steps) != len(loginSteps) {
		t.Fatalf("ran %d steps, want %d", len(res.Steps), len(loginSteps))
	}
}

func TestLoginRedirectDifference(t *testing.T) {
	newApp := newFakeLaravel(t, func(a *fakeLaravel) { a.afterLogin = "/home" })
	res := runWith(cfgFor(newFakeLaravel(t, nil), newApp), loginSteps[:2]...)

	diffs := res.Steps[1].Diffs
	if len(diffs) != 1 || diffs[0] != `location: old "/dashboard", new "/home"` {
		t.Fatalf("diffs = %q", diffs)
	}
}

func TestPostWithoutTokenIsRejected(t *testing.T) {
	// Skipping GET /login means there is no XSRF-TOKEN cookie yet...
	res := runWith(cfgFor(newFakeLaravel(t, nil), newFakeLaravel(t, nil)), loginSteps[1])

	if s := res.Steps[0]; s.OldStatus != 419 || s.NewStatus != 419 {
		t.Fatalf("statuses = %d/%d, want 419/419", s.OldStatus, s.NewStatus)
	}
}

func TestCSRFHeaderPerSide(t *testing.T) {
	newApp := newFakeLaravel(t, func(a *fakeLaravel) { a.csrfHeader = "X-Csrf-New" })

	cfg := cfgFor(newFakeLaravel(t, nil), newApp)
	if res := runWith(cfg, loginSteps[:2]...); !res.Failed() {
		t.Fatal("expected the new side to reject the default header")
	}

	cfg.New.CSRF = &scenario.CSRF{Header: "X-Csrf-New"}
	if res := runWith(cfg, loginSteps[:2]...); res.Failed() {
		t.Fatalf("expected no differences with the override, got %+v", res.Steps)
	}
}

func TestSessionsDoNotLeakBetweenScenarios(t *testing.T) {
	r := New(cfgFor(newFakeLaravel(t, nil), newFakeLaravel(t, nil)))
	ctx := context.Background()

	r.Run(ctx, &scenario.Scenario{Name: "login", Steps: loginSteps[:2]})
	res := r.Run(ctx, &scenario.Scenario{Name: "guest", Steps: []scenario.Step{{Get: "/dashboard"}}})

	if s := res.Steps[0]; s.NewStatus != http.StatusFound {
		t.Fatalf("guest got status %d, want a redirect to login", s.NewStatus)
	}
}

func TestNormalizeLocation(t *testing.T) {
	s, err := newSession(scenario.Side{URL: "http://127.0.0.1:8000"}, scenario.CSRF{})
	if err != nil {
		t.Fatal(err)
	}
	req, _ := url.Parse("http://127.0.0.1:8000/posts/1")

	tests := map[string]string{
		"":                                       "",
		"http://127.0.0.1:8000/dashboard":        "/dashboard",
		"/search?q=go&page=2":                    "/search?page=2&q=go",
		"edit":                                   "/posts/edit",
		"/posts?b=1#last":                        "/posts?b=1#last",
		"https://127.0.0.1:8000/dashboard":       "https://(this app)/dashboard",
		"https://accounts.example.com/x?b=1&a=2": "https://accounts.example.com/x?a=2&b=1",
	}
	for in, want := range tests {
		if got := s.normalizeLocation(req, in); got != want {
			t.Errorf("normalizeLocation(%q) = %q, want %q", in, got, want)
		}
	}
}
