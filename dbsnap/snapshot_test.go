package dbsnap

import (
	"context"
	"database/sql"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestDiff(t *testing.T) {
	before := Snapshot{"posts": {
		{"id": "1", "title": "A", "updated_at": "t1"},
		{"id": "2", "title": "B", "updated_at": "t1"},
		{"id": "3", "title": "C", "updated_at": "t1"},
	}}
	after := Snapshot{"posts": {
		{"id": "3", "title": "C", "updated_at": "t2"}, // only an ignored column changed
		{"id": "1", "title": "A", "updated_at": "t1"}, // unchanged, different order
		{"id": "4", "title": "D", "updated_at": "t2"}, // added
		{"id": "5", "title": "D", "updated_at": "t2"}, // added twice with the same data
	}} // id 2 removed

	got := Diff(before, after, []string{"id", "updated_at"})["posts"]

	if s := rows(got.Added); s != `{title: "D"}|{title: "D"}` {
		t.Errorf("added = %s", s)
	}
	if s := rows(got.Removed); s != `{title: "B"}` {
		t.Errorf("removed = %s", s)
	}
}

func TestCompare(t *testing.T) {
	oldChanges := map[string]Changes{
		"posts":    {Added: []Row{{"title": "Merhaba"}}},
		"comments": {Removed: []Row{{"body": "x"}}},
	}
	newChanges := map[string]Changes{
		"posts":    {Added: []Row{{"title": "MERHABA"}}},
		"comments": {Removed: []Row{{"body": "x"}}},
	}

	got := strings.Join(Compare(oldChanges, newChanges), "\n")
	want := strings.Join([]string{
		`db posts: row added only in old: {title: "Merhaba"}`,
		`db posts: row added only in new: {title: "MERHABA"}`,
	}, "\n")
	if got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}

	if d := Compare(oldChanges, oldChanges); len(d) != 0 {
		t.Fatalf("equal changes gave %q", d)
	}
}

