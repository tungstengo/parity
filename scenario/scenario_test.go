package scenario

import (
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func write(t *testing.T, dir, name, body string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoadConfig(t *testing.T) {
	tests := []struct {
		name    string
		body    string
		wantErr string
	}{
		{"valid", "old: {url: http://127.0.0.1:8000, db: 'sqlite:old.sqlite'}\nnew: {url: http://127.0.0.1:8080, db: 'sqlite:new.sqlite'}\ntrack_tables: [users, public.posts]\n", ""},
		{"missing new", "old: {url: http://127.0.0.1:8000}\n", "new.url is required"},
		{"relative url", "old: {url: /foo}\nnew: {url: http://x}\n", "old.url \"/foo\" is not an absolute URL"},
		{"bad yaml", "old: [\n", "parity.yaml"},
		{"track without db", "old: {url: http://127.0.0.1:8000, db: 'sqlite:a'}\nnew: {url: http://127.0.0.1:8080}\ntrack_tables: [posts]\n", "new.db is required"},
		{"bad table", "old: {url: http://127.0.0.1:8000, db: 'sqlite:a'}\nnew: {url: http://127.0.0.1:8080, db: 'sqlite:b'}\ntrack_tables: ['posts; drop']\n", "is not a table name"},
		{"reset on one side", "old: {url: http://127.0.0.1:8000, reset: 'php artisan migrate:fresh --seed'}\nnew: {url: http://127.0.0.1:8080}\n", "old.reset and new.reset must be set together"},
		{"bad ignore pattern", "old: {url: http://127.0.0.1:8000}\nnew: {url: http://127.0.0.1:8080}\nignore: {text: ['(']}\n", "ignore.text: error parsing regexp"},
		{"bad ignore path", "old: {url: http://127.0.0.1:8000}\nnew: {url: http://127.0.0.1:8080}\nignore: {json: [id]}\n", "ignore.json: path \"id\" must start with $"},
		{"two documents", "old: {url: http://127.0.0.1:8000}\nnew: {url: http://127.0.0.1:8080}\n---\ntrack_tables: [posts]\n", "more than one YAML document"},
		{"unknown key", "old: {url: http://127.0.0.1:8000, db: 'sqlite:a'}\nnew: {url: http://127.0.0.1:8080, db: 'sqlite:b'}\ntrack_table: [posts]\n", "track_table"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := write(t, t.TempDir(), "parity.yaml", tt.body)

			cfg, err := LoadConfig(path)
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				if cfg.Old.URL != "http://127.0.0.1:8000" || cfg.New.URL != "http://127.0.0.1:8080" {
					t.Fatalf("got %+v", cfg)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("error = %v, want it to contain %q", err, tt.wantErr)
			}
		})
	}
}

func TestLoadScenario(t *testing.T) {
	tests := []struct {
		name     string
		body     string
		wantName string
		wantErr  string
	}{
		{"get steps", "name: Home\nsteps:\n  - get: /\n  - get: /up\n    expect: {status: 200}\n", "Home", ""},
		{"name defaults to file", "steps:\n  - get: /\n", "s.yaml", ""},
		{"no steps", "name: Empty\n", "", "no steps"},
		{"post with form", "steps:\n  - get: /login\n  - post: /login\n    form: {email: a@b.c, password: secret}\n    expect: {status: 302}\n", "s.yaml", ""},
		// A key parity does not know is an error, not left unchecked.
		{"unknown method", "steps:\n  - get: /\n  - put: /x\n", "", "put"},
		{"misspelt expect", "steps:\n  - get: /\n    expcet: {status: 200}\n", "", "expcet"},
		{"two scenarios in a file", "steps:\n  - get: /\n---\nsteps:\n  - get: /x\n", "", "more than one YAML document"},
		{"a line before and after", "---\nsteps:\n  - get: /\n---\n", "s.yaml", ""},
		{"a list in a form", "steps:\n  - post: /\n    form: {tags: [a, b]}\n", "", "cannot unmarshal"},
		{"get and post", "steps:\n  - get: /\n    post: /\n", "", "step 1: has both get and post"},
		{"form on get", "steps:\n  - get: /\n    form: {a: b}\n", "", "step 1: form is only allowed on post steps"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := write(t, t.TempDir(), "s.yaml", tt.body)

			sc, err := Load(path)
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				if sc.Name != tt.wantName || sc.File != path {
					t.Fatalf("got name %q file %q", sc.Name, sc.File)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("error = %v, want it to contain %q", err, tt.wantErr)
			}
		})
	}
}

