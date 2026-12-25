package dbsnap

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// typed is one row of the column types Laravel apps use, in each
// database's own types, as migrations make them there. A port that moves
// from one database to another must read back the same row, or parity
// reports a difference that is only the database's way of printing it.
var typed = map[dialect]struct{ ddl, insert string }{
	dialectSQLite: {
		`CREATE TABLE parity_typed (id INTEGER PRIMARY KEY, price NUMERIC NOT NULL, day DATE NOT NULL,
			meta TEXT NOT NULL, at DATETIME NOT NULL, flag TINYINT(1) NOT NULL, ref VARCHAR(36) NOT NULL,
			ratio REAL NOT NULL, score REAL NOT NULL, small REAL NOT NULL, big INTEGER NOT NULL, body TEXT NOT NULL)`,
		`INSERT INTO parity_typed VALUES (1, 12.50, '2026-12-04', '{"b": [1, 2], "a": 1}', '2026-12-04 12:00:00', 1,
			'a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a11', 0.25, 1000000, 0.1, 9007199254740993, 'Merhaba dünya')`,
	},
	dialectMySQL: {
		`CREATE TABLE parity_typed (id BIGINT PRIMARY KEY, price DECIMAL(10,2) NOT NULL, day DATE NOT NULL,
			meta JSON NOT NULL, at DATETIME NOT NULL, flag TINYINT(1) NOT NULL, ref CHAR(36) NOT NULL,
			ratio DOUBLE NOT NULL, score FLOAT NOT NULL, small FLOAT NOT NULL, big BIGINT NOT NULL, body TEXT NOT NULL)`,
		`INSERT INTO parity_typed VALUES (1, 12.50, '2026-12-04', '{"b": [1, 2], "a": 1}', '2026-12-04 12:00:00', 1,
			'a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a11', 0.25, 1000000, 0.1, 9007199254740993, 'Merhaba dünya')`,
	},
	dialectPostgres: {
		`CREATE TABLE parity_typed (id BIGINT PRIMARY KEY, price NUMERIC(10,2) NOT NULL, day DATE NOT NULL,
			meta JSONB NOT NULL, at TIMESTAMP(0) WITHOUT TIME ZONE NOT NULL, flag BOOLEAN NOT NULL, ref UUID NOT NULL,
			ratio DOUBLE PRECISION NOT NULL, score REAL NOT NULL, small REAL NOT NULL, big BIGINT NOT NULL, body TEXT NOT NULL)`,
		`INSERT INTO parity_typed VALUES (1, 12.50, '2026-12-04', '{"b": [1, 2], "a": 1}', '2026-12-04 12:00:00', TRUE,
			'a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a11', 0.25, 1000000, 0.1, 9007199254740993, 'Merhaba dünya')`,
	},
}

// sameEverywhere is how that row reads on every database.
const sameEverywhere = `{at: "2026-12-04T12:00:00Z", big: "9007199254740993", body: "Merhaba dünya", day: "2026-12-04T00:00:00Z", ` +
	`flag: "1", id: "1", meta: "{\"a\":1,\"b\":[1,2]}", price: "12.5", ratio: "0.25", ref: "a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a11", score: "1000000", small: "0.1"}`

// The same row reads the same on SQLite, MySQL and PostgreSQL, whatever
// types each gives its columns: a decimal, a date, JSON, a boolean, a uuid,
// an integer past what a float holds exactly.
func TestTheSameRowEverywhere(t *testing.T) {
	urls := map[string]string{"sqlite": "sqlite:typed.sqlite"}
	for name, env := range map[string]string{"mysql": "PARITY_TEST_MYSQL", "postgres": "PARITY_TEST_POSTGRES"} {
		if u := os.Getenv(env); u != "" {
			urls[name] = u
		}
	}
	for name, url := range urls {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "typed.sqlite"), nil, 0o644); err != nil {
				t.Fatal(err)
			}
			db, err := Open(ctx, url, dir)
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			exec(t, db.sql, `DROP TABLE IF EXISTS parity_typed`)
			exec(t, db.sql, typed[db.dialect].ddl)
			t.Cleanup(func() { _, _ = db.sql.Exec(`DROP TABLE IF EXISTS parity_typed`) })
			exec(t, db.sql, typed[db.dialect].insert)

			snap, err := db.Snapshot(ctx, []string{"parity_typed"})
			if err != nil {
				t.Fatal(err)
			}
			if got := snap["parity_typed"][0].String(); got != sameEverywhere {
				t.Errorf("the row reads\n%s\nwant\n%s", got, sameEverywhere)
			}
		})
	}
}

func TestDecimalsAndJSON(t *testing.T) {
	for _, c := range []struct {
		value any
		kind  string
		want  string
	}{
		{"12.50", "NUMERIC", "12.5"},
		{[]byte("12.00"), "DECIMAL", "12"},
		{"-0.00", "NUMERIC", "0"},
		{"1500", "DECIMAL", "1500"},
		{float32(1000000), "FLOAT", "1000000"}, // MySQL's FLOAT, not 1e+06
		{float32(0.1), "FLOAT", "0.1"},
		{float64(float32(0.1)), "FLOAT4", "0.1"}, // PostgreSQL's REAL, widened by its driver
		{0.1, "DOUBLE", "0.1"},
		{"1.10", "TEXT", "1.10"}, // text keeps its zeros
		{"1.10", "VARCHAR", "1.10"},
		{nil, "NUMERIC", Null},
		{`{"b": 1, "a": "<b>"}`, "TEXT", `{"a":"<b>","b":1}`},
		{`[1.0, 2]`, "JSONB", `[1.0,2]`}, // numbers as written
		{`{oops}`, "TEXT", `{oops}`},
		{`[1, 2] and more`, "TEXT", `[1, 2] and more`},
		{`{"a": 1} {"b": 2}`, "TEXT", `{"a": 1} {"b": 2}`},
	} {
		if got := normalizeAs(c.value, c.kind); got != c.want {
			t.Errorf("%v as %s = %q, want %q", c.value, c.kind, got, c.want)
		}
	}
}
