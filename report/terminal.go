// Package report writes run results for people and CI.
package report

import (
	"fmt"
	"io"
	"time"

	"github.com/tungstengo/parity/runner"
)

// Terminal writes a plain-text summary of results to w.
func Terminal(w io.Writer, results []runner.Result) {
	var steps, failedSteps, failedScenarios int

	for _, res := range results {
		// ERROR is parity unable to run (an app down, a failed reset);
		// FAIL is the apps answering differently.
		mark := "PASS"
		switch {
		case res.Errored():
			mark = "ERROR"
			failedScenarios++
		case res.Failed():
			mark = "FAIL"
			failedScenarios++
		}
		fmt.Fprintf(w, "%s  %s (%s)\n", mark, res.Scenario.Name, res.Scenario.File)

		if res.ResetTook > 0 {
			fmt.Fprintf(w, "  reset both apps (%s)\n", res.ResetTook.Round(100*time.Millisecond))
		}
		if res.Err != nil {
			fmt.Fprintf(w, "  error: %v\n", res.Err)
		}

		for _, s := range res.Steps {
			steps++
			if s.Passed() {
				fmt.Fprintf(w, "  ok    %d. %s %s  [%d]\n", s.Number, s.Method, s.Path, s.NewStatus)
				continue
			}

			if s.Err != nil {
				fmt.Fprintf(w, "  error %d. %s %s\n", s.Number, s.Method, s.Path)
				fmt.Fprintf(w, "        %v\n", s.Err)
				continue
			}
			failedSteps++
			fmt.Fprintf(w, "  diff  %d. %s %s\n", s.Number, s.Method, s.Path)
			for _, d := range s.Diffs {
				fmt.Fprintf(w, "        %s\n", d)
			}
		}
	}

	fmt.Fprintf(w, "\n%s, %d failed; %s, %d with differences\n",
		plural(len(results), "scenario", "scenarios"), failedScenarios, plural(steps, "step", "steps"), failedSteps)
}
