# Changelog

parity follows [semantic versioning](https://semver.org). Until 1.0 a minor release (0.x) may change the command line or the file formats; every such change is listed here.

## Unreleased

## v0.1.1 (2026-12-25)

Answers that differ, or that prove nothing, no longer pass as the same. **A run that was green can turn red**: each line below that says so names what to do when the difference is meant.

- Fixed: these passed as the same.
  - An Inertia page's flash data and its list of deferred props are compared (`ignore.json` takes `$.flash` and `$.deferredProps`).
  - Texts are compared line by line: CSV, XML, plain text and JSON that does not parse. The new `ignore.text` takes regular expressions for what is meant to differ, such as a time.
  - A body that changes its kind says so: HTML against text, a file or an empty body. JSON with more after its end counts as JSON that does not parse.
  - Both apps answering 500 or more, or 419, is a difference unless the step has `expect: {status: 500}`: it used to pass, and hid two broken apps.
  - A redirect that moves between http and https, or that loses its `#fragment`.
- Fixed: scenarios left out in silence. Those in folders under `scenarios/` run too, and a file with a second YAML document (after `---`) is an error.
- Fixed: a form's values are sent as the file has them. YAML's own reading turned `12.50` into `12.5` and `01234` into `668`.
- Fixed: `%2F` in a step's path stays `%2F`.
- Fixed: `parity explain` masks tokens, secrets, API keys, card numbers and the like as well as passwords, in the answers, the database rows and the differences as well as the form.
- Fixed: a reset that passes the five minute limit is stopped with everything it started; parity waited for its children. Ctrl+C stops it the same way, and a run that was stopped reports nothing.
- Fixed: a wrong SQLite path is an error that names the path. It used to make an empty database there and report a missing table.
- Fixed: a FLOAT or REAL column reads the same on MySQL, PostgreSQL and SQLite: `1000000`, not `1e+06`, and `0.1`, not `0.10000000149011612`.
- Steps can carry notes, in every report: a page whose HTML differs (parity does not compare it), files that differ, a form sent without a CSRF token.
- One item added to or taken from a list is one line instead of one for every item it moved, and two long texts are shown from where they differ.
- A step that could not run says how many after it were left out.
- The php-blog example runs on Laravel for Go v0.5.0, with no change to its code. Every night CI runs it on the newest published one.

## v0.1.0 (2026-12-18)

First public release.

- `parity run` compares status codes, redirects, headers, JSON field by field, Inertia props and database changes between two apps, with scenario files in YAML, app resets, HTML and JUnit reports and a non-zero exit code on differences.
- `parity discover` writes a smoke test of every page from the PHP app's routes; `parity explain` shows both answers to one step, ready for an issue or an AI agent; `parity init` writes a starting configuration.
- Release archives for Linux, macOS and Windows (amd64, arm64) with checksums.
- Nothing is skipped in silence: a key `parity.yaml` or a scenario does not know is an error (a misspelt `expcet` used to leave a step unchecked); an app that does not answer, or an answer over 10 MiB, stops the step and the run exits 2, "could not run", instead of 1, "the apps differ".
- Passwords in database URLs stay hidden in messages also when the URL does not parse, is the MySQL driver's own form or carries `password=` in its query.
- The README says what parity does not check: HTML outside Inertia, tables outside `track_tables`, concurrency, answers over 10 MiB.
- The php-blog example runs on Laravel for Go v0.4.0, which needed no change to its code; parity finds the same three demo bugs and no other difference.
- Fixed: the same data read differently on SQLite, MySQL and PostgreSQL, so a port that moved databases saw differences that were not there. A DECIMAL or NUMERIC prints without trailing zeros (12.50 is 12.5, as SQLite keeps it), and JSON in one form, keys in order and no spaces (as MySQL's JSON and PostgreSQL's JSONB rewrite it). A test writes one row of the types Laravel apps use to each of the three and expects the same; CI runs it on MySQL 8.4 and PostgreSQL 17.
- Changed since v0.1.0-alpha.2: a JSON array holding the same items in another order is one line, `$.data: same items in a different order (new order, by old position: 1, 0)`, instead of one line per field of every item that moved.
- Changed since v0.1.0-alpha.1: a database row one side updated is reported as one line, `row changed only in new: {…} col: from X to Y`, instead of a removed and an added row; a row both sides wrote with different values as `row differs: {…} col: old X, new Y`. Tools that read the text report for `row added only in` / `row removed only in` see those only for rows with no counterpart.
