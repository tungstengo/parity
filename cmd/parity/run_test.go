package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func statusApp(t *testing.T, postsStatus int) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/posts" {
			w.WriteHeader(postsStatus)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

// project writes parity.yaml and one scenario into a temp dir.
func project(t *testing.T, oldURL, newURL string) (config, dir string) {
	t.Helper()
	dir = t.TempDir()
	config = filepath.Join(dir, "parity.yaml")
	scenarios := filepath.Join(dir, "scenarios")

	if err := os.Mkdir(scenarios, 0o755); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		config:                                fmt.Sprintf("old: {url: %s}\nnew: {url: %s}\n", oldURL, newURL),
		filepath.Join(scenarios, "home.yaml"): "name: Home and posts\nsteps:\n  - get: /\n  - get: /posts\n",
	}
	for path, body := range files {
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return config, scenarios
}

func TestRunCommand(t *testing.T) {
	tests := []struct {
		name       string
		newPosts   int
		wantCode   int
		wantOutput []string
	}{
		{"same behaviour", 200, exitOK, []string{"PASS  Home and posts", "0 failed"}},
		{"different status", 500, exitDiff, []string{"FAIL  Home and posts", "status: old 200, new 500", "1 failed"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			config, scenarios := project(t, statusApp(t, 200), statusApp(t, tt.newPosts))
			var stdout, stderr bytes.Buffer

			code := execute([]string{"run", "--config", config, "--scenarios", scenarios}, &stdout, &stderr)

			if code != tt.wantCode {
				t.Fatalf("exit code %d, want %d\nstdout:\n%s\nstderr:\n%s", code, tt.wantCode, &stdout, &stderr)
			}
			for _, want := range tt.wantOutput {
				if !strings.Contains(stdout.String(), want) {
					t.Errorf("output missing %q:\n%s", want, &stdout)
				}
			}
		})
	}
}

func TestRunCommandSetupErrorExitsTwo(t *testing.T) {
	config, scenarios := project(t, statusApp(t, 200), statusApp(t, 200))
	body, err := os.ReadFile(config)
	if err != nil {
		t.Fatal(err)
	}
	// A database in a directory that does not exist cannot be opened...
	broken := string(body) + "track_tables: [posts]\n"
	broken = strings.Replace(broken, "old: {url: ", "old: {db: 'sqlite:missing-dir/x.sqlite', url: ", 1)
	broken = strings.Replace(broken, "new: {url: ", "new: {db: 'sqlite:missing-dir/y.sqlite', url: ", 1)
	if err := os.WriteFile(config, []byte(broken), 0o644); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer

	code := execute([]string{"run", "--config", config, "--scenarios", scenarios}, &stdout, &stderr)

	if code != exitError {
		t.Fatalf("exit code %d, want %d\nstdout:\n%s", code, exitError, &stdout)
	}
	if !strings.Contains(stdout.String(), "error: old db:") || !strings.Contains(stderr.String(), "could not run") {
		t.Fatalf("stdout:\n%s\nstderr:\n%s", &stdout, &stderr)
	}
}

func TestRunCommandWritesReports(t *testing.T) {
	config, scenarios := project(t, statusApp(t, 200), statusApp(t, 500))
	dir := t.TempDir()
	htmlPath, junitPath := filepath.Join(dir, "report.html"), filepath.Join(dir, "junit.xml")
	var stdout, stderr bytes.Buffer

	code := execute([]string{"run", "--config", config, "--scenarios", scenarios, "--html", htmlPath, "--junit", junitPath}, &stdout, &stderr)

	if code != exitDiff {
		t.Fatalf("exit code %d, want %d", code, exitDiff)
	}
	for path, want := range map[string]string{
		htmlPath:  "status: old 200, new 500",
		junitPath: `failures="1"`,
	} {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(data), want) {
			t.Errorf("%s missing %q", filepath.Base(path), want)
		}
	}
}

func TestRunCommandFailFast(t *testing.T) {
	config, scenarios := project(t, statusApp(t, 200), statusApp(t, 500))
	second := filepath.Join(scenarios, "zz-second.yaml")
	if err := os.WriteFile(second, []byte("name: Second\nsteps:\n  - get: /\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer

	code := execute([]string{"run", "--config", config, "--scenarios", scenarios, "--fail-fast"}, &stdout, &stderr)

	if code != exitDiff {
		t.Fatalf("exit code %d, want %d", code, exitDiff)
	}
	out := stdout.String()
	if strings.Contains(out, "Second") || !strings.Contains(out, "--fail-fast: 1 scenario(s) not run") {
		t.Fatalf("output:\n%s", out)
	}
}

func TestRunCommandConfigError(t *testing.T) {
	var stdout, stderr bytes.Buffer

	code := execute([]string{"run", "--config", filepath.Join(t.TempDir(), "missing.yaml")}, &stdout, &stderr)

	if code != exitError {
		t.Fatalf("exit code %d, want %d", code, exitError)
	}
	if !strings.Contains(stderr.String(), "parity:") {
		t.Fatalf("stderr = %q", &stderr)
	}
}

// Ctrl+C cancels the command's context: the reset it runs is stopped, and
// half a run is not reported as a whole one.
func TestAStoppedRun(t *testing.T) {
	config, dir := project(t, statusApp(t, 200), statusApp(t, 200))
	hang := "sleep 60"
	if runtime.GOOS == "windows" {
		hang = "ping -n 60 127.0.0.1"
	}
	body, _ := os.ReadFile(config)
	body = bytes.ReplaceAll(body, []byte("}\n"), []byte(", reset: '"+hang+"'}\n"))
	if err := os.WriteFile(config, body, 0o644); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	var out bytes.Buffer
	root := newRootCmd()
	root.SetArgs([]string{"run", "-c", config, "--scenarios", dir})
	root.SetOut(&out)
	start := time.Now()
	if err := root.ExecuteContext(ctx); !errors.Is(err, errStopped) {
		t.Errorf("err = %v, want %v", err, errStopped)
	}
	if took := time.Since(start); took > 5*time.Second || out.Len() != 0 {
		t.Errorf("stopped after %s, having written %q", took, &out)
	}
}
