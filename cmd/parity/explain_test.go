package main

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// postsApp answers /api/posts with a JSON list whose first title is first.
func postsApp(t *testing.T, first string) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/posts" {
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprintf(w, `{"data":[{"title":%q}]}`, first)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

func explainProject(t *testing.T, oldURL, newURL string) (config, file string) {
	t.Helper()
	dir := t.TempDir()
	config, file = filepath.Join(dir, "parity.yaml"), filepath.Join(dir, "posts.yaml")
	for path, body := range map[string]string{
		config: fmt.Sprintf("old: {url: %s}\nnew: {url: %s}\n", oldURL, newURL),
		file:   "name: Posts\nsteps:\n  - get: /\n  - get: /api/posts\n  - get: /never\n",
	} {
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return config, file
}

func TestExplainMarkdown(t *testing.T) {
	config, file := explainProject(t, postsApp(t, "Önce"), postsApp(t, "Sonra"))
	var out, errOut bytes.Buffer

	code := execute([]string{"explain", "-c", config, file, "2", "--markdown"}, &out, &errOut)
	if code != exitDiff {
		t.Fatalf("explain exited %d, want %d: %s", code, exitDiff, errOut.String())
	}
	for _, want := range []string{
		"## `GET /api/posts` differs between the old and the new app",
		"step 2 of the scenario \"Posts\"",
		"1. `GET /` (old 200, new 200)",
		"- `json $.data[0].title: old \"Önce\", new \"Sonra\"`",
		"### Old app (the reference)",
		"`content-type: application/json`",
		"```json\n{\n  \"data\": [",
		"\"title\": \"Sonra\"",
	} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("output lacks %q:\n%s", want, out.String())
		}
	}
	if strings.Contains(out.String(), "/never") {
		t.Error("explain ran past the explained step")
	}
}

func TestExplainPlainWhenSame(t *testing.T) {
	config, file := explainProject(t, postsApp(t, "Aynı"), postsApp(t, "Aynı"))
	var out, errOut bytes.Buffer

	if code := execute([]string{"explain", "-c", config, file, "2"}, &out, &errOut); code != exitOK {
		t.Fatalf("explain exited %d: %s", code, errOut.String())
	}
	for _, want := range []string{"GET /api/posts  (step 2 of \"Posts\"", "No differences.", "=== old", "=== new", "status 200"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("output lacks %q:\n%s", want, out.String())
		}
	}
}

func TestExplainRejectsBadStep(t *testing.T) {
	config, file := explainProject(t, postsApp(t, "a"), postsApp(t, "a"))
	for _, step := range []string{"0", "x", "9"} {
		var out, errOut bytes.Buffer
		if code := execute([]string{"explain", "-c", config, file, step}, &out, &errOut); code != exitError {
			t.Errorf("step %s: exit %d, want %d", step, code, exitError)
		}
	}
}

// An app that does not answer is parity unable to run, exit 2, not a
// difference between the apps, exit 1.
func TestRunExitsTwoWhenAnAppIsDown(t *testing.T) {
	down := httptest.NewServer(http.NotFoundHandler())
	downURL := down.URL
	down.Close()
	config, file := explainProject(t, postsApp(t, "a"), downURL)

	var out, errOut bytes.Buffer
	if code := execute([]string{"run", "-c", config, file}, &out, &errOut); code != exitError {
		t.Fatalf("exit code = %d, want %d\n%s%s", code, exitError, out.String(), errOut.String())
	}
}

func TestExplainHidesSecrets(t *testing.T) {
	secret := func(value string) string {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprintf(w, `{"api_token":%q,"name":"Ada"}`, value)
		}))
		t.Cleanup(srv.Close)
		return srv.URL
	}
	config, file := explainProject(t, secret("SECRET-1"), secret("SECRET-2"))
	if err := os.WriteFile(file, []byte("steps:\n  - post: /tokens\n    form: {password: SECRET-3, token: SECRET-4, card_number: 4242424242424242, name: Ada}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"explain", "-c", config, file, "1"}, {"explain", "-c", config, file, "1", "--markdown"}} {
		var out, errOut bytes.Buffer
		if code := execute(args, &out, &errOut); code != exitDiff {
			t.Fatalf("explain exited %d: %s", code, errOut.String())
		}
		for _, hidden := range []string{"SECRET", "4242"} {
			if strings.Contains(out.String(), hidden) {
				t.Errorf("%v shows %s:\n%s", args, hidden, &out)
			}
		}
		for _, want := range []string{`$.api_token: old "***", new "***"`, `name="Ada"`, "are shown as ***"} {
			if !strings.Contains(out.String(), want) {
				t.Errorf("%v lacks %q:\n%s", args, want, &out)
			}
		}
	}
}
