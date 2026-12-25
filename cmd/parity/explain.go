package main

import (
	"fmt"
	"strconv"

	"github.com/spf13/cobra"

	"github.com/tungstengo/parity/report"
	"github.com/tungstengo/parity/runner"
	"github.com/tungstengo/parity/scenario"
)

func newExplainCmd() *cobra.Command {
	var configPath string
	var noReset, markdown bool

	cmd := &cobra.Command{
		Use:   "explain <scenario> <step>",
		Short: "Show both apps' full answers to one step, side by side",
		Long: `Explain runs a scenario up to one step (resetting both apps first, as run
does) and prints what each app answered to it: status, headers, body and
database changes, with the differences on top.

With --markdown the output is ready to paste into an issue or to hand to
an AI agent fixing the port:

  parity explain scenarios/posts.yaml 3 --markdown | pbcopy`,
		Args: cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			number, err := strconv.Atoi(args[1])
			if err != nil || number < 1 {
				return fmt.Errorf("step %q is not a step number (1, 2, …)", args[1])
			}
			cfg, err := scenario.LoadConfig(configPath)
			if err != nil {
				return err
			}
			sc, err := scenario.Load(args[0])
			if err != nil {
				return err
			}
			if number > len(sc.Steps) {
				return fmt.Errorf("%s has %d steps, not %d", args[0], len(sc.Steps), number)
			}

			r := runner.New(cfg)
			r.NoReset, r.Explain = noReset, number
			defer r.Close()
			res := r.Run(cmd.Context(), sc)
			if cmd.Context().Err() != nil {
				return errStopped
			}

			in := report.ExplainInput{Result: res, Step: sc.Steps[number-1], OldURL: cfg.Old.URL, NewURL: cfg.New.URL, Headers: cfg.CompareHeaders}
			if err := report.Explain(cmd.OutOrStdout(), in, markdown); err != nil {
				return err
			}
			if last := res.Steps[len(res.Steps)-1]; len(last.Diffs) > 0 {
				return errDifferences
			}
			return nil
		},
	}

	cmd.Flags().StringVarP(&configPath, "config", "c", "parity.yaml", "path to parity.yaml")
	cmd.Flags().BoolVar(&noReset, "no-reset", false, "skip the reset commands")
	cmd.Flags().BoolVar(&markdown, "markdown", false, "write Markdown, for an issue or an AI agent")
	return cmd
}
