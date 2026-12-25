# parity

A single-binary CLI that checks a port: it sends the same requests to an old Laravel PHP app and its Laravel for Go (or Rust) rewrite and reports every difference (github.com/tungstengo/parity). Its sibling Tungsten, the admin panel, is github.com/tungstengo/tungsten.

## Rules

- Work one vertical slice at a time, with a test. Finish a slice before starting the next.
- Each slice ends with `go test ./...`, `go vet ./...` and `golangci-lint run ./...` (v2.15.0, config in `.golangci.yml`) passing, for the root module and `examples/php-blog/go`; CI also runs the live-database snapshots and the php-blog end-to-end run.
- Never guess Laravel for Go APIs from Laravel PHP: read the docs bundled with the installed version (`go list -m -f '{{.Dir}}' go.laravel.com` in `examples/php-blog/go`, then `docs/`).

## Commands

- Test: `go test ./... ./examples/php-blog/go/...`
- End to end: `scripts/php-blog-e2e.sh` (bash; `SKIP_SETUP=1` once both apps are installed), or by hand: `examples/php-blog/README.md`
- Try a newer Laravel for Go: `bash scripts/compat.sh v0.5.0` (no version: the newest published) moves the example's go.mod to it, then run the end to end check; `git checkout` its go.mod and go.sum to undo. CI's nightly `Compatibility` workflow does the same and opens an issue on failure
- Release archives: `scripts/release.sh v0.1.0`; pushing a `v*` tag runs `.github/workflows/release.yml`
