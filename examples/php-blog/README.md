# php-blog: a parity example

A small blog written twice: once in Laravel PHP (`php/`) and once in Laravel for Go (`go/`). Both have login, a posts page (Inertia), a form that creates posts, and a JSON API. `parity` checks that they behave the same.

| | Old | New |
| --- | --- | --- |
| App | `php/` (Laravel 13, inertia-laravel 3) | `go/` (Laravel for Go 0.3) |
| URL | http://127.0.0.1:8100 | http://127.0.0.1:8200 |
| Database | `php/database/database.sqlite` | `go/storage/database.sqlite` |

Both seed the same user (`admin@example.com` / `password`) and two posts.

## Run it

You need PHP 8.3+, Composer, Go 1.27+ and Node.js.

```sh
# 1. Install and build once
cd php && composer install && cp .env.example .env && php artisan key:generate && cd ..
cd go && npm install && npm run build && cd ..

# 2. Start both apps (two terminals)
cd php && php artisan serve --port=8100
cd go && SERVER_PORT=8200 APP_URL=http://127.0.0.1:8200 go run .

# 3. Compare them
parity run
```

On Windows PowerShell, start the Go app with `$env:SERVER_PORT="8200"; $env:APP_URL="http://127.0.0.1:8200"; go run .`

`parity run` resets both databases before every scenario (the `reset` commands in `parity.yaml`), then runs the four scenarios in `scenarios/`. Expected result:

```
4 scenarios, 0 failed; 21 steps, 0 with differences
```

## See parity catch bugs

Start the Go app with `PARITY_DEMO_BUGS=1`. That turns on three porting mistakes (see `go/support/demobugs`), each in a different layer:

| Bug | Caught at | Parity reports |
| --- | --- | --- |
| The API lists posts newest first | `GET /api/posts` | `json $.data: same items in a different order (new order, by old position: 1, 0)` |
| Creating a post redirects to `/posts?created=1` | `POST /posts` | `location: old "/posts", new "/posts?created=1"` |
| Logging in marks the email as verified | `POST /login` | `db users: row changed only in new: {email: "admin@example.com", name: "Admin"} email_verified_at: from null to "2026-..."` |

`parity run` then exits with code 1.

## What the first run found

The first run against these two apps found one real difference: a 404 was a plain HTML page in PHP but an Inertia `Error` page in Go, because the Laravel for Go skeleton sets `ErrorPage: "Error"` on its Inertia middleware. The Go app now leaves it out (see `go/bootstrap/app.go`). Status codes alone would not have shown this.
