package runner

import (
	"database/sql"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tungstengo/parity/scenario"
)

// blogApp stores posts in its own SQLite database. POST /posts inserts one;
// transform changes the title before it is stored.
func blogApp(t *testing.T, dbPath string, transform func(string) string) *httptest.Server {
	t.Helper()

	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })

	if _, err := db.Exec(`CREATE TABLE posts (id INTEGER PRIMARY KEY, title TEXT NOT NULL, created_at TEXT)`); err != nil {
		t.Fatal(err)
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/posts" {
			w.WriteHeader(http.StatusOK)
			return
		}
		_, err := db.Exec(`INSERT INTO posts (title, created_at) VALUES (?, ?)`,
			transform(r.FormValue("title")), time.Now().Format(time.RFC3339Nano))
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Location", "/posts")
		w.WriteHeader(http.StatusFound)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func blogConfig(t *testing.T, transformNew func(string) string) *scenario.Config {
	t.Helper()
	dir := t.TempDir()
	same := func(s string) string { return s }

	// The old app has seeded posts the new one lacks; only changes count...
	oldApp := blogApp(t, filepath.Join(dir, "old.sqlite"), same)
	seed, _ := sql.Open("sqlite", filepath.Join(dir, "old.sqlite"))
	if _, err := seed.Exec(`INSERT INTO posts (title) VALUES ('seeded')`); err != nil {
		t.Fatal(err)
	}
	seed.Close()

	newApp := blogApp(t, filepath.Join(dir, "new.sqlite"), transformNew)

	return &scenario.Config{
		Old:         scenario.Side{URL: oldApp.URL, DB: "sqlite:old.sqlite"},
		New:         scenario.Side{URL: newApp.URL, DB: "sqlite:new.sqlite"},
		TrackTables: []string{"posts"},
		Ignore:      scenario.Ignore{Columns: []string{"id", "created_at"}},
		Dir:         dir,
	}
}

var createPost = scenario.Step{Post: "/posts", Form: map[string]string{"title": "Merhaba"}}

func TestDatabaseChangesMatch(t *testing.T) {
	r := New(blogConfig(t, func(s string) string { return s }))
	defer r.Close()

	res := r.Run(t.Context(), &scenario.Scenario{Name: "db", Steps: []scenario.Step{{Get: "/"}, createPost}})

	if res.Failed() {
		t.Fatalf("expected no differences, got %+v", res.Steps)
	}
}

func TestDatabaseChangesDiffer(t *testing.T) {
	r := New(blogConfig(t, strings.ToUpper))
	defer r.Close()

	res := r.Run(t.Context(), &scenario.Scenario{Name: "db", Steps: []scenario.Step{createPost}})

	want := []string{
		`db posts: row added only in old: {title: "Merhaba"}`,
		`db posts: row added only in new: {title: "MERHABA"}`,
	}
	if got := res.Steps[0].Diffs; strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("diffs:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestDatabaseOpenError(t *testing.T) {
	cfg := blogConfig(t, func(s string) string { return s })
	cfg.New.DB = "mysql://root@127.0.0.1:1/nope"
	r := New(cfg)
	defer r.Close()

	res := r.Run(t.Context(), &scenario.Scenario{Name: "db", Steps: []scenario.Step{createPost}})

	if err := res.Err; err == nil || !strings.HasPrefix(err.Error(), "new db:") {
		t.Fatalf("err = %v, want a new db error", err)
	}
}
