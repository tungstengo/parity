package runner

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/tungstengo/parity/diff"
	"github.com/tungstengo/parity/scenario"
)

type page struct {
	Component string         `json:"component"`
	Props     map[string]any `json:"props"`
	URL       string         `json:"url"`
	Version   string         `json:"version"`
}

// inertiaApp serves /posts as an Inertia page and /api/posts as JSON.
// style "php" embeds the page in a div and answers a stale X-Inertia-Version
// with 409, as Laravel PHP does; style "go" embeds it in a script tag.
func inertiaApp(t *testing.T, style string, p page, api string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/posts":
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, api)
			return
		case "/posts":
		default:
			w.WriteHeader(http.StatusNotFound)
			return
		}

		data, _ := json.Marshal(p)

		if r.Header.Get("X-Inertia") == "true" {
			if style == "php" && r.Header.Get("X-Inertia-Version") != p.Version {
				w.Header().Set("X-Inertia-Location", r.URL.String())
				w.WriteHeader(http.StatusConflict)
				return
			}
			w.Header().Set("X-Inertia", "true")
			w.Header().Set("Content-Type", "application/json")
			w.Write(data)
			return
		}

		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if style == "php" {
			fmt.Fprintf(w, `<html><body><div id="app" data-page="%s"></div></body></html>`, html.EscapeString(string(data)))
			return
		}
		fmt.Fprintf(w, `<html><head><script data-page="app" type="application/json">%s</script></head><body><div id="app"></div></body></html>`, data)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func postsPage(title string) page {
	return page{
		Component: "Posts/Index",
		Props:     map[string]any{"posts": []any{map[string]any{"id": 1, "title": title}}},
		URL:       "/posts",
	}
}

func runBody(t *testing.T, oldApp, newApp *httptest.Server, ignore []string, steps ...scenario.Step) Result {
	t.Helper()
	paths, err := diff.ParsePaths(ignore)
	if err != nil {
		t.Fatal(err)
	}
	cfg := cfgFor(oldApp, newApp)
	cfg.IgnoreJSON = paths
	return runWith(cfg, steps...)
}

func TestInertiaPagesAcrossStyles(t *testing.T) {
	oldPage := postsPage("Merhaba")
	oldPage.Version = "abc123" // PHP side has a real asset version
	newPage := postsPage("Merhaba")
	newPage.Props["head"] = []any{"<title>Posts</title>"} // Laravel for Go adds head

	oldApp := inertiaApp(t, "php", oldPage, "")
	newApp := inertiaApp(t, "go", newPage, "")

	t.Run("full page loads", func(t *testing.T) {
		res := runBody(t, oldApp, newApp, []string{"$.props.head"}, scenario.Step{Get: "/posts"})
		if res.Failed() {
			t.Fatalf("expected no differences, got %+v", res.Steps)
		}
	})

	t.Run("inertia requests, with 409 fallback", func(t *testing.T) {
		res := runBody(t, oldApp, newApp, []string{"$.props.head"},
			scenario.Step{Get: "/posts", Inertia: true},
		)
		if res.Failed() {
			t.Fatalf("expected no differences, got %+v", res.Steps)
		}
		if s := res.Steps[0]; s.OldStatus != 200 {
			t.Fatalf("old status %d, want the 409 to fall back to a 200 page load", s.OldStatus)
		}
	})

	t.Run("version learned from the first page", func(t *testing.T) {
		res := runBody(t, oldApp, newApp, []string{"$.props.head"},
			scenario.Step{Get: "/posts"},
			scenario.Step{Get: "/posts", Inertia: true},
		)
		if res.Failed() {
			t.Fatalf("expected no differences, got %+v", res.Steps)
		}
	})

	t.Run("head not ignored", func(t *testing.T) {
		res := runBody(t, oldApp, newApp, nil, scenario.Step{Get: "/posts", Inertia: true})
		want := `inertia $.props.head: only in new (array with 1 items)`
		if d := res.Steps[0].Diffs; len(d) != 1 || d[0] != want {
			t.Fatalf("diffs = %q, want %q", d, want)
		}
	})
}

func TestInertiaPropsDifference(t *testing.T) {
	oldApp := inertiaApp(t, "go", postsPage("Merhaba"), "")
	newApp := inertiaApp(t, "go", postsPage("Selam"), "")

	res := runBody(t, oldApp, newApp, nil, scenario.Step{Get: "/posts", Inertia: true})

	want := `inertia $.props.posts[0].title: old "Merhaba", new "Selam"`
	if d := res.Steps[0].Diffs; len(d) != 1 || d[0] != want {
		t.Fatalf("diffs = %q, want %q", d, want)
	}
}

