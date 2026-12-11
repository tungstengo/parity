package dbsnap

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Row is one table row with every value normalized to a string, so rows from
// MySQL, PostgreSQL and SQLite compare equal when they hold the same data.
// NULL is stored as the Null marker, never as an empty string.
type Row map[string]string

// Null is the value a NULL column holds in a Row.
const Null = "\x00NULL"

// Snapshot holds every row of the tracked tables at one moment.
type Snapshot map[string][]Row

// Snapshot reads every row of tables.
func (db *DB) Snapshot(ctx context.Context, tables []string) (Snapshot, error) {
	snap := Snapshot{}
	for _, t := range tables {
		rows, err := db.readTable(ctx, t)
		if err != nil {
			return nil, fmt.Errorf("reading %s: %w", t, err)
		}
		snap[t] = rows
	}
	return snap, nil
}

func (db *DB) readTable(ctx context.Context, table string) ([]Row, error) {
	rows, err := db.sql.QueryContext(ctx, "SELECT * FROM "+db.quote(table))
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	cols, err := rows.Columns()
	if err != nil {
		return nil, err
	}

	var out []Row
	for rows.Next() {
		values := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range values {
			ptrs[i] = &values[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, err
		}

		row := make(Row, len(cols))
		for i, c := range cols {
			row[c] = normalize(values[i])
		}
		out = append(out, row)
	}

	return out, rows.Err()
}

// quote quotes a table name, which the config has already checked is a plain
// identifier with an optional schema.
func (db *DB) quote(table string) string {
	q := `"`
	if db.dialect == dialectMySQL {
		q = "`"
	}
	parts := strings.Split(table, ".")
	for i, p := range parts {
		parts[i] = q + p + q
	}
	return strings.Join(parts, ".")
}

func normalize(v any) string {
	switch t := v.(type) {
	case nil:
		return Null
	case []byte:
		return normalizeText(string(t))
	case string:
		return normalizeText(t)
	case bool:
		// MySQL has no boolean type; tinyint(1) reads back as 0/1...
		if t {
			return "1"
		}
		return "0"
	case int64:
		return strconv.FormatInt(t, 10)
	case float64:
		if t == math.Trunc(t) && math.Abs(t) < 1e15 {
			return strconv.FormatInt(int64(t), 10)
		}
		return strconv.FormatFloat(t, 'g', -1, 64)
	case time.Time:
		return t.UTC().Format(time.RFC3339Nano)
	default:
		return fmt.Sprint(t)
	}
}

// timestampLayouts are how databases print timestamps as text: SQLite keeps
// them as text, and drivers return some types as strings.
var timestampLayouts = []string{
	time.RFC3339Nano,
	"2006-01-02 15:04:05.999999999-07:00",
	"2006-01-02 15:04:05.999999999Z07:00",
	"2006-01-02 15:04:05.999999999",
	"2006-01-02T15:04:05.999999999",
}

// normalizeText rewrites a value that is a timestamp printed as text into
// the same RFC 3339 UTC form a time.Time gets, so "2026-01-01 10:00:00"
// from one database equals 2026-01-01T10:00:00Z from another. Other text
// is returned unchanged.
func normalizeText(s string) string {
	if len(s) < len("2006-01-02 15:04:05") || len(s) > 40 || s[4] != '-' || s[7] != '-' {
		return s
	}
	for _, layout := range timestampLayouts {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UTC().Format(time.RFC3339Nano)
		}
	}
	return s
}

// Changes are the rows a step added to and removed from one table, with the
// ignored columns already left out.
type Changes struct {
	Added   []Row
	Removed []Row
}

// Diff returns, per table, the rows that are in after but not before (added)
// and the reverse (removed), comparing whole rows so order does not matter.
// Ignored columns are dropped afterwards; an update that only touched an
// ignored column (such as updated_at) cancels out.
func Diff(before, after Snapshot, ignore []string) map[string]Changes {
	out := map[string]Changes{}
	for table, afterRows := range after {
		added := subtract(afterRows, before[table])
		removed := subtract(before[table], afterRows)

		added, removed = project(added, ignore), project(removed, ignore)
		added, removed = subtract(added, removed), subtract(removed, added)

		out[table] = Changes{Added: sorted(added), Removed: sorted(removed)}
	}
	return out
}

// Compare reports the differences between the changes the old and new apps
// made, one line per row that only one side added or removed.
func Compare(oldChanges, newChanges map[string]Changes) []string {
	tables := make([]string, 0, len(oldChanges))
	for t := range oldChanges {
		tables = append(tables, t)
	}
	sort.Strings(tables)

	var lines []string
	for _, t := range tables {
		o, n := oldChanges[t], newChanges[t]
		for _, r := range subtract(o.Added, n.Added) {
			lines = append(lines, fmt.Sprintf("db %s: row added only in old: %s", t, r))
		}
		for _, r := range subtract(n.Added, o.Added) {
			lines = append(lines, fmt.Sprintf("db %s: row added only in new: %s", t, r))
		}
		for _, r := range subtract(o.Removed, n.Removed) {
			lines = append(lines, fmt.Sprintf("db %s: row removed only in old: %s", t, r))
		}
		for _, r := range subtract(n.Removed, o.Removed) {
			lines = append(lines, fmt.Sprintf("db %s: row removed only in new: %s", t, r))
		}
	}
	return lines
}

// String renders a row as {col: "value", ...} with sorted columns. It is also
// the row's identity when rows are compared.
func (r Row) String() string {
	cols := make([]string, 0, len(r))
	for c := range r {
		cols = append(cols, c)
	}
	sort.Strings(cols)

	var b strings.Builder
	b.WriteByte('{')
	for i, c := range cols {
		if i > 0 {
			b.WriteString(", ")
		}
		v := r[c]
		if v == Null {
			v = "null"
		} else {
			v = strconv.Quote(v)
		}
		b.WriteString(c + ": " + v)
	}
	b.WriteByte('}')
	return b.String()
}

// subtract returns the rows of a not matched by a row of b, counting
// duplicates, so two identical inserts are not hidden by one.
func subtract(a, b []Row) []Row {
	counts := map[string]int{}
	for _, r := range b {
		counts[r.String()]++
	}

	var out []Row
	for _, r := range a {
		k := r.String()
		if counts[k] > 0 {
			counts[k]--
			continue
		}
		out = append(out, r)
	}
	return out
}

func project(rows []Row, ignore []string) []Row {
	if len(ignore) == 0 {
		return rows
	}
	out := make([]Row, len(rows))
	for i, r := range rows {
		p := make(Row, len(r))
		for c, v := range r {
			p[c] = v
		}
		for _, c := range ignore {
			delete(p, c)
		}
		out[i] = p
	}
	return out
}

func sorted(rows []Row) []Row {
	sort.Slice(rows, func(i, j int) bool { return rows[i].String() < rows[j].String() })
	return rows
}

// Lines lists one side's changes for people: "+ users {…}" for an added
// row, "- users {…}" for a removed one, tables in name order.
func Lines(changes map[string]Changes) []string {
	tables := make([]string, 0, len(changes))
	for t := range changes {
		tables = append(tables, t)
	}
	sort.Strings(tables)

	var lines []string
	for _, t := range tables {
		for _, r := range sorted(changes[t].Removed) {
			lines = append(lines, fmt.Sprintf("- %s %s", t, r))
		}
		for _, r := range sorted(changes[t].Added) {
			lines = append(lines, fmt.Sprintf("+ %s %s", t, r))
		}
	}
	return lines
}
