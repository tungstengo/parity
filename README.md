# parity

Prove that a port behaves like the original. `parity` sends the same requests to your old Laravel PHP app and to its Laravel for Go (or Rust) rewrite, then reports every difference: status codes, redirects, JSON field by field, Inertia page props, and the rows each request adds, changes or removes in the database.

It is a single binary, it exits non-zero when the apps differ, and it writes JUnit XML, so it drops into CI next to your tests.

```
$ parity run
PASS  Home page (scenarios/home.yaml)
  reset both apps (2.4s)
  ok    1. GET /  [200]
FAIL  Log in and publish a post (scenarios/posts.yaml)
  reset both apps (2.3s)
  ok    1. POST /login  [302]
  diff  2. POST /posts
        location: old "/posts", new "/posts?created=1"
  diff  3. GET /api/posts
        json $.data[0].title: old "First post", new "Second post"

2 scenarios, 1 failed; 4 steps, 2 with differences
```

## Install

```sh
go install github.com/tungstengo/parity/cmd/parity@latest
```

or download a binary for Linux, macOS or Windows (amd64, arm64) from the [releases page](https://github.com/tungstengo/parity/releases).

## Quick start

```sh
parity init                       # writes parity.yaml and scenarios/home.yaml
parity discover --php ../old-app  # a smoke test of every page, from the PHP routes
# set old.url and new.url in parity.yaml, start both apps
parity run
```

## parity.yaml

```yaml
old:                                   # the Laravel PHP app
  url: http://127.0.0.1:8000
  dir: ../old-app                      # where reset runs, relative to this file
  reset: php artisan migrate:fresh --seed --force
  db: mysql://root@127.0.0.1:3306/app_old

new:                                   # its port
  url: http://127.0.0.1:8080
  dir: ../new-app
  reset: ./app migrate:fresh --seed --force
  db: mysql://root@127.0.0.1:3306/app_new

track_tables: [users, posts, comments]
compare_headers: [content-type]

ignore:
  columns: [id, created_at, updated_at, remember_token]
  json: ["$..id", "$..created_at", "$..updated_at", "$.props.head"]
```

| Key | Meaning |
| --- | --- |
| `old`, `new` | Each app's base `url`; optional `reset` command (run in `dir` before every scenario, both or neither, 5 minute limit) and `db` |
| `db` | `mysql://` or `mariadb://`, `postgres://`, `sqlite:path` (relative to parity.yaml) or `sqlite:///absolute/path` |
| `track_tables` | Tables snapshotted before and after every step; the two sides' changes are compared |
| `compare_headers` | Response headers compared on every step (none by default) |
| `ignore.columns` | Columns left out of tracked rows |
| `ignore.json` | Paths left out of JSON bodies and Inertia pages: `$.a.b`, `$..a`, `[*]`, `[n]` |
| `csrf` | Cookie and header the token travels in; defaults `XSRF-TOKEN` / `X-XSRF-TOKEN`, as in both Laravel PHP and Laravel for Go. Per side: `old.csrf`, `new.csrf` |

## Scenarios

A scenario is a YAML file in `scenarios/`: steps sent to both apps in order.

```yaml
name: Log in and publish a post
steps:
  - get: /login
  - post: /login
    form: {email: admin@example.com, password: password}
    expect: {status: 302}
  - post: /posts
    form: {title: Hello, body: Same on both sides.}
  - get: /posts
    inertia: true          # ask the way the Inertia client does; compare the page JSON
```

Each side gets its own cookie jar, so logins and CSRF tokens are kept apart. `post` sends the form urlencoded with the CSRF cookie's value in the header, like Axios and Inertia do. Redirects are not followed: the `Location` itself is compared.

## What is compared

| Layer | How |
| --- | --- |
| Status | Exactly |
| Redirects | `Location`: a redirect to the app's own host is compared as a path, query parameters in sorted order |
| JSON | Structurally, field by field, minus `ignore.json`; array order matters, and an array that holds the same items in another order is one line naming the new order |
| Inertia | Component name and props, read from `X-Inertia` answers or from the HTML (`data-page` in Inertia v1/v2, the JSON script of v3). A 409 version mismatch is followed like a browser would |
| Headers | Only those in `compare_headers`; `content-type` ignoring case and spaces |
| Database | The rows each step added and removed in `track_tables`, per side, as multisets. An update one side made shows as one line, `row changed only in new: {…} col: from X to Y`; a row both sides wrote with different values as `row differs: {…} col: old X, new Y`; an update that only touched ignored columns disappears. Two forms count as one row when they have the same columns, share a non-null value and differ in at most half of them. Values are normalised: booleans to `1`/`0`, times to UTC |

## What it does not check

Parity proves what it compares, and only that. Know where it stops:

- **HTML pages that are not Inertia.** A Blade page is compared by status and redirect only, not by its markup. Check those with your own tests, or put their data behind Inertia or JSON first.
- **Order inside arrays matters, order of keys does not.** A list the new app returns in another order is a difference, which is usually right (a sorted list) and sometimes noise (an unordered set): ignore that field with `ignore.json`.
- **Only the tables in `track_tables`.** Writes to other tables, files, queues, mail and calls to other services are not seen. Track every table the scenario touches.
- **One request at a time.** Each side runs the steps in order with one session; races, locks and load are out of scope.
- **Answers up to 10 MiB.** A larger answer stops the step with an error rather than comparing part of it.
- **The same starting data.** Without `reset` on both sides, a difference may come from the data rather than the code.

Tools that record traffic and replay it (shadow traffic, request mirroring) cover what real users do; parity covers what your scenarios say, before anyone uses the new app. They work well together.

## Commands

| Command | |
| --- | --- |
| `parity init [dir]` | Write a sample `parity.yaml` and `scenarios/home.yaml` (`--force` overwrites) |
| `parity discover` | Write `scenarios/routes.yaml`: a GET step for every route of the PHP app without parameters, from `php artisan route:list --json` (`--php dir`, or `--from routes.json` without PHP) |
| `parity run [scenario...]` | Run the scenarios (all of `scenarios/` by default). `-c parity.yaml`, `--scenarios dir`, `--no-reset`, `--fail-fast`, `--html report.html`, `--junit junit.xml` |
| `parity explain <scenario> <step>` | Run a scenario up to one step and show both apps' full answers to it: status, headers, body, database changes, differences on top. `--markdown` writes it ready for an issue or an AI agent |
| `parity --version` | |

Exit codes: `0` the apps match, `1` they differ, `2` parity could not run (a bad config or a key it does not know, a failed reset, a database or an app that does not answer, an answer over 10 MiB).

## Hand a difference to your AI agent

```sh
parity explain scenarios/posts.yaml 4 --markdown
```

prints the step's context (the steps before it, the form it sent), the differences, and what each app answered, ending with an instruction to make the port answer like the original. Paste it into Claude Code, Cursor or an issue. Password fields are masked.

## In CI

```yaml
- run: parity run --junit parity.xml --html parity.html
- uses: actions/upload-artifact@v4
  if: always()
  with: {name: parity-report, path: "parity.*"}
```

## Example

[`examples/php-blog`](examples/php-blog) is a Laravel PHP blog and its Laravel for Go port, with three deliberate porting bugs (`PARITY_DEMO_BUGS=1`) that parity finds: a JSON order change, a redirect with an extra query, and a database column set only on one side.

## License

MIT, see [LICENSE](LICENSE). Docs: [tungstengo.com/docs/parity](https://tungstengo.com/docs/parity/). parity is a sibling of [Tungsten](https://github.com/tungstengo/tungsten), the admin panel for Laravel for Go.
