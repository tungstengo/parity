package report

import (
	_ "embed"
	"fmt"
	"html/template"
	"io"
	"strings"
	"time"

	"github.com/tungstengo/parity/runner"
)

// Meta describes a run for the HTML report's header.
type Meta struct {
	OldURL    string
	NewURL    string
	Generated time.Time
}

//go:embed html.tmpl
var htmlSource string

var htmlTemplate = template.Must(template.New("report").Funcs(template.FuncMap{
	"duration": func(d time.Duration) string {
		if d < time.Second {
			return fmt.Sprintf("%d ms", d.Milliseconds())
		}
		return d.Round(100 * time.Millisecond).String()
	},
	"kind":   diffKind,
	"plural": plural,
}).Parse(htmlSource))

// HTML writes a single self-contained HTML page describing results.
func HTML(w io.Writer, meta Meta, results []runner.Result) error {
	view := htmlView{Meta: meta, Results: results}
	for _, res := range results {
		if res.Failed() {
			view.FailedScenarios++
		}
		if res.Err != nil {
			view.Errors++
		}
		for _, s := range res.Steps {
			view.Steps++
			if s.Err != nil {
				view.Errors++
			}
			view.Diffs += len(s.Diffs)
			if len(s.Diffs) > 0 {
				view.DiffSteps++
			}
		}
	}
	return htmlTemplate.Execute(w, view)
}

type htmlView struct {
	Meta            Meta
	Results         []runner.Result
	FailedScenarios int
	Steps           int
	DiffSteps       int
	Diffs           int
	Errors          int
}

// diffKind names the layer a difference line came from, for its label.
func diffKind(line string) string {
	for _, k := range []struct{ prefix, name string }{
		{"status:", "status"},
		{"location:", "redirect"},
		{"expect:", "expect"},
		{"body:", "body"},
		{"json ", "json"},
		{"inertia ", "inertia"},
		{"text ", "text"},
		{"db ", "db"},
	} {
		if strings.HasPrefix(line, k.prefix) {
			return k.name
		}
	}
	return "other"
}

func plural(n int, one, many string) string {
	if n == 1 {
		return fmt.Sprintf("%d %s", n, one)
	}
	return fmt.Sprintf("%d %s", n, many)
}
