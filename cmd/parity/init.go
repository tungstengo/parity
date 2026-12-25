package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"
)

// The files `parity init` writes: a commented parity.yaml with every key,
// and one scenario that runs as soon as both URLs are right.

const sampleConfig = `# parity.yaml: the two apps parity compares. Every key but the URLs is
# optional; see https://github.com/tungstengo/parity

old:                                   # the Laravel PHP app
  url: http://127.0.0.1:8000
  # dir: ../old-app                    # where reset runs, relative to this file
  # reset: php artisan migrate:fresh --seed --force
  # db: mysql://root@127.0.0.1:3306/app_old

new:                                   # its Go (or Rust) port
  url: http://127.0.0.1:8080
  # dir: ../new-app
  # reset: laravel migrate:fresh --seed --force
  # db: mysql://root@127.0.0.1:3306/app_new

# Tables whose changes are compared after every step (needs old.db and new.db).
# track_tables: [users, posts]

# Response headers compared on every step (none by default).
# compare_headers: [content-type]

ignore:
  # Columns left out of tracked rows.
  columns: [id, created_at, updated_at, remember_token]
  # Paths left out of JSON bodies and Inertia pages.
  json: ["$..id", "$..created_at", "$..updated_at", "$.props.head"]
  # Regular expressions left out of texts, such as a CSV download.
  # text: ['\d{4}-\d\d-\d\d \d\d:\d\d:\d\d']

# Both Laravel PHP and Laravel for Go use these; change them per side with
# old.csrf / new.csrf.
# csrf:
#   cookie: XSRF-TOKEN
#   header: X-XSRF-TOKEN
`

const sampleScenario = `# A scenario is a list of steps sent to both apps in order; parity
# compares every answer. Steps: get, post (with form), inertia: true,
# expect: {status: 200}.
name: Home page
steps:
  - get: /
    expect: {status: 200}
`

func newInitCmd() *cobra.Command {
	var force bool

	cmd := &cobra.Command{
		Use:   "init [dir]",
		Short: "Write a sample parity.yaml and scenarios/ folder",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			dir := "."
			if len(args) == 1 {
				dir = args[0]
			}

			files := []struct{ path, body string }{
				{filepath.Join(dir, "parity.yaml"), sampleConfig},
				{filepath.Join(dir, "scenarios", "home.yaml"), sampleScenario},
			}

			// Check everything first, so a refusal writes nothing...
			if !force {
				for _, f := range files {
					if _, err := os.Stat(f.path); err == nil {
						return fmt.Errorf("%s already exists (use --force to overwrite)", f.path)
					} else if !errors.Is(err, fs.ErrNotExist) {
						return err
					}
				}
			}

			for _, f := range files {
				if err := os.MkdirAll(filepath.Dir(f.path), 0o755); err != nil {
					return err
				}
				if err := os.WriteFile(f.path, []byte(f.body), 0o644); err != nil {
					return err
				}
				fmt.Fprintln(cmd.OutOrStdout(), "wrote", f.path)
			}
			fmt.Fprintln(cmd.OutOrStdout(), "\nSet both URLs in parity.yaml, start both apps, then run: parity run")
			return nil
		},
	}

	cmd.Flags().BoolVar(&force, "force", false, "overwrite existing files")
	return cmd
}