func TestNormalize(t *testing.T) {
	ts := time.Date(2026, 12, 4, 15, 0, 0, 0, time.FixedZone("TRT", 3*3600))
	tests := []struct {
		in   any
		want string
	}{
		{nil, Null},
		{[]byte("abc"), "abc"},
		{true, "1"},
		{false, "0"},
		{int64(42), "42"},
		{float64(3), "3"},
		{float64(2.5), "2.5"},
		{ts, "2026-12-04T12:00:00Z"},
		// Timestamps as text, as SQLite and some drivers return them...
		{"2026-12-04 12:00:00", "2026-12-04T12:00:00Z"},
		{[]byte("2026-12-04 15:00:00+03:00"), "2026-12-04T12:00:00Z"},
		{"2026-12-04T12:00:00.5Z", "2026-12-04T12:00:00.5Z"},
		{"2026-12-04 12:00:00.123456", "2026-12-04T12:00:00.123456Z"},
		// Text that only looks date-like stays as it is...
		{"2026-12-04", "2026-12-04"},
		{"2026-12-04 meeting notes", "2026-12-04 meeting notes"},
	}
	for _, tt := range tests {
		if got := normalize(tt.in); got != tt.want {
			t.Errorf("normalize(%#v) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestSQLiteSnapshot(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()

	raw, err := sql.Open("sqlite", filepath.Join(dir, "app.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer raw.Close()
	for _, q := range []string{
		`CREATE TABLE posts (id INTEGER PRIMARY KEY, title TEXT, body TEXT)`,
		`INSERT INTO posts (title, body) VALUES ('Merhaba', NULL)`,
	} {
		if _, err := raw.Exec(q); err != nil {
			t.Fatal(err)
		}
	}

	db, err := Open(ctx, "sqlite:app.sqlite", dir)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	snap, err := db.Snapshot(ctx, []string{"posts"})
	if err != nil {
		t.Fatal(err)
	}
	if s := rows(snap["posts"]); s != `{body: null, id: "1", title: "Merhaba"}` {
		t.Fatalf("posts = %s", s)
	}

	if _, err := db.Snapshot(ctx, []string{"missing"}); err == nil {
		t.Fatal("expected an error for a missing table")
	}
}

func TestParseURL(t *testing.T) {
	tests := []struct {
		url, base, driver, dsn string
	}{
		{"mysql://root@127.0.0.1/blog", "", "mysql", "root@tcp(127.0.0.1:3306)/blog?parseTime=true"},
		{"mysql://u:p%40ss@db:3307/blog", "", "mysql", "u:p@ss@tcp(db:3307)/blog?parseTime=true"},
		{"postgres://postgres@127.0.0.1/laravel", "", "pgx", "postgres://postgres@127.0.0.1/laravel"},
		{"sqlite:storage/app.sqlite", "/proj", "sqlite", filepath.Join("/proj", "storage/app.sqlite")},
		{"sqlite:///var/data/app.sqlite", "/proj", "sqlite", "/var/data/app.sqlite"},
		{"sqlite:///C:/data/app.sqlite", "/proj", "sqlite", "C:/data/app.sqlite"},
	}
	for _, tt := range tests {
		driver, dsn, _, err := parseURL(tt.url, tt.base)
		if err != nil {
			t.Errorf("parseURL(%q): %v", tt.url, err)
			continue
		}
		if driver != tt.driver || dsn != tt.dsn {
			t.Errorf("parseURL(%q) = %s %q, want %s %q", tt.url, driver, dsn, tt.driver, tt.dsn)
		}
	}

	if _, _, _, err := parseURL("oracle://x", ""); err == nil {
		t.Error("expected an error for an unknown scheme")
	}
}

func TestRedact(t *testing.T) {
	for _, raw := range []string{
		"mysql://root:secret@127.0.0.1/blog",
		"postgres://app:s3cr%t@db.internal/app",      // does not parse as a URL
		"postgres://app:p@ss:secret@db.internal/app", // an @ in the password
		"root:secret@tcp(127.0.0.1:3306)/blog",       // the MySQL driver's own form
		"postgres://db.internal/app?user=app&password=secret",
	} {
		got := redact(raw)
		if strings.Contains(got, "secret") || strings.Contains(got, "s3cr") || !strings.Contains(got, "xxxxx") {
			t.Errorf("redact(%q) = %q", raw, got)
		}
	}
	if got := redact("sqlite:storage/app.sqlite"); got != "sqlite:storage/app.sqlite" {
		t.Errorf("a URL without a password changed: %q", got)
	}
}

func rows(rs []Row) string {
	parts := make([]string, len(rs))
	for i, r := range rs {
		parts[i] = r.String()
	}
	return strings.Join(parts, "|")
}

// An update is one line naming what changed, not a removal and an addition;
// a row both sides wrote differently is one line too; rows that only share
// nulls, or differ in more than half their columns, stay apart.
func TestCompareChangedRows(t *testing.T) {
	before := Row{"email": "a@example.com", "name": "Admin", "verified_at": Null}
	after := Row{"email": "a@example.com", "name": "Admin", "verified_at": "2026-12-13T10:00:00Z"}
	newOnly := map[string]Changes{"users": {Added: []Row{after}, Removed: []Row{before}}}
	got := Compare(map[string]Changes{"users": {}}, newOnly)
	want := []string{`db users: row changed only in new: {email: "a@example.com", name: "Admin"} verified_at: from null to "2026-12-13T10:00:00Z"`}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("got:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}

	oldPost := Row{"title": "Hello", "body": "Same.", "status": "draft"}
	newPost := Row{"title": "Hello", "body": "Same.", "status": "published"}
	got = Compare(map[string]Changes{"posts": {Added: []Row{oldPost}}}, map[string]Changes{"posts": {Added: []Row{newPost}}})
	want = []string{`db posts: row differs: {body: "Same.", title: "Hello"} status: old "draft", new "published"`}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("got:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}

	// Two columns differ out of three, and the one they share is null: two
	// unrelated rows, reported as they are.
	a := Row{"title": "A", "body": "x", "deleted_at": Null}
	b := Row{"title": "B", "body": "y", "deleted_at": Null}
	got = Compare(map[string]Changes{"posts": {Added: []Row{a}}}, map[string]Changes{"posts": {Added: []Row{b}}})
	if len(got) != 2 || !strings.Contains(got[0], "row added only in old") || !strings.Contains(got[1], "row added only in new") {
		t.Fatalf("unrelated rows were paired: %q", got)
	}
}

// SQLite makes a file that is not there, and a wrong path then read as "no
// such table".
func TestOpenDoesNotMakeADatabase(t *testing.T) {
	dir := t.TempDir()
	_, err := Open(context.Background(), "sqlite:nowhere.sqlite", dir)
	if err == nil || !strings.Contains(err.Error(), "there is no SQLite database at "+filepath.Join(dir, "nowhere.sqlite")) {
		t.Errorf("err = %v, want the path that has no database", err)
	}
	if left, _ := filepath.Glob(filepath.Join(dir, "*")); len(left) != 0 {
		t.Errorf("left %q behind", left)
	}
}
