#!/usr/bin/env bash
# End-to-end check of parity against examples/php-blog: starts the Laravel
# PHP blog (port 8100) and its Laravel for Go port (port 8200), runs
# `parity run` and expects no differences, then restarts the Go app with
# PARITY_DEMO_BUGS=1 and expects parity to exit 1 with all three bugs found.
#
# Needs PHP 8.3+ with Composer, Go and Node. Run from anywhere:
#
#   scripts/php-blog-e2e.sh           # set up both apps, then check
#   SKIP_SETUP=1 scripts/php-blog-e2e.sh
set -euo pipefail

root="$(cd "$(dirname "$0")/.." && pwd)"
blog="$root/examples/php-blog"
bin="$root/dist/parity-e2e"
logs="$blog/reports/e2e"
mkdir -p "$logs" "$(dirname "$bin")"

pids=()
stop_apps() {
	for pid in "${pids[@]:-}"; do
		[ -n "$pid" ] && kill "$pid" 2>/dev/null || true
	done
	pids=()
	sleep 1
}
trap stop_apps EXIT

# free fails when something already listens on a port, so a server left
# over from an earlier run cannot answer in place of the one started here.
free() { # port...
	for port in "$@"; do
		if curl -s -o /dev/null --max-time 2 "http://127.0.0.1:$port/"; then
			echo "port $port is already in use; stop what runs there first" >&2
			return 1
		fi
	done
}

wait_for() { # url
	for _ in $(seq 1 90); do
		if curl -fsS -o /dev/null "$1"; then return 0; fi
		sleep 1
	done
	echo "timed out waiting for $1" >&2
	return 1
}

echo "== build parity"
(cd "$root" && go build -o "$bin" ./cmd/parity)

if [ -z "${SKIP_SETUP:-}" ]; then
	echo "== set up the PHP app"
	(
		cd "$blog/php"
		composer install --no-interaction --no-progress --prefer-dist
		[ -f .env ] || cp .env.example .env
		php artisan key:generate --force
		touch database/database.sqlite
		php artisan migrate:fresh --seed --force
	)
	echo "== set up the Go app"
	(
		cd "$blog/go"
		npm ci
		npm run build
		[ -f .env ] || cp .env.example .env
		go run . key:generate --force
		go build -o app-e2e .
		./app-e2e migrate:fresh --seed --force
	)
fi
(cd "$blog/go" && [ -x app-e2e ] || go build -o app-e2e .)

# Each server is exec'd, so its pid is the server's own and kill stops it
# (php artisan serve would leave its php -S child running).
start_apps() { # extra env for the Go app
	free 8100 8200
	(cd "$blog/php/public" && exec php -S 127.0.0.1:8100 ../vendor/laravel/framework/src/Illuminate/Foundation/resources/server.php >"$logs/php.log" 2>&1) &
	pids+=($!)
	(cd "$blog/go" && exec env SERVER_PORT=8200 APP_URL=http://127.0.0.1:8200 "$@" ./app-e2e >"$logs/go.log" 2>&1) &
	pids+=($!)
	wait_for http://127.0.0.1:8100/login
	wait_for http://127.0.0.1:8200/login
}

echo "== parity run: the port must match"
start_apps
(cd "$blog" && "$bin" run)
stop_apps

echo "== parity run with PARITY_DEMO_BUGS=1: all three bugs must be found"
start_apps PARITY_DEMO_BUGS=1
set +e
(cd "$blog" && "$bin" run) | tee "$logs/bugs.txt"
code=${PIPESTATUS[0]}
set -e
stop_apps

if [ "$code" -ne 1 ]; then
	echo "parity exited $code with the demo bugs on, want 1" >&2
	exit 1
fi
for want in '$.data: same items in a different order' 'new "/posts?created=1"' 'email_verified_at: from null to'; do
	if ! grep -qF "$want" "$logs/bugs.txt"; then
		echo "parity did not report: $want" >&2
		exit 1
	fi
done
echo "== ok: no differences without the bugs, all three found with them"
