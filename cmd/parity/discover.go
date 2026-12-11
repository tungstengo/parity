package main

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/tungstengo/parity/scenario"
)

func newDiscoverCmd() *cobra.Command {
	var phpDir, from, out string
	var force bool

	cmd := &cobra.Command{
		Use:   "discover",
		Short: "Write a smoke-test scenario from the PHP app's routes",
		Long: `Discover asks the old Laravel PHP app for its routes
(php artisan route:list --json) and writes one scenario with a GET step for
every route that takes no parameters. It is a first safety net: every page
answers the same way on both sides, before you write real scenarios.

Without PHP at hand (in CI, say), save the JSON once and read it back:

  php artisan route:list --json > routes.json
  parity discover --from routes.json`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			data, err := routeJSON(phpDir, from)
			if err != nil {
				return err
			}
			routes, err := scenario.ParseRoutes(data)
			if err != nil {
				return err
			}
			smoke := scenario.SmokeRoutes(routes)
			if len(smoke) == 0 {
				return fmt.Errorf("none of the %d routes is a GET without parameters", len(routes))
			}

			if !force {
				if _, err := os.Stat(out); err == nil {
					return fmt.Errorf("%s already exists (use --force to overwrite)", out)
				} else if !errors.Is(err, fs.ErrNotExist) {
					return err
				}
			}
			if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
				return err
			}
			if err := os.WriteFile(out, []byte(scenario.SmokeScenario("Every page answers the same", smoke)), 0o644); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "wrote %s: %d of %d routes (GET, no parameters)\n", out, len(smoke), len(routes))
			return nil
		},
	}

	cmd.Flags().StringVar(&phpDir, "php", ".", "the Laravel PHP app's folder, where php artisan runs")
	cmd.Flags().StringVar(&from, "from", "", "read route:list JSON from this file instead of running PHP")
	cmd.Flags().StringVarP(&out, "out", "o", filepath.Join("scenarios", "routes.yaml"), "scenario file to write")
	cmd.Flags().BoolVar(&force, "force", false, "overwrite the scenario file")
	return cmd
}

func routeJSON(phpDir, from string) ([]byte, error) {
	if from != "" {
		return os.ReadFile(from)
	}
	run := exec.Command("php", "artisan", "route:list", "--json")
	run.Dir = phpDir
	var stderr bytes.Buffer
	run.Stderr = &stderr
	data, err := run.Output()
	if err != nil {
		return nil, fmt.Errorf("php artisan route:list --json in %s: %w\n%s", phpDir, err, bytes.TrimSpace(stderr.Bytes()))
	}
	return data, nil
}
