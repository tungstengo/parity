# Changelog

parity follows [semantic versioning](https://semver.org). Until 1.0 a minor release (0.x) may change the command line or the file formats; every such change is listed here.

## Unreleased

First public release.

- `parity run` compares status codes, redirects, headers, JSON field by field, Inertia props and database changes between two apps, with scenario files in YAML, app resets, HTML and JUnit reports and a non-zero exit code on differences.
- `parity discover` writes a smoke test of every page from the PHP app's routes; `parity explain` shows both answers to one step, ready for an issue or an AI agent; `parity init` writes a starting configuration.
- Release archives for Linux, macOS and Windows (amd64, arm64) with checksums.
