package runner

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html"
	"net/http"
	"net/http/httptest"
	"regexp"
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

	if d := res.Steps[0].Diffs; len(d) != 1 || d[0] != "body: old Inertia page, new HTML" {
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

// answer is one app's answer to any request.
type answer struct {
	status     int
	kind, body string
	location   string
}

func (a answer) serve(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if a.kind != "" {
			w.Header().Set("Content-Type", a.kind)
		}
		if a.location != "" {
			w.Header().Set("Location", a.location)
		}
		w.WriteHeader(max(a.status, 200))
		fmt.Fprint(w, a.body)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func inertiaHTML(extra string) answer {
	return answer{kind: "text/html", body: `<script data-page="app" type="application/json">{"component":"Posts","props":{"n":1}` + extra + `}</script>`}
}

// Answers that differ, or that prove nothing, must not pass as the same, and
// what is not compared is said.
func TestWhatPassedAsTheSame(t *testing.T) {
	csv := func(body string) answer { return answer{kind: "text/csv", body: body} }
	expect500 := &scenario.Expect{Status: 500}
	for _, c := range []struct {
		name     string
		old, new answer
		step     scenario.Step
		diffs    []string
		notes    []string
	}{
		{"a flash message missing", inertiaHTML(`,"flash":{"toast":"Saved"}`), inertiaHTML(``), scenario.Step{Get: "/"},
			[]string{`inertia $.flash.toast: missing in new (old "Saved")`}, nil},
		{"PHP's empty flash", inertiaHTML(`,"flash":[]`), inertiaHTML(``), scenario.Step{Get: "/"}, nil, nil},
		{"a deferred prop missing", inertiaHTML(`,"deferredProps":{"default":["stats","feed"]}`), inertiaHTML(`,"deferredProps":{"slow":["feed"]}`), scenario.Step{Get: "/"},
			[]string{`inertia $.deferredProps.stats: missing in new (old true)`}, nil},
		{"a CSV download", csv("id,total\n1,10\n"), csv("id,total\n1,11\n"), scenario.Step{Get: "/"},
			[]string{`text line 2: old "1,10", new "1,11"`}, nil},
		{"a page that became a text", answer{kind: "text/html", body: "<p>x</p>"}, answer{kind: "text/plain", body: "x"}, scenario.Step{Get: "/"},
			[]string{"body: old HTML, new text"}, nil},
		{"the same text under another type", answer{kind: "text/html", body: "OK"}, answer{kind: "text/plain", body: "OK"}, scenario.Step{Get: "/"}, nil, nil},
		{"the same broken JSON", answer{kind: "application/json", body: "{"}, answer{kind: "application/json", body: "{"}, scenario.Step{Get: "/"}, nil, nil},
		{"a page that became empty", answer{kind: "text/html", body: "<p>x</p>"}, answer{kind: "text/html"}, scenario.Step{Get: "/"},
			[]string{"body: old HTML, new no body"}, nil},
		{"JSON with more after it", answer{kind: "application/json", body: `{"a":1}`}, answer{kind: "application/json", body: `{"a":1}{"b`}, scenario.Step{Get: "/"},
			[]string{"body: old JSON, new JSON that does not parse"}, nil},
		{"both broken", answer{status: 500}, answer{status: 500}, scenario.Step{Get: "/"},
			[]string{"status: both apps answer 500, which checks nothing; if it is meant, add expect: {status: 500}"}, nil},
		{"both broken, and meant", answer{status: 500}, answer{status: 500}, scenario.Step{Get: "/", Expect: expect500}, nil, nil},
		{"a fragment lost", answer{status: 302, location: "/posts#comments"}, answer{status: 302, location: "/posts"}, scenario.Step{Get: "/"},
			[]string{`location: old "/posts#comments", new "/posts"`}, nil},
		{"HTML is said not to be compared", answer{kind: "text/html", body: "<p>x</p>"}, answer{kind: "text/html", body: "<p>y</p>"}, scenario.Step{Get: "/"},
			nil, []string{"the HTML is not compared"}},
		{"the same HTML needs no word", answer{kind: "text/html", body: "<p>x</p>"}, answer{kind: "text/html", body: "<p>x</p>"}, scenario.Step{Get: "/"}, nil, nil},
		{"two files", answer{kind: "application/pdf", body: "%PDF 1"}, answer{kind: "application/pdf", body: "%PDF 12"}, scenario.Step{Get: "/"},
			nil, []string{"the files differ (old 6 bytes, new 7), which parity does not look into"}},
		{"a redirect's own page", answer{status: 302, location: "/x", kind: "text/html", body: "<p>Redirecting</p>"}, answer{status: 302, location: "/x"}, scenario.Step{Get: "/"}, nil, nil},
		// The pages of a refused form say nothing more than their statuses.
		{"a form with no page before it", answer{status: 419, kind: "text/html", body: "<p>Expired</p>"}, answer{status: 403, kind: "text/plain", body: "no"}, scenario.Step{Post: "/login"},
			[]string{"status: old 419, new 403"}, []string{"the form was sent without a CSRF token: put a get step before it, as a browser opens the form's page first"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := runBody(t, c.old.serve(t), c.new.serve(t), nil, c.step).Steps[0]
			if s.Err != nil || strings.Join(s.Diffs, "\n") != strings.Join(c.diffs, "\n") || strings.Join(s.Notes, "\n") != strings.Join(c.notes, "\n") {
				t.Errorf("err %v\ndiffs %q\nwant  %q\nnotes %q\nwant  %q", s.Err, s.Diffs, c.diffs, s.Notes, c.notes)
			}
		})
	}
}

// A path reaches the app as the scenario writes it.
func TestThePathIsSentAsWritten(t *testing.T) {
	var got []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = append(got, r.URL.EscapedPath()+"?"+r.URL.RawQuery)
	}))
	t.Cleanup(srv.Close)
	runBody(t, srv, srv, nil, scenario.Step{Get: "/files/a%2Fb?q=%2F"}, scenario.Step{Get: "posts/caf%C3%A9 1"})
	if want := "/files/a%2Fb?q=%2F /files/a%2Fb?q=%2F /posts/caf%C3%A9%201? /posts/caf%C3%A9%201?"; strings.Join(got, " ") != want {
		t.Errorf("sent %q, want %q", strings.Join(got, " "), want)
	}
}

func TestTextLessWhatIsIgnored(t *testing.T) {
	csv := func(at, total string) *httptest.Server {
		return answer{kind: "text/csv", body: "exported " + at + "\n1," + total + "\n"}.serve(t)
	}
	cfg := cfgFor(csv("10:00:01", "10"), csv("10:00:02", "11"))
	cfg.IgnoreText = []*regexp.Regexp{regexp.MustCompile(`\d\d:\d\d:\d\d`)}
	res := runWith(cfg, scenario.Step{Get: "/export.csv"})
	if d := res.Steps[0].Diffs; len(d) != 1 || d[0] != `text line 2: old "1,10", new "1,11"` {
		t.Errorf("diffs = %q, want the total alone", d)
	}
}
