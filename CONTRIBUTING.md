# Contributing

Thanks for helping. Issues and pull requests are welcome, in English or Turkish.

## Before you start

- For anything larger than a small fix, open an issue first so we can agree on the approach.
- Tungsten targets [Laravel for Go](https://laravel.com/go), which is in beta. Check the docs bundled with the version in `go.mod` (`go list -m -f '{{.Dir}}' go.laravel.com`, then `docs/`) rather than assuming the PHP API.

## Checks

A pull request should pass what CI runs:

```sh
cp examples/php-blog/go/.env.example examples/php-blog/go/.env
go test ./... ./examples/php-blog/go/...
go vet ./... ./examples/php-blog/go/...
golangci-lint run ./...                 # v2.15.0, config in .golangci.yml
scripts/php-blog-e2e.sh                 # parity against a real Laravel PHP app and its Go port (PHP 8.3+ with Composer, Go, Node)
```

Add a test with every behaviour change; table tests are the usual shape here.
