// Package runner sends each scenario step to both applications and compares
// the responses.
package runner

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/tungstengo/parity/dbsnap"
	"github.com/tungstengo/parity/diff"
	"github.com/tungstengo/parity/scenario"
)

// Runner executes scenarios against the old and new applications.
type Runner struct {
	cfg *scenario.Config

	// NoReset skips the reset commands, for quick runs during development.
	NoReset bool

	// Explain, when set, is the number of the step whose full exchange is
	// kept in its StepResult.Detail; the scenario stops after that step.
	Explain int

	// oldDB and newDB are opened on first use when tables are tracked.
	oldDB, newDB *dbsnap.DB
}

// New returns a Runner for cfg. Call Close when done.
func New(cfg *scenario.Config) *Runner {
	return &Runner{cfg: cfg}
}

// Close closes any database connections the runner opened.
func (r *Runner) Close() error {
	for _, db := range []*dbsnap.DB{r.oldDB, r.newDB} {
		if db != nil {
			db.Close()
		}
	}
	r.oldDB, r.newDB = nil, nil
	return nil
}

func (r *Runner) tracking() bool { return len(r.cfg.TrackTables) > 0 }

func (r *Runner) openDBs(ctx context.Context) error {
	if !r.tracking() || r.oldDB != nil {
		return nil
	}

	oldDB, err := dbsnap.Open(ctx, r.cfg.Old.DB, r.cfg.Dir)
	if err != nil {
		return fmt.Errorf("old db: %w", err)
	}
	newDB, err := dbsnap.Open(ctx, r.cfg.New.DB, r.cfg.Dir)
	if err != nil {
		oldDB.Close()
		return fmt.Errorf("new db: %w", err)
	}

	r.oldDB, r.newDB = oldDB, newDB
	return nil
}

// Result is the outcome of one scenario.
type Result struct {
	Scenario *scenario.Scenario
	Steps    []StepResult

	// Err is a setup failure (reset, database connection) that kept the
	// scenario from running.
	Err error

	// ResetTook is how long resetting both apps took; zero when no reset ran.
	ResetTook time.Duration
}

// Failed reports whether setup failed or any step differed or errored.
// Errored reports whether parity could not finish the scenario: a reset,
// a database or a request that failed, such as an app that does not
// answer. That is not a difference between the apps, and the run exits 2.
func (r Result) Errored() bool {
	if r.Err != nil {
		return true
	}
	for _, s := range r.Steps {
		if s.Err != nil {
			return true
		}
	}
	return false
}

func (r Result) Failed() bool {
	if r.Err != nil {
		return true
	}
	for _, s := range r.Steps {
		if !s.Passed() {
			return true
		}
	}
	return false
}

// StepResult is the outcome of one step on both sides.
type StepResult struct {
	Number    int
	Method    string
	Path      string
	OldStatus int
	NewStatus int
	Diffs     []string
	Err       error

	// Took is how long the step took on both sides, snapshots included.
	Took time.Duration

	// Detail is both sides' full answer, for the step Runner.Explain names.
	Detail *Detail
}

// Detail is what each side answered to one step, for parity explain.
type Detail struct {
	Old, New Answer
}

// Answer is one side's response and the database changes it made.
type Answer struct {
	Status   int
	Location string
	Header   http.Header
	// Kind is "inertia", "json" or "other"; Body is the page or JSON
	// indented, or the raw body, cut at maxExplainBody bytes.
	Kind string
	Body string
	// DB lists the tracked rows the step removed ("- table {…}") and added
	// ("+ table {…}").
	DB []string
}

// maxExplainBody caps a body shown by parity explain.
const maxExplainBody = 64 << 10

// Passed reports whether both sides answered and matched.
func (s StepResult) Passed() bool {
	return s.Err == nil && len(s.Diffs) == 0
}

// Run executes every step of sc in order. Each side gets a fresh cookie jar
// for the scenario, so a login in one scenario does not leak into the next.
// A request error stops the scenario, because later steps may depend on it.
func (r *Runner) Run(ctx context.Context, sc *scenario.Scenario) Result {
	res := Result{Scenario: sc}

	if res.ResetTook, res.Err = r.reset(ctx); res.Err != nil {
		return res
	}

	oldSide, newSide, err := r.sessions()
	if err == nil {
		err = r.openDBs(ctx)
	}
	if err != nil {
		res.Err = err
		return res
	}

	for i, step := range sc.Steps {
		start := time.Now()
		sr := r.runStep(ctx, oldSide, newSide, i+1, step)
		sr.Took = time.Since(start)
		res.Steps = append(res.Steps, sr)
		if sr.Err != nil || i+1 == r.Explain {
			break
		}
	}

	return res
}

// reset runs both apps' reset commands, old first, so each scenario starts
// from the same seeded data.
func (r *Runner) reset(ctx context.Context) (time.Duration, error) {
	if r.NoReset || r.cfg.Old.Reset == "" {
		return 0, nil
	}

	start := time.Now()
	if err := runReset(ctx, r.cfg.Old.Reset, r.cfg.WorkDir(r.cfg.Old)); err != nil {
		return 0, fmt.Errorf("old reset: %w", err)
	}
	if err := runReset(ctx, r.cfg.New.Reset, r.cfg.WorkDir(r.cfg.New)); err != nil {
		return 0, fmt.Errorf("new reset: %w", err)
	}
	return time.Since(start), nil
}

