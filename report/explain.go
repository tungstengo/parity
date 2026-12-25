package report

import (
	"fmt"
	"io"
	"mime"
	"net/http"
	"sort"
	"strings"

	"github.com/tungstengo/parity/runner"
	"github.com/tungstengo/parity/scenario"
)

// ExplainInput is what Explain writes about: the scenario's result up to the
// explained step, which is its last StepResult and carries a Detail.
type ExplainInput struct {
	Result  runner.Result
	Step    scenario.Step
	OldURL  string
	NewURL  string
	Headers []string // shown besides Content-Type and Location
}

// Explain writes both answers to one step side by side, for a person in a
// terminal or, with markdown, for an issue or an AI agent asked to fix the
// port.
func Explain(w io.Writer, in ExplainInput, markdown bool) error {
	steps := in.Result.Steps
	if len(steps) == 0 || steps[len(steps)-1].Detail == nil {
		if in.Result.Err != nil {
			return in.Result.Err
		}
		if len(steps) > 0 && steps[len(steps)-1].Err != nil {
			return fmt.Errorf("step %d: %w", steps[len(steps)-1].Number, steps[len(steps)-1].Err)
		}
		return fmt.Errorf("the scenario has no step %d", len(steps)+1)
	}
	sr := steps[len(steps)-1]

	// Masked as a whole, so a secret is hidden wherever it stands: the form,
	// an address, a body, a row or a difference.
	var page strings.Builder
	if markdown {
		writeMarkdown(&page, in, sr)
	} else {
		writePlain(&page, in, sr)
	}
	masked := maskSecrets(page.String())
	if masked != page.String() {
		masked += "\nPasswords, tokens and keys are shown as ***. The rest is as the apps answered: read it before you post it.\n"
	}
	_, err := io.WriteString(w, masked)
	return err
}

func writePlain(w io.Writer, in ExplainInput, sr runner.StepResult) {
	sc := in.Result.Scenario
	fmt.Fprintf(w, "%s %s  (step %d of %q, %s)\n", sr.Method, sr.Path, sr.Number, sc.Name, sc.File)
	if len(in.Step.Form) > 0 {
		fmt.Fprintf(w, "form: %s\n", formText(in.Step.Form))
	}

	fmt.Fprintln(w)
	if len(sr.Diffs) == 0 {
		fmt.Fprintln(w, "No differences.")
	} else {
		fmt.Fprintln(w, "Differences:")
		for _, d := range sr.Diffs {
			fmt.Fprintf(w, "  %s\n", d)
		}
	}
	for _, n := range sr.Notes {
		fmt.Fprintf(w, "Note: %s\n", n)
	}

	for _, side := range []struct {
		name, url string
		a         runner.Answer
	}{{"old", in.OldURL, sr.Detail.Old}, {"new", in.NewURL, sr.Detail.New}} {
		fmt.Fprintf(w, "\n=== %s  %s\n", side.name, side.url)
		fmt.Fprintf(w, "status %d\n", side.a.Status)
		for _, h := range headerLines(side.a, in.Headers) {
			fmt.Fprintln(w, h)
		}
		if side.a.Body != "" {
			fmt.Fprintf(w, "\n%s\n", side.a.Body)
		}
		if len(side.a.DB) > 0 {
			fmt.Fprintln(w, "\ndatabase changes:")
			for _, l := range side.a.DB {
				fmt.Fprintf(w, "  %s\n", l)
			}
		}
	}
}

