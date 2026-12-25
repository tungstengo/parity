// Package scenario reads parity.yaml and scenario files.
package scenario

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/goccy/go-yaml"

	"github.com/tungstengo/parity/diff"
)

// Config is the contents of parity.yaml.
type Config struct {
	Old    Side   `yaml:"old"`
	New    Side   `yaml:"new"`
	CSRF   CSRF   `yaml:"csrf"`
	Ignore Ignore `yaml:"ignore"`

	// TrackTables are snapshotted before and after every step; the rows each
	// side added or removed are compared.
	TrackTables []string `yaml:"track_tables"`

	// CompareHeaders names response headers compared on every step, e.g.
	// "content-type" or "cache-control". Others are not compared.
	CompareHeaders []string `yaml:"compare_headers"`

	// IgnoreJSON is Ignore.JSON parsed.
	IgnoreJSON []diff.Path `yaml:"-"`

	// IgnoreText is Ignore.Text compiled.
	IgnoreText []*regexp.Regexp `yaml:"-"`

	// Dir is the directory of parity.yaml; relative SQLite paths resolve
	// against it.
	Dir string `yaml:"-"`
}

// Ignore lists what comparisons skip.
type Ignore struct {
	// JSON holds JSONPath-style paths skipped in JSON bodies and Inertia
	// page objects, e.g. "$..id" or "$.props.head".
	JSON []string `yaml:"json"`

	// Text holds regular expressions; what they match is left out of bodies
	// that are text, such as a CSV or a sitemap.
	Text []string `yaml:"text"`

	// Columns are left out of database rows in every tracked table, e.g.
	// "id" or "created_at".
	Columns []string `yaml:"columns"`
}

// Side is one of the two applications being compared.
type Side struct {
	URL string `yaml:"url"`

	// DB is the app's database: mysql://, postgres:// or sqlite:<path>.
	DB string `yaml:"db"`

	// Reset is a shell command that rebuilds and seeds the app's database,
	// run before every scenario, e.g. "php artisan migrate:fresh --seed --force".
	Reset string `yaml:"reset"`

	// Dir is the directory Reset runs in, relative to parity.yaml. Defaults
	// to the directory of parity.yaml.
	Dir string `yaml:"dir"`

	// CSRF overrides the top-level csrf settings for this side.
	CSRF *CSRF `yaml:"csrf"`
}

// WorkDir returns the absolute directory s.Reset runs in.
func (c *Config) WorkDir(s Side) string {
	switch {
	case s.Dir == "":
		return c.Dir
	case filepath.IsAbs(s.Dir):
		return s.Dir
	default:
		return filepath.Join(c.Dir, s.Dir)
	}
}

// CSRF names the cookie the app sets its token in and the header it expects
// the token back in. Both Laravel PHP and Laravel for Go default to
// XSRF-TOKEN and X-XSRF-TOKEN.
type CSRF struct {
	Cookie string `yaml:"cookie"`
	Header string `yaml:"header"`
}

// CSRFFor returns the CSRF settings for s, with defaults filled in.
func (c *Config) CSRFFor(s Side) CSRF {
	out := CSRF{Cookie: "XSRF-TOKEN", Header: "X-XSRF-TOKEN"}

	for _, set := range []*CSRF{&c.CSRF, s.CSRF} {
		if set == nil {
			continue
		}
		if set.Cookie != "" {
			out.Cookie = set.Cookie
		}
		if set.Header != "" {
			out.Header = set.Header
		}
	}

	return out
}

// Scenario is an ordered list of steps sent to both applications.
type Scenario struct {
	Name  string `yaml:"name"`
	Steps []Step `yaml:"steps"`

	// File is the path the scenario was loaded from.
	File string `yaml:"-"`
}

// Step is one request: exactly one of Get or Post is set.
type Step struct {
	Get    string            `yaml:"get"`
	Post   string            `yaml:"post"`
	Form   map[string]string `yaml:"form"`
	Expect *Expect           `yaml:"expect"`

	// Inertia sends the request the way the Inertia client does, so the app
	// answers with its page object as JSON.
	Inertia bool `yaml:"inertia"`
}

// Method returns the step's HTTP method.
func (s Step) Method() string {
	if s.Post != "" {
		return "POST"
	}
	return "GET"
}

// Path returns the step's request path.
func (s Step) Path() string {
	if s.Post != "" {
		return s.Post
	}
	return s.Get
}