func TestJSONBodies(t *testing.T) {
	oldApp := inertiaApp(t, "go", page{}, `{"data":[{"id":1,"title":"A","created_at":"2026-01-01"}]}`)
	newApp := inertiaApp(t, "go", page{}, `{"data":[{"id":7,"title":"B","created_at":"2026-12-04"}]}`)

	res := runBody(t, oldApp, newApp, []string{"$..id", "$..created_at"}, scenario.Step{Get: "/api/posts"})

	want := `json $.data[0].title: old "A", new "B"`
	if d := res.Steps[0].Diffs; len(d) != 1 || d[0] != want {
		t.Fatalf("diffs = %q, want %q", d, want)
	}
}

func TestBodyKindMismatch(t *testing.T) {
	oldApp := inertiaApp(t, "go", postsPage("x"), "")
	newApp := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, "<html><body>Posts</body></html>")
	}))
	t.Cleanup(newApp.Close)

	res := runBody(t, oldApp, newApp, nil, scenario.Step{Get: "/posts"})

	if d := res.Steps[0].Diffs; len(d) != 1 || d[0] != "body: old Inertia page, new other" {
		t.Fatalf("diffs = %q", d)
	}
}

func TestBodyDiffsAreCapped(t *testing.T) {
	var a, b []string
	for i := range 30 {
		a = append(a, fmt.Sprint(i))
		b = append(b, fmt.Sprint(i+100))
	}
	oldApp := inertiaApp(t, "go", page{}, "["+strings.Join(a, ",")+"]")
	newApp := inertiaApp(t, "go", page{}, "["+strings.Join(b, ",")+"]")

	d := runBody(t, oldApp, newApp, nil, scenario.Step{Get: "/api/posts"}).Steps[0].Diffs

	if len(d) != maxDiffs+1 || d[maxDiffs] != "... and 10 more body differences" {
		t.Fatalf("got %d lines, last %q", len(d), d[len(d)-1])
	}
}

func TestPageFromHTML(t *testing.T) {
	tests := map[string]string{
		"div":       `<div id="app" data-page="{&quot;component&quot;:&quot;Home&quot;,&quot;props&quot;:{}}"></div>`,
		"script":    `<script data-page="app" type="application/json">{"component":"Home","props":{}}</script>`,
		"no page":   `<div id="app"></div>`,
		"not inert": `<div data-page="{&quot;a&quot;:1}"></div>`,
	}

	for name, body := range tests {
		t.Run(name, func(t *testing.T) {
			got := pageFromHTML([]byte("<html><body>" + body + "</body></html>"))
			wantPage := name == "div" || name == "script"
			if (got != nil) != wantPage {
				t.Fatalf("page = %v, want page: %v", got, wantPage)
			}
			if wantPage && got["component"] != "Home" {
				t.Fatalf("component = %v", got["component"])
			}
		})
	}
}

func TestCompareHeaders(t *testing.T) {
	app := func(contentType, cache string) *httptest.Server {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", contentType)
			w.Header().Set("Cache-Control", cache)
			fmt.Fprint(w, "ok")
		}))
		t.Cleanup(srv.Close)
		return srv
	}
	oldApp := app("text/plain; charset=UTF-8", "no-store")
	newApp := app("text/plain;charset=utf-8", "max-age=60")

	cfg := cfgFor(oldApp, newApp)
	// Only listed headers count; content-type differs in spelling only...
	cfg.CompareHeaders = []string{"Content-Type"}
	if res := runWith(cfg, scenario.Step{Get: "/"}); res.Failed() {
		t.Fatalf("content-type spelling counted as a difference: %+v", res.Steps)
	}

	cfg.CompareHeaders = []string{"content-type", "cache-control"}
	res := runWith(cfg, scenario.Step{Get: "/"})
	want := `header cache-control: old "no-store", new "max-age=60"`
	if d := res.Steps[0].Diffs; len(d) != 1 || d[0] != want {
		t.Fatalf("diffs = %q, want %q", d, want)
	}
}

// An answer past the cap is an error, not cut short: two answers that only
// differ after it would compare equal.
func TestBodyOverTheCapIsAnError(t *testing.T) {
	big := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		_, _ = w.Write(bytes.Repeat([]byte("x"), maxBody+1))
	}))
	t.Cleanup(big.Close)

	res := runBody(t, big, big, nil, scenario.Step{Get: "/export"})

	if !res.Errored() || res.Steps[0].Err == nil || !strings.Contains(res.Steps[0].Err.Error(), "more than 10 MiB") {
		t.Fatalf("result = %+v", res.Steps[0])
	}
}
