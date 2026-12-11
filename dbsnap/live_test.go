package dbsnap

import (
	"context"
	"database/sql"
	"os"
	"strings"
	"testing"
)

// TestLiveDatabases runs against real servers when their URLs are set, as
// CI does with service containers:
//
//	PARITY_TEST_MYSQL=mysql://root:secret@127.0.0.1:3306/parity
//	PARITY_TEST_POSTGRES=postgres://postgres:secret@127.0.0.1:5432/parity?sslmode=disable
//
// The same rows must snapshot to the same normalized values on every
// database, or parity would report false differences between a MySQL app and
// its PostgreSQL port.
func TestLiveDatabases(t *testing.T) {
	ran := false
	for _, env := range []string{"PARITY_TEST_MYSQL", "PARITY_TEST_POSTGRES"} {
		url := os.Getenv(env)
		if url == "" {
			continue
		}
		ran = true
		t.Run(env, func(t *testing.T) { checkDatabase(t, url) })
	}
	if !ran {
		t.Skip("set PARITY_TEST_MYSQL or PARITY_TEST_POSTGRES to run against real databases")
	}
}

func checkDatabase(t *testing.T, url string) {
	ctx := context.Background()
	db, err := Open(ctx, url, "")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	ddl := `CREATE TABLE parity_posts (
		id INTEGER PRIMARY KEY,
		title VARCHAR(100) NOT NULL,
		published BOOLEAN NOT NULL,
		views INTEGER NOT NULL,
		note VARCHAR(100) NULL,
		created_at TIMESTAMP NOT NULL
	)`
	exec(t, db.sql, `DROP TABLE IF EXISTS parity_posts`)
	exec(t, db.sql, ddl)
	t.Cleanup(func() { _, _ = db.sql.Exec(`DROP TABLE IF EXISTS parity_posts`) })

	insert := `INSERT INTO parity_posts (id, title, published, views, note, created_at) VALUES (1, 'Merhaba dünya', TRUE, 42, NULL, '2026-12-04 12:00:00')`
	exec(t, db.sql, insert)

	before, err := db.Snapshot(ctx, []string{"parity_posts"})
	if err != nil {
		t.Fatal(err)
	}
	got := before["parity_posts"][0].String()
	want := `{created_at: "2026-12-04T12:00:00Z", id: "1", note: null, published: "1", title: "Merhaba dünya", views: "42"}`
	if got != want {
		t.Errorf("row normalized as\n%s\nwant\n%s", got, want)
	}

	exec(t, db.sql, `UPDATE parity_posts SET published = FALSE WHERE id = 1`)
	after, err := db.Snapshot(ctx, []string{"parity_posts"})
	if err != nil {
		t.Fatal(err)
	}
	changes := Diff(before, after, []string{"id"})["parity_posts"]
	if len(changes.Added) != 1 || len(changes.Removed) != 1 || !strings.Contains(changes.Added[0].String(), `published: "0"`) {
		t.Errorf("update seen as %+v", changes)
	}
}

func exec(t *testing.T, db *sql.DB, query string) {
	t.Helper()
	if _, err := db.Exec(query); err != nil {
		t.Fatalf("%s: %v", strings.Fields(query)[0], err)
	}
}