func (r *Runner) sessions() (oldSide, newSide *session, err error) {
	if oldSide, err = newSession(r.cfg.Old, r.cfg.CSRFFor(r.cfg.Old)); err != nil {
		return nil, nil, fmt.Errorf("old: %w", err)
	}
	if newSide, err = newSession(r.cfg.New, r.cfg.CSRFFor(r.cfg.New)); err != nil {
		return nil, nil, fmt.Errorf("new: %w", err)
	}
	return oldSide, newSide, nil
}

func (r *Runner) runStep(ctx context.Context, oldSide, newSide *session, n int, step scenario.Step) StepResult {
	sr := StepResult{Number: n, Method: step.Method(), Path: step.Path()}

	oldBefore, newBefore, err := r.snapshots(ctx)
	if err != nil {
		sr.Err = err
		return sr
	}

	oldResp, err := oldSide.do(ctx, step)
	if err != nil {
		sr.Err = fmt.Errorf("old: %w", err)
		return sr
	}

	newResp, err := newSide.do(ctx, step)
	if err != nil {
		sr.Err = fmt.Errorf("new: %w", err)
		return sr
	}

	sr.OldStatus, sr.NewStatus = oldResp.status, newResp.status
	sr.Diffs = compare(step, oldResp, newResp, r.cfg.IgnoreJSON, r.cfg.CompareHeaders)
	if n == r.Explain {
		sr.Detail = &Detail{Old: answerOf(oldResp), New: answerOf(newResp)}
	}

	if !r.tracking() {
		return sr
	}

	oldAfter, newAfter, err := r.snapshots(ctx)
	if err != nil {
		sr.Err = err
		return sr
	}

	ignore := r.cfg.Ignore.Columns
	oldChanges, newChanges := dbsnap.Diff(oldBefore, oldAfter, ignore), dbsnap.Diff(newBefore, newAfter, ignore)
	if sr.Detail != nil {
		sr.Detail.Old.DB, sr.Detail.New.DB = dbsnap.Lines(oldChanges), dbsnap.Lines(newChanges)
	}
	dbDiffs := dbsnap.Compare(oldChanges, newChanges)
	sr.Diffs = append(sr.Diffs, capped(dbDiffs, "database")...)

	return sr
}

// snapshots photographs the tracked tables on both sides, or returns nils
// when no tables are tracked.
func (r *Runner) snapshots(ctx context.Context) (oldSnap, newSnap dbsnap.Snapshot, err error) {
	if !r.tracking() {
		return nil, nil, nil
	}
	if oldSnap, err = r.oldDB.Snapshot(ctx, r.cfg.TrackTables); err != nil {
		return nil, nil, fmt.Errorf("old db: %w", err)
	}
	if newSnap, err = r.newDB.Snapshot(ctx, r.cfg.TrackTables); err != nil {
		return nil, nil, fmt.Errorf("new db: %w", err)
	}
	return oldSnap, newSnap, nil
}

// headerValue reads a header for comparison: repeated values joined, and
// spacing and case ignored where they carry no meaning ("text/html;
// charset=UTF-8" equals "text/html;charset=utf-8").
func headerValue(h http.Header, name string) string {
	v := strings.Join(h.Values(name), ", ")
	if strings.EqualFold(name, "content-type") {
		v = strings.ToLower(strings.ReplaceAll(v, " ", ""))
	}
	return v
}

// maxDiffs caps the body differences, and separately the database
// differences, reported for one step.
const maxDiffs = 20

func compare(step scenario.Step, oldResp, newResp response, ignore []diff.Path, headers []string) []string {
	var diffs []string

	if oldResp.status != newResp.status {
		diffs = append(diffs, fmt.Sprintf("status: old %d, new %d", oldResp.status, newResp.status))
	}

	if oldResp.location != newResp.location {
		diffs = append(diffs, fmt.Sprintf("location: old %q, new %q", oldResp.location, newResp.location))
	}

	for _, name := range headers {
		o, n := headerValue(oldResp.header, name), headerValue(newResp.header, name)
		if o != n {
			diffs = append(diffs, fmt.Sprintf("header %s: old %q, new %q", strings.ToLower(name), o, n))
		}
	}

	if step.Expect != nil && step.Expect.Status != 0 {
		want := step.Expect.Status
		if oldResp.status != want {
			diffs = append(diffs, fmt.Sprintf("expect: old status %d, want %d", oldResp.status, want))
		}
		if newResp.status != want {
			diffs = append(diffs, fmt.Sprintf("expect: new status %d, want %d", newResp.status, want))
		}
	}

	return append(diffs, compareBodies(oldResp, newResp, ignore)...)
}

func compareBodies(oldResp, newResp response, ignore []diff.Path) []string {
	var prefix string
	var lines []string

	switch {
	case oldResp.kind != newResp.kind:
		return []string{fmt.Sprintf("body: old %s, new %s", oldResp.kind, newResp.kind)}
	case oldResp.kind == kindPage:
		prefix = "inertia "
		lines = diff.JSON(comparablePage(oldResp.page), comparablePage(newResp.page), ignore)
	case oldResp.kind == kindJSON:
		prefix = "json "
		lines = diff.JSON(oldResp.json, newResp.json, ignore)
	}

	for i := range lines {
		lines[i] = prefix + lines[i]
	}
	return capped(lines, "body")
}

// capped keeps the first maxDiffs lines and summarizes the rest.
func capped(lines []string, what string) []string {
	if len(lines) <= maxDiffs {
		return lines
	}
	more := fmt.Sprintf("... and %d more %s differences", len(lines)-maxDiffs, what)
	return append(lines[:maxDiffs:maxDiffs], more)
}
