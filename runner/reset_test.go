package runner

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tungstengo/parity/scenario"
)

// TestHelperReset is not a real test: reset commands in these tests run the
// test binary itself, which lands here and appends a label to a log file.
// Labels: "fail" exits with an error, "cwd" logs the working directory.
func TestHelperReset(t *testing.T) {
	i := slices.Index(os.Args, "--")
	if i < 0 || len(os.Args) < i+3 {
		return
	}
	logPath, label := os.Args[i+1], os.Args[i+2]

	if label == "fail" {
		fmt.Println("running migrations...")
		fmt.Println("migration exploded")
		os.Exit(3)
	}
	if label == "cwd" {
		label, _ = os.Getwd()
	}

	f, err := os.OpenFile(logPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		os.Exit(4)
	}
	fmt.Fprintln(f, label)
	f.Close()
	os.Exit(0)
}

func helperReset(logPath, label string) string {
	return fmt.Sprintf(`"%s" -test.run=^TestHelperReset$ -- "%s" %s`, os.Args[0], logPath, label)
}

func resetConfig(t *testing.T, oldLabel, newLabel string) (*scenario.Config, string) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	t.Cleanup(srv.Close)

	dir := t.TempDir()
	log := filepath.Join(dir, "reset.log")
	return &scenario.Config{
		Old: scenario.Side{URL: srv.URL, Reset: helperReset(log, oldLabel)},
		New: scenario.Side{URL: srv.URL, Reset: helperReset(log, newLabel)},
		Dir: dir,
	}, log
}

func readLog(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return ""
	}
	if err != nil {
		t.Fatal(err)
	}
	return strings.ReplaceAll(strings.TrimSpace(string(data)), "\r\n", "\n")
}

var home = &scenario.Scenario{Name: "home", Steps: []scenario.Step{{Get: "/"}}}

func TestResetRunsBeforeEachScenario(t *testing.T) {
	cfg, log := resetConfig(t, "old", "new")
	r := New(cfg)

	first := r.Run(t.Context(), home)
	r.Run(t.Context(), home)

	if got := readLog(t, log); got != "old\nnew\nold\nnew" {
		t.Fatalf("reset log = %q, want old/new twice", got)
	}
	if first.Failed() || first.ResetTook <= 0 {
		t.Fatalf("result = %+v", first)
	}
}

func TestNoReset(t *testing.T) {
	cfg, log := resetConfig(t, "old", "new")
	r := New(cfg)
	r.NoReset = true

	res := r.Run(t.Context(), home)

	if got := readLog(t, log); got != "" {
		t.Fatalf("reset ran with NoReset: %q", got)
	}
	if res.ResetTook != 0 || res.Failed() {
		t.Fatalf("result = %+v", res)
	}
}

func TestResetFailureStopsScenario(t *testing.T) {
	cfg, log := resetConfig(t, "fail", "new")

	res := New(cfg).Run(t.Context(), home)

	if res.Err == nil {
		t.Fatal("expected a reset error")
	}
	msg := res.Err.Error()
	for _, want := range []string{"old reset:", "exit status 3", "| migration exploded"} {
		if !strings.Contains(msg, want) {
			t.Errorf("error missing %q:\n%s", want, msg)
		}
	}
	if len(res.Steps) != 0 {
		t.Errorf("ran %d steps after a failed reset", len(res.Steps))
	}
	if got := readLog(t, log); got != "" {
		t.Errorf("new side reset after old failed: %q", got)
	}
}

func TestResetWorkDir(t *testing.T) {
	cfg, log := resetConfig(t, "cwd", "cwd")
	if err := os.Mkdir(filepath.Join(cfg.Dir, "php-app"), 0o755); err != nil {
		t.Fatal(err)
	}
	cfg.Old.Dir = "php-app"

	if res := New(cfg).Run(t.Context(), home); res.Failed() {
		t.Fatalf("result = %+v", res)
	}

	want := filepath.Join(cfg.Dir, "php-app") + "\n" + cfg.Dir
	if got := readLog(t, log); !strings.EqualFold(got, want) {
		t.Fatalf("working dirs:\n%s\nwant:\n%s", got, want)
	}
}

func TestTail(t *testing.T) {
	if got := tail("", 3); got != "" {
		t.Errorf("tail of empty = %q", got)
	}
	got := tail("a\r\nb\r\nc\r\nd\r\n", 2)
	if got != "\n    | c\n    | d" {
		t.Errorf("tail = %q", got)
	}
}

// The limit stops what the shell started too: its child held the output
// open, and parity waited for it to end.
func TestAResetThatHangsIsStopped(t *testing.T) {
	limit := resetTimeout
	resetTimeout = time.Second
	t.Cleanup(func() { resetTimeout = limit })

	command := "sleep 60; echo done"
	if runtime.GOOS == "windows" {
		command = "ping -n 60 127.0.0.1"
	}
	start := time.Now()
	err := runReset(t.Context(), command, t.TempDir())
	if err == nil || !strings.Contains(err.Error(), "timed out after 1s") {
		t.Errorf("err = %v, want a time-out", err)
	}
	// Below WaitDelay: the child was stopped, not only left behind.
	if took := time.Since(start); took > 5*time.Second {
		t.Errorf("the reset took %s with a limit of 1s", took)
	}
}
