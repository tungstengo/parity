package dbsnap

import (
	"context"
	"encoding/json"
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
	// A column's type decides how some values print: a decimal's trailing
	// zeros are the database's, not the data's.
	kinds := make([]string, len(cols))
	if types, err := rows.ColumnTypes(); err == nil {
		for i, ct := range types {
			kinds[i] = strings.ToUpper(ct.DatabaseTypeName())
		}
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
			row[c] = normalizeAs(values[i], kinds[i])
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

// normalizeAs normalizes a value of a column of the given database type.
// A DECIMAL or NUMERIC prints without trailing zeros, as SQLite, which has
// no such type, keeps it: 12.50 on MySQL or PostgreSQL is 12.5 there.
func normalizeAs(v any, kind string) string {
	// PostgreSQL's driver widens a REAL to 64 bits, digits it never had
	// included.
	if f, ok := v.(float64); ok && kind == "FLOAT4" {
		v = float32(f)
	}
	s := normalize(v)
	if s != Null && (strings.HasPrefix(kind, "DECIMAL") || strings.HasPrefix(kind, "NUMERIC")) {
		return trimDecimal(s)
	}
	return s
}

// trimDecimal drops the trailing zeros of a decimal number's fraction:
// "12.50" is "12.5", "12.00" is "12", "-0.0" is "0". Anything else is
// returned as it is.
func trimDecimal(s string) string {
	dot := strings.IndexByte(s, '.')
	if dot < 0 || strings.ContainsAny(s, "eE") {
		return s
	}
	if _, err := strconv.ParseFloat(s, 64); err != nil {
		return s
	}
	s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	if s == "-0" || s == "" || s == "-" {
		return "0"
	}
	return s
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
	case float32:
		return floatText(float64(t), 32)
	case float64:
		return floatText(t, 64)
	case time.Time:
		return t.UTC().Format(time.RFC3339Nano)
	default:
		return fmt.Sprint(t)
	}
}

// floatText prints a number of the given bits: a whole one without an
// exponent, any other in the fewest digits that read back the same.
func floatText(f float64, bits int) string {
	if f == math.Trunc(f) && math.Abs(f) < 1e15 {
		return strconv.FormatInt(int64(f), 10)
	}
	return strconv.FormatFloat(f, 'g', -1, bits)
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
	if j, ok := normalizeJSON(s); ok {
		return j
	}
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
// made. A row one side changed (removed in its old form, added in its new)
// is one line naming the columns that changed; a row both sides wrote but
// with different values is one line naming those; the rest is one line per
// row only one side added or removed.
func Compare(oldChanges, newChanges map[string]Changes) []string {
	tables := make([]string, 0, len(oldChanges))
	for t := range oldChanges {
		tables = append(tables, t)
	}
	sort.Strings(tables)

	var lines []string
	for _, t := range tables {
		o, n := oldChanges[t], newChanges[t]
		oAdded, nAdded := subtract(o.Added, n.Added), subtract(n.Added, o.Added)
		oRemoved, nRemoved := subtract(o.Removed, n.Removed), subtract(n.Removed, o.Removed)

		// An update on one side only: its old and new form, paired.
		var changed []pair
		changed, oRemoved, oAdded = pairUp(oRemoved, oAdded)
		for _, p := range changed {
			lines = append(lines, fmt.Sprintf("db %s: row changed only in old: %s %s", t, p.same(), p.change(fromTo)))
		}
		changed, nRemoved, nAdded = pairUp(nRemoved, nAdded)
		for _, p := range changed {
			lines = append(lines, fmt.Sprintf("db %s: row changed only in new: %s %s", t, p.same(), p.change(fromTo)))
		}
		// The same row written by both sides, with different values.
		var differ []pair
		differ, oAdded, nAdded = pairUp(oAdded, nAdded)
		for _, p := range differ {
			lines = append(lines, fmt.Sprintf("db %s: row differs: %s %s", t, p.same(), p.change(oldNew)))
		}

		for _, r := range oAdded {
			lines = append(lines, fmt.Sprintf("db %s: row added only in old: %s", t, r))
		}
		for _, r := range nAdded {
			lines = append(lines, fmt.Sprintf("db %s: row added only in new: %s", t, r))
		}
		for _, r := range oRemoved {
			lines = append(lines, fmt.Sprintf("db %s: row removed only in old: %s", t, r))
		}
		for _, r := range nRemoved {
			lines = append(lines, fmt.Sprintf("db %s: row removed only in new: %s", t, r))
		}
	}
	return lines
}

// pair is two forms of one row: a before and an after, or one side's and
// the other's.
type pair struct{ a, b Row }

// same renders the columns both forms share, as the row's identity.
func (p pair) same() string {
	r := Row{}
	for c, v := range p.a {
		if p.b[c] == v {
			r[c] = v
		}
	}
	return r.String()
}

// change renders the columns that differ, each with show(a's value, b's).
func (p pair) change(show func(a, b string) string) string {
	var cols []string
	for c, v := range p.a {
		if p.b[c] != v {
			cols = append(cols, c)
		}
	}
	sort.Strings(cols)
	parts := make([]string, len(cols))
	for i, c := range cols {
		parts[i] = c + ": " + show(quote(p.a[c]), quote(p.b[c]))
	}
	return strings.Join(parts, ", ")
}

// pairUp pairs rows of a with rows of b that look like one row in two
// forms: the same columns, at most half of them different, and at least
// one column with a value that is not null in common, so unrelated rows
// are not taken for one. Each row of a takes its closest match in b. It
// returns the pairs and the rows left unpaired.
func pairUp(a, b []Row) (pairs []pair, restA, restB []Row) {
	used := make([]bool, len(b))
	for _, ra := range a {
		best, bestDiff := -1, 0
		for j, rb := range b {
			if used[j] || len(ra) != len(rb) {
				continue
			}
			diff, shared := 0, false
			for c, v := range ra {
				w, ok := rb[c]
				switch {
				case !ok:
					diff = len(ra) + 1
				case w != v:
					diff++
				case v != Null:
					shared = true
				}
			}
			if !shared || diff == 0 || diff*2 > len(ra) {
				continue
			}
			if best < 0 || diff < bestDiff {
				best, bestDiff = j, diff
			}
		}
		if best < 0 {
			restA = append(restA, ra)
			continue
		}
		used[best] = true
		pairs = append(pairs, pair{ra, b[best]})
	}
	for j, rb := range b {
		if !used[j] {
			restB = append(restB, rb)
		}
	}
	return pairs, restA, restB
}

// fromTo shows one side's update; oldNew the two sides' values, as JSON
// differences show them.
func fromTo(a, b string) string { return "from " + a + " to " + b }
func oldNew(a, b string) string { return "old " + a + ", new " + b }

// quote renders a value as a row shows it: null, or a quoted string.
func quote(v string) string {
	if v == Null {
		return "null"
	}
	return strconv.Quote(v)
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
		b.WriteString(c + ": " + quote(r[c]))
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

// normalizeJSON rewrites a JSON object or array in one form: keys in
// order, no spaces, numbers as they were written. MySQL's JSON and
// PostgreSQL's JSONB print it their own way, and SQLite keeps it as the app
// wrote it, so the same data would otherwise differ.
func normalizeJSON(s string) (string, bool) {
	t := strings.TrimSpace(s)
	if len(t) < 2 || (t[0] != '{' || t[len(t)-1] != '}') && (t[0] != '[' || t[len(t)-1] != ']') {
		return "", false
	}
	dec := json.NewDecoder(strings.NewReader(t))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil || dec.More() {
		return "", false
	}
	var b strings.Builder
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return "", false
	}
	return strings.TrimSuffix(b.String(), "\n"), true
}
