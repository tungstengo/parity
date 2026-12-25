package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/spf13/cobra"

	"github.com/tungstengo/parity/report"
	"github.com/tungstengo/parity/runner"
	"github.com/tungstengo/parity/scenario"
)

// Exit codes: 0 when both apps match, 1 when they differ, 2 when parity
// itself could not run (bad config, missing files).
const (
	exitOK    = 0
	exitDiff  = 1
	exitError = 2
)

var (
	errDifferences = errors.New("differences found")
	errSetup       = errors.New("some scenarios could not run; see the errors above")
	errStopped     = errors.New("stopped before the end; nothing is reported")
)

func execute(args []string, stdout, stderr io.Writer) int {
	root := newRootCmd()
	root.SetArgs(args)
	root.SetOut(stdout)
	root.SetErr(stderr)

	// Ctrl+C stops what parity started, such as a reset, before parity ends;
	// a second one ends it at once.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	context.AfterFunc(ctx, stop)

	err := root.ExecuteContext(ctx)
	switch {
	case err == nil:
		return exitOK
	case errors.Is(err, errDifferences):
		return exitDiff
	default:
		fmt.Fprintln(stderr, "parity:", err)
		return exitError
	}
}

func newRootCmd() *cobra.Command {
	root := &cobra.Command{
		Use:           "parity",
		Short:         "Compare an old Laravel PHP app with its Go/Rust port",
		SilenceUsage:  true,
		SilenceErrors: true,
		Version:       currentVersion(),
	}
	root.SetVersionTemplate("parity {{.Version}}\n")

	root.AddCommand(newInitCmd(), newDiscoverCmd(), newRunCmd(), newExplainCmd())
	return root
}

func newRunCmd() *cobra.Command {
	var configPath, scenarioDir, htmlPath, junitPath string
	var noReset, failFast bool

	cmd := &cobra.Command{
		Use:   "run [scenario...]",
		Short: "Run scenarios against both apps and report differences",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := scenario.LoadConfig(configPath)
			if err != nil {
				return err
			}

			files := args
			if len(files) == 0 {
				if files, err = scenario.Discover(scenarioDir); err != nil {
					return err
				}
			}
			if len(files) == 0 {
				return fmt.Errorf("no scenarios found in %s", scenarioDir)
			}

			var scenarios []*scenario.Scenario
			for _, f := range files {
				sc, err := scenario.Load(f)
				if err != nil {
					return err
				}
				scenarios = append(scenarios, sc)
			}

			r := runner.New(cfg)
			r.NoReset = noReset
			defer r.Close()

			var results []runner.Result
			failed, setupFailed := false, false
			for _, sc := range scenarios {
				res := r.Run(cmd.Context(), sc)
				if cmd.Context().Err() != nil {
					return errStopped
				}
				results = append(results, res)
				failed = failed || res.Failed()
				setupFailed = setupFailed || res.Errored()

				if failFast && res.Failed() {
					break
				}
			}

			report.Terminal(cmd.OutOrStdout(), results)
			if skipped := len(scenarios) - len(results); skipped > 0 {
				fmt.Fprintf(cmd.OutOrStdout(), "--fail-fast: %d scenario(s) not run\n", skipped)
			}

			meta := report.Meta{OldURL: cfg.Old.URL, NewURL: cfg.New.URL, Generated: time.Now()}
			if err := writeReports(htmlPath, junitPath, meta, results); err != nil {
				return err
			}

			switch {
			case setupFailed:
				return errSetup
			case failed:
				return errDifferences
			}
			return nil
		},
	}

	cmd.Flags().StringVarP(&configPath, "config", "c", "parity.yaml", "path to parity.yaml")
	cmd.Flags().StringVar(&scenarioDir, "scenarios", "scenarios", "directory searched when no scenario is given")
	cmd.Flags().BoolVar(&noReset, "no-reset", false, "skip the reset commands before each scenario")
	cmd.Flags().BoolVar(&failFast, "fail-fast", false, "stop after the first scenario that fails")
	cmd.Flags().StringVar(&htmlPath, "html", "", "also write a self-contained HTML report to this file")
	cmd.Flags().StringVar(&junitPath, "junit", "", "also write a JUnit XML report to this file, for CI")
	return cmd
}

func writeReports(htmlPath, junitPath string, meta report.Meta, results []runner.Result) error {
	if htmlPath != "" {
		if err := writeFile(htmlPath, func(w io.Writer) error { return report.HTML(w, meta, results) }); err != nil {
			return fmt.Errorf("html report: %w", err)
		}
	}
	if junitPath != "" {
		if err := writeFile(junitPath, func(w io.Writer) error { return report.JUnit(w, results) }); err != nil {
			return fmt.Errorf("junit report: %w", err)
		}
	}
	return nil
}

func writeFile(path string, write func(io.Writer) error) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	if err := write(f); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}