func TestCSRFFor(t *testing.T) {
	cfg := &Config{
		CSRF: CSRF{Header: "X-CSRF-TOKEN"},
		New:  Side{CSRF: &CSRF{Cookie: "csrf"}},
	}

	if got := (&Config{}).CSRFFor(Side{}); got != (CSRF{Cookie: "XSRF-TOKEN", Header: "X-XSRF-TOKEN"}) {
		t.Errorf("defaults = %+v", got)
	}
	if got := cfg.CSRFFor(cfg.Old); got != (CSRF{Cookie: "XSRF-TOKEN", Header: "X-CSRF-TOKEN"}) {
		t.Errorf("old = %+v", got)
	}
	if got := cfg.CSRFFor(cfg.New); got != (CSRF{Cookie: "csrf", Header: "X-CSRF-TOKEN"}) {
		t.Errorf("new = %+v", got)
	}
}

func TestDiscover(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "b.yaml", "")
	write(t, dir, "a.yml", "")
	write(t, dir, "notes.txt", "")
	// Those in folders run too; hidden ones do not.
	for _, folder := range []string{filepath.Join("admin", "users"), ".drafts"} {
		if err := os.MkdirAll(filepath.Join(dir, folder), 0o755); err != nil {
			t.Fatal(err)
		}
		write(t, dir, filepath.Join(folder, "c.yaml"), "")
	}
	write(t, dir, ".hidden.yaml", "")

	files, err := Discover(dir)
	if err != nil {
		t.Fatal(err)
	}

	want := []string{filepath.Join(dir, "a.yml"), filepath.Join(dir, "admin", "users", "c.yaml"), filepath.Join(dir, "b.yaml")}
	if strings.Join(files, ",") != strings.Join(want, ",") {
		t.Fatalf("got %v, want %v", files, want)
	}
}

// A form sends text, so a field goes out as the file has it: YAML reads
// 12.50 as 12.5 and 01234 as the octal 668.
func TestFormValuesAreSentAsWritten(t *testing.T) {
	path := write(t, t.TempDir(), "s.yaml", `
steps:
  - get: /x
  - post: /x
    form: {price: 12.50, code: 007, zip: 01234, big: 12345678901234567890, exp: 1e3, on: true, day: 2026-12-25, text: '1.0', none: , nil: null, plus: "+90", phone: +905, minus: -7.10, hex: 0x1F, sep: 1_000, inf: .inf, tagged: !!str 012, block: yes}
  - post: /y
    form: &first
      zip: 00100
      active: false
      note: |
        two
        lines
  - post: /z
    form: {<<: *first, zip: 007}
`)
	sc, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range map[int]map[string]string{
		1: {"price": "12.50", "code": "007", "zip": "01234", "big": "12345678901234567890", "exp": "1e3", "on": "true", "day": "2026-12-25", "text": "1.0", "none": "", "nil": "", "plus": "+90", "phone": "+905", "minus": "-7.10", "hex": "0x1F", "sep": "1_000", "inf": ".inf", "tagged": "012", "block": "yes"},
		2: {"zip": "00100", "active": "false", "note": "two\nlines\n"},
		3: {"zip": "007", "active": "false", "note": "two\nlines\n"},
	} {
		if got := sc.Steps[i].Form; !maps.Equal(got, want) {
			t.Errorf("step %d sends %q\nwant %q", i+1, got, want)
		}
	}
}
