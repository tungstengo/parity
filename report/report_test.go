package report

import (
	"bytes"
	"encoding/xml"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/tungstengo/parity/runner"
	"github.com/tungstengo/parity/scenario"
)

func sampleResults() []runner.Result {
	return []runner.Result{
		{
			Scenario:  &scenario.Scenario{Name: "Guest pages", File: "scenarios/01.yaml"},
			ResetTook: 2 * time.Second,
			Steps: []runner.StepResult{
				{Number: 1, Method: "GET", Path: "/", OldStatus: 200, NewStatus: 200, Took: 12 * time.Millisecond},
				{Number: 2, Method: "GET", Path: "/api/posts", OldStatus: 200, NewStatus: 200, Took: 8 * time.Millisecond,
					Diffs: []string{`json $.data[0].title: old "<script>alert(1)</script>", new "x"`, `location: old "/a", new "/b"`}},
				{Number: 3, Method: "POST", Path: "/posts", Err: errors.New("new: connection refused")},
			},
		},
		{
			Scenario: &scenario.Scenario{Name: "Broken setup", File: "scenarios/02.yaml"},
			Err:      errors.New("old reset: exit status 1"),
		},
		{
			Scenario: &scenario.Scenario{Name: "All good", File: "scenarios/03.yaml"},
			Steps:    []runner.StepResult{{Number: 1, Method: "GET", Path: "/up", OldStatus: 200, NewStatus: 200}},
		},
	}
}

func TestJUnit(t *testing.T) {
	var buf bytes.Buffer
	if err := JUnit(&buf, sampleResults()); err != nil {
		t.Fatal(err)
	}

	var got junitSuites
	if err := xml.Unmarshal(buf.Bytes(), &got); err != nil {
		t.Fatalf("invalid XML: %v\n%s", err, &buf)
	}

	if got.Tests != 5 || got.Failures != 1 || got.Errors != 2 {
		t.Fatalf("totals tests=%d failures=%d errors=%d, want 5/1/2", got.Tests, got.Failures, got.Errors)
	}
	if len(got.Suites) != 3 || got.Suites[0].File != "scenarios/01.yaml" {
		t.Fatalf("suites = %+v", got.Suites)
	}

	failure := got.Suites[0].Cases[1].Failure
	if failure == nil || !strings.Contains(failure.Text, `location: old "/a", new "/b"`) || failure.Message != "2 difference(s) between old and new" {
		t.Fatalf("failure = %+v", failure)
	}
	if c := got.Suites[0].Cases[1]; c.Name != "2. GET /api/posts" || c.Time != "0.008" {
		t.Fatalf("case = %+v", c)
	}
	if e := got.Suites[1].Cases[0]; e.Name != "setup" || e.Error == nil || e.Error.Text != "old reset: exit status 1" {
		t.Fatalf("setup case = %+v", e)
	}
}

func TestHTML(t *testing.T) {
	var buf bytes.Buffer
	meta := Meta{OldURL: "http://127.0.0.1:8100", NewURL: "http://127.0.0.1:8200", Generated: time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)}
	if err := HTML(&buf, meta, sampleResults()); err != nil {
		t.Fatal(err)
	}
	page := buf.String()

	for _, want := range []string{
		"2 differences and 2 errors in 2 scenarios",
		"http://127.0.0.1:8200",
		"&lt;script&gt;alert(1)&lt;/script&gt;",
		`<span class="kind">redirect</span>`,
		`<span class="kind">json</span>`,
		"new: connection refused",
		"old reset: exit status 1",
		"Both apps reset in 2s",
		"2026-12-05 10:00:00 UTC",
	} {
		if !strings.Contains(page, want) {
			t.Errorf("page missing %q", want)
		}
	}
	if strings.Contains(page, "<script>alert(1)") {
		t.Error("app output was not escaped")
	}
	if n := strings.Count(page, `<details class="scenario" open>`); n != 2 {
		t.Errorf("%d scenarios open, want the 2 failed ones", n)
	}
}

func TestHTMLAllPass(t *testing.T) {
	var buf bytes.Buffer
	if err := HTML(&buf, Meta{}, sampleResults()[2:]); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), `<h1 class="pass">No differences</h1>`) {
		t.Fatal("missing the passing verdict")
	}
}

func TestTerminal(t *testing.T) {
	var buf bytes.Buffer
	Terminal(&buf, sampleResults())
	out := buf.String()

	for _, want := range []string{
		// A step parity could not send makes the scenario an ERROR, not
		// a difference between the apps.
		"ERROR  Guest pages (scenarios/01.yaml)",
		"  error 3. POST /posts\n        new: connection refused",
		"  reset both apps (2s)",
		"ERROR  Broken setup (scenarios/02.yaml)",
		"  error: old reset: exit status 1",
		"PASS  All good",
		"3 scenarios, 2 failed; 4 steps, 1 with differences",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q:\n%s", want, out)
		}
	}
}

func TestDiffKind(t *testing.T) {
	for line, want := range map[string]string{
		"status: old 200, new 500":        "status",
		`location: old "/", new "/x"`:     "redirect",
		"inertia $.props.x: only in new":  "inertia",
		"db posts: row added only in old": "db",
		"... and 3 more body differences": "other",
	} {
		if got := diffKind(line); got != want {
			t.Errorf("diffKind(%q) = %q, want %q", line, got, want)
		}
	}
}

func TestNotesAndStepsLeftOut(t *testing.T) {
	note := "the HTML is not compared"
	results := []runner.Result{{
		Scenario: &scenario.Scenario{Name: "Pages", File: "p.yaml", Steps: make([]scenario.Step, 5)},
		Steps: []runner.StepResult{
			{Number: 1, Method: "GET", Path: "/", OldStatus: 200, NewStatus: 200, Notes: []string{note}},
			{Number: 2, Method: "GET", Path: "/x", Err: errors.New("new: connection refused")},
		},
	}}
	var terminal, junit, page bytes.Buffer
	Terminal(&terminal, results)
	if want := "  ok    1. GET /  [200]\n        note: " + note + "\n  error 2. GET /x\n        new: connection refused\n        3 steps after it not run\n"; !strings.Contains(terminal.String(), want) {
		t.Errorf("the terminal has no\n%s\nin\n%s", want, &terminal)
	}
	if err := JUnit(&junit, results); err != nil || !strings.Contains(junit.String(), "<system-out>"+note+"</system-out>") {
		t.Errorf("JUnit (%v) lacks the note:\n%s", err, &junit)
	}
	if err := HTML(&page, Meta{}, results); err != nil || !strings.Contains(page.String(), "Note: "+note) {
		t.Errorf("the HTML report (%v) lacks the note", err)
	}
}