// Expect holds optional assertions that apply to both sides.
type Expect struct {
	Status int `yaml:"status"`
}

// LoadConfig reads and validates a parity.yaml file. A key it does not
// know is an error, not ignored: a misspelt "track_table" would otherwise
// leave the database unchecked with nothing said.
func LoadConfig(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	var cfg Config
	if err := decodeOne(data, &cfg); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}

	if err := cfg.validate(); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}

	if cfg.IgnoreJSON, err = diff.ParsePaths(cfg.Ignore.JSON); err != nil {
		return nil, fmt.Errorf("%s: ignore.json: %w", path, err)
	}
	for _, expr := range cfg.Ignore.Text {
		re, err := regexp.Compile(expr)
		if err != nil {
			return nil, fmt.Errorf("%s: ignore.text: %w", path, err)
		}
		cfg.IgnoreText = append(cfg.IgnoreText, re)
	}

	if cfg.Dir, err = filepath.Abs(filepath.Dir(path)); err != nil {
		return nil, err
	}

	return &cfg, nil
}

// decodeOne reads the one YAML document of a file into out. A second one,
// after a --- line, is an error: it would be left out with nothing said.
func decodeOne(data []byte, out any) error {
	dec := yaml.NewDecoder(bytes.NewReader(data), yaml.Strict())
	if err := dec.Decode(out); err != nil && err != io.EOF {
		return err
	}
	var more any
	if err := dec.Decode(&more); err != nil && err != io.EOF {
		return err
	}
	if more != nil {
		return errors.New("holds more than one YAML document (a --- line); parity reads one a file, so give each a file of its own")
	}
	return nil
}

var tableName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*(\.[A-Za-z_][A-Za-z0-9_]*)?$`)

func (c *Config) validate() error {
	for _, s := range []struct {
		name string
		side Side
	}{{"old", c.Old}, {"new", c.New}} {
		name, side := s.name, s.side
		if side.URL == "" {
			return fmt.Errorf("%s.url is required", name)
		}

		u, err := url.Parse(side.URL)
		if err != nil || u.Scheme == "" || u.Host == "" {
			return fmt.Errorf("%s.url %q is not an absolute URL", name, side.URL)
		}

		if len(c.TrackTables) > 0 && side.DB == "" {
			return fmt.Errorf("%s.db is required when track_tables is set", name)
		}
	}

	if (c.Old.Reset == "") != (c.New.Reset == "") {
		return errors.New("old.reset and new.reset must be set together, so both apps start from the same data")
	}

	for _, t := range c.TrackTables {
		if !tableName.MatchString(t) {
			return fmt.Errorf("track_tables: %q is not a table name", t)
		}
	}

	return nil
}

// Load reads and validates a scenario file. As in LoadConfig, a key it
// does not know is an error: a misspelt "expcet" would leave a step
// unchecked.
func Load(path string) (*Scenario, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	var sc Scenario
	if err := decodeOne(data, &sc); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if err := sc.formsAsWritten(data); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}

	sc.File = path
	if sc.Name == "" {
		sc.Name = filepath.Base(path)
	}

	if err := sc.validate(); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}

	return &sc, nil
}

func (s *Scenario) validate() error {
	if len(s.Steps) == 0 {
		return errors.New("scenario has no steps")
	}

	for i, step := range s.Steps {
		switch {
		case step.Get != "" && step.Post != "":
			return fmt.Errorf("step %d: has both get and post", i+1)
		case step.Get == "" && step.Post == "":
			return fmt.Errorf("step %d: needs get or post (other methods are not supported yet)", i+1)
		case step.Get != "" && step.Form != nil:
			return fmt.Errorf("step %d: form is only allowed on post steps", i+1)
		}
	}

	return nil
}

// Discover returns the scenario files in dir and the folders in it, sorted
// by path. Files and folders whose name starts with a dot are left out, and
// a dir that is not there has none.
func Discover(dir string) ([]string, error) {
	var files []string
	err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		switch {
		case err != nil && path == dir && errors.Is(err, fs.ErrNotExist):
			return nil
		case err != nil:
			return err
		case path != dir && strings.HasPrefix(entry.Name(), "."):
			if entry.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if ext := filepath.Ext(path); !entry.IsDir() && (ext == ".yaml" || ext == ".yml") {
			files = append(files, path)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	sort.Strings(files)
	return files, nil
}
