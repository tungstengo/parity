# Changelog

parity follows [semantic versioning](https://semver.org). Until 1.0 a minor release (0.x) may change the command line or the file formats; every such change is listed here.

## Unreleased

First public release.

- `parity run` compares status codes, redirects, headers, JSON field by field, Inertia props and database changes between two apps, with scenario files in YAML, app resets, HTML and JUnit reports and a non-zero exit code on differences.
- `parity discover` writes a smoke test of every page from the PHP app's routes; `parity explain` shows both answers to one step, ready for an issue or an AI agent; `parity init` writes a starting configuration.
- Release archives for Linux, macOS and Windows (amd64, arm64) with checksums.
- Nothing is skipped in silence: a key `parity.yaml` or a scenario does not know is an error (a misspelt `expcet` used to leave a step unchecked); an app that does not answer, or an answer over 10 MiB, stops the step and the run exits 2, "could not run", instead of 1, "the apps differ".
- Passwords in database URLs stay hidden in messages also when the URL does not parse, is the MySQL driver's own form or carries `password=` in its query.
- The README says what parity does not check: HTML outside Inertia, tables outside `track_tables`, concurrency, answers over 10 MiB.
- The php-blog example runs on Laravel for Go v0.3.0 (its user type implements `auth.Authenticatable`, as v0.3 asks); parity finds the same three demo bugs and no other difference.
- Fixed: the same data read differently on SQLite, MySQL and PostgreSQL, so a port that moved databases saw differences that were not there. A DECIMAL or NUMERIC prints without trailing zeros (12.50 is 12.5, as SQLite keeps it), and JSON in one form, keys in order and no spaces (as MySQL's JSON and PostgreSQL's JSONB rewrite it). A test writes one row of the types Laravel apps use to each of the three and expects the same; CI runs it on MySQL 8.4 and PostgreSQL 17.
- Changed since v0.1.0-alpha.2: a JSON array holding the same items in another order is one line, `$.data: same items in a different order (new order, by old position: 1, 0)`, instead of one line per field of every item that moved.
- Changed since v0.1.0-alpha.1: a database row one side updated is reported as one line, `row changed only in new: {…} col: from X to Y`, instead of a removed and an added row; a row both sides wrote with different values as `row differs: {…} col: old X, new Y`. Tools that read the text report for `row added only in` / `row removed only in` see those only for rows with no counterpart.
