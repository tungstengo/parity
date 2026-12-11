# Security

Please report a vulnerability privately, through GitHub's **Report a vulnerability** button on this repository's Security tab, rather than in a public issue. You will get an answer within a few days, and credit in the release notes if you want it.

parity runs on a developer's machine or in CI: it sends HTTP requests to two apps you point it at, runs the reset commands from your `parity.yaml` and reads the databases you list. Issues that let a scenario file, a response or a database row make it do something else (run other commands, write outside its report paths, leak a credential into a report) are especially welcome.

- Reports and `parity explain --markdown` mask password fields.
- Release archives come with SHA-256 checksums; CI runs `govulncheck` and the race detector.
