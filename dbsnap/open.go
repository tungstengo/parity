// Package dbsnap takes snapshots of database tables and finds the rows a
// request added or removed.
package dbsnap

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
	_ "github.com/jackc/pgx/v5/stdlib" // registers "pgx"
	_ "modernc.org/sqlite"             // registers "sqlite"
)

// DB is an open connection to one app's database.
type DB struct {
	sql     *sql.DB
	dialect dialect
}

type dialect int

const (
	dialectMySQL dialect = iota
	dialectPostgres
	dialectSQLite
)

// Open connects to the database a URL names:
//
//	mysql://user:pass@host:3306/name   (also mariadb://)
//	postgres://user:pass@host:5432/name (also postgresql://)
//	sqlite:path/to/file.sqlite          (relative to baseDir)
//	sqlite:///absolute/path.sqlite
func Open(ctx context.Context, rawURL, baseDir string) (*DB, error) {
	driver, dsn, d, err := parseURL(rawURL, baseDir)
	if err != nil {
		return nil, err
	}

	// SQLite makes the file it is asked for, and a wrong path would read as
	// a database without tables.
	if path, _, _ := strings.Cut(dsn, "?"); d == dialectSQLite {
		if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
			return nil, fmt.Errorf("there is no SQLite database at %s", path)
		}
	}

	conn, err := sql.Open(driver, dsn)
	if err != nil {
		return nil, err
	}
	if err := conn.PingContext(ctx); err != nil {
		conn.Close()
		return nil, fmt.Errorf("connecting to %s: %w", redact(rawURL), err)
	}

	return &DB{sql: conn, dialect: d}, nil
}

// Close closes the connection.
func (db *DB) Close() error { return db.sql.Close() }

func parseURL(rawURL, baseDir string) (driver, dsn string, d dialect, err error) {
	scheme, rest, ok := strings.Cut(rawURL, ":")
	if !ok {
		return "", "", 0, fmt.Errorf("database URL %q has no scheme", redact(rawURL))
	}

	switch strings.ToLower(scheme) {
	case "mysql", "mariadb":
		dsn, err := mysqlDSN(rawURL)
		return "mysql", dsn, dialectMySQL, err
	case "postgres", "postgresql":
		return "pgx", rawURL, dialectPostgres, nil
	case "sqlite", "sqlite3":
		return "sqlite", sqlitePath(rest, baseDir), dialectSQLite, nil
	default:
		return "", "", 0, fmt.Errorf("database URL %q: unsupported scheme %q", redact(rawURL), scheme)
	}
}

func mysqlDSN(rawURL string) (string, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return "", fmt.Errorf("database URL %q: %w", redact(rawURL), err)
	}

	cfg := mysql.NewConfig()
	cfg.Net = "tcp"
	// Read DATETIME and TIMESTAMP as time.Time in UTC, as PostgreSQL's driver
	// does, so a MySQL side and a PostgreSQL side normalize alike...
	cfg.ParseTime = true
	cfg.Loc = time.UTC
	cfg.Addr = u.Host
	if u.Port() == "" {
		cfg.Addr = u.Hostname() + ":3306"
	}
	cfg.DBName = strings.TrimPrefix(u.Path, "/")
	if u.User != nil {
		cfg.User = u.User.Username()
		cfg.Passwd, _ = u.User.Password()
	}
	for k, v := range u.Query() {
		if cfg.Params == nil {
			cfg.Params = map[string]string{}
		}
		cfg.Params[k] = v[0]
	}

	return cfg.FormatDSN(), nil
}

var windowsDrive = regexp.MustCompile(`^/[A-Za-z]:`)

// drivePath is a path that starts with a drive letter, such as C:/data.
var drivePath = regexp.MustCompile(`^[A-Za-z]:[/\\]`)

func sqlitePath(rest, baseDir string) string {
	p := rest
	switch {
	case strings.HasPrefix(p, "///"):
		p = p[2:] // sqlite:///abs → /abs
	case strings.HasPrefix(p, "//"):
		p = p[2:]
	}
	if windowsDrive.MatchString(p) {
		p = p[1:] // /C:/x → C:/x
	}

	// A drive path (C:/x) is rooted on every OS, so a Windows path in a
	// scenario file means the same on a Linux runner.
	rooted := filepath.IsAbs(p) || strings.HasPrefix(p, "/") || strings.HasPrefix(p, `\`) || drivePath.MatchString(p)
	if !rooted && baseDir != "" {
		p = filepath.Join(baseDir, p)
	}
	return p
}

// redact hides a password in a database URL so it never reaches output,
// also when the URL does not parse (a password with an @ or a %), when it
// is a driver's own form (root:secret@tcp(host)/db) and in a password
// query parameter.
func redact(rawURL string) string {
	out := rawURL
	if u, err := url.Parse(rawURL); err == nil && u.User != nil && u.Scheme != "" {
		if _, ok := u.User.Password(); ok {
			u.User = url.UserPassword(u.User.Username(), "xxxxx")
		}
		out = u.String()
	} else {
		out = userPassword.ReplaceAllString(out, "${1}:xxxxx@")
	}
	return passwordParam.ReplaceAllString(out, "${1}=xxxxx")
}

var (
	// userPassword is "user:password@" at the start, after an optional
	// scheme, up to the last @ before the host.
	userPassword = regexp.MustCompile(`^((?:[A-Za-z][A-Za-z0-9+.-]*://)?[^:/@]*):[^/]*@`)
	// passwordParam is a password in the query: ?password=..., &pwd=...
	passwordParam = regexp.MustCompile(`(?i)\b(password|passwd|pwd|pass)=[^&\s]*`)
)