func writeMarkdown(w io.Writer, in ExplainInput, sr runner.StepResult) {
	sc := in.Result.Scenario
	verdict := "differs between"
	if len(sr.Diffs) == 0 {
		verdict = "matches in"
	}
	fmt.Fprintf(w, "## `%s %s` %s the old and the new app\n\n", sr.Method, sr.Path, verdict)
	fmt.Fprintf(w, "[parity](https://github.com/tungstengo/parity) sent the same requests to an old Laravel PHP app (%s) and to its port (%s). ", in.OldURL, in.NewURL)
	fmt.Fprintf(w, "This is step %d of the scenario %q (`%s`); each side had a fresh session and freshly seeded data.\n\n", sr.Number, sc.Name, sc.File)

	if len(in.Result.Steps) > 1 {
		fmt.Fprintln(w, "Steps before it:")
		fmt.Fprintln(w)
		for _, s := range in.Result.Steps[:len(in.Result.Steps)-1] {
			fmt.Fprintf(w, "%d. `%s %s` (old %d, new %d)\n", s.Number, s.Method, s.Path, s.OldStatus, s.NewStatus)
		}
		fmt.Fprintln(w)
	}
	if len(in.Step.Form) > 0 {
		fmt.Fprintf(w, "The request sent the form `%s`.\n\n", formText(in.Step.Form))
	}

	if len(sr.Diffs) > 0 {
		fmt.Fprintln(w, "### Differences")
		fmt.Fprintln(w)
		for _, d := range sr.Diffs {
			fmt.Fprintf(w, "- `%s`\n", strings.ReplaceAll(d, "`", "'"))
		}
		fmt.Fprintln(w)
	}
	for _, n := range sr.Notes {
		fmt.Fprintf(w, "Note: %s.\n\n", n)
	}

	for _, side := range []struct {
		title string
		a     runner.Answer
	}{{"Old app (the reference)", sr.Detail.Old}, {"New app (the port)", sr.Detail.New}} {
		fmt.Fprintf(w, "### %s\n\n", side.title)
		fmt.Fprintf(w, "Status `%d`", side.a.Status)
		for _, h := range headerLines(side.a, in.Headers) {
			fmt.Fprintf(w, ", `%s`", h)
		}
		fmt.Fprint(w, "\n\n")
		if side.a.Body != "" {
			fence(w, bodyLanguage(side.a), side.a.Body)
		}
		if len(side.a.DB) > 0 {
			fmt.Fprintln(w, "Database changes:")
			fmt.Fprintln(w)
			fence(w, "diff", strings.Join(side.a.DB, "\n"))
		}
	}

	if len(sr.Diffs) > 0 {
		fmt.Fprintln(w, "Change the new app so it answers this step like the old one; the old app is the reference.")
	}
}

// headerLines shows Location and Content-Type, then the other headers asked
// for, as "name: value".
func headerLines(a runner.Answer, extra []string) []string {
	var out []string
	if a.Location != "" {
		out = append(out, "location: "+a.Location)
	}
	seen := map[string]bool{"location": true}
	for _, name := range append([]string{"content-type"}, extra...) {
		key := strings.ToLower(name)
		if seen[key] {
			continue
		}
		seen[key] = true
		if v := strings.Join(a.Header.Values(http.CanonicalHeaderKey(name)), ", "); v != "" {
			out = append(out, key+": "+v)
		}
	}
	return out
}

func bodyLanguage(a runner.Answer) string {
	if strings.HasPrefix(strings.TrimSpace(a.Body), "{") || strings.HasPrefix(strings.TrimSpace(a.Body), "[") {
		return "json"
	}
	media, _, _ := mime.ParseMediaType(a.Header.Get("Content-Type"))
	if media == "text/html" {
		return "html"
	}
	return "text"
}

// fence writes s as a fenced code block, with a fence longer than any run
// of backticks inside it.
func fence(w io.Writer, lang, s string) {
	ticks := "```"
	for strings.Contains(s, ticks) {
		ticks += "`"
	}
	fmt.Fprintf(w, "%s%s\n%s\n%s\n\n", ticks, lang, strings.TrimRight(s, "\n"), ticks)
}

func formText(form map[string]string) string {
	keys := make([]string, 0, len(form))
	for k := range form {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, len(keys))
	for i, k := range keys {
		v := form[k]
		parts[i] = fmt.Sprintf("%s=%q", k, v)
	}
	return strings.Join(parts, " ")
}
