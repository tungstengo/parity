package bootstrap

import (
	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"blog/commands"
	"blog/database/migrations"
	"blog/database/schema"
	"blog/database/seeders"
	"blog/jobs"
	"blog/listeners"
	"blog/models"
	"blog/resources"
	"blog/routes"
	"blog/services"
)

func Options() laravel.Options {
	return laravel.Options{
		Routes: laravel.Routes{
			Web:      routes.Web,
			API:      routes.API,
			Channels: routes.Channels,
			Health:   "/up",
		},
		Middleware: func(m *laravel.Middleware, cfg *config.Config) {
			m.Web.Append(auth.Session[models.User]{})

			// No ErrorPage: the PHP app renders errors as plain HTML, not
			// through Inertia, and parity found the difference on 404s...
			m.Web.Append(inertia.Middleware{
				Share: share,
			})
		},
		Views: resources.Views,

		Drivers:    []db.Driver{sqlite.Driver},
		Migrations: migrations.All,
		Schema:     schema.Dumps,
		Seeders:    seeders.All,

		Commands:  commands.All,
		Schedule:  commands.Schedule,
		Listeners: listeners.All,
		Jobs:      jobs.All,

		Services: laravel.BuildServices(services.New),
	}
}

// share adds nothing: the PHP app only shares Inertia's own errors prop,
// and parity compares both apps' props one to one...
func share(r *web.Request) (inertia.Props, error) {
	return nil, nil
}
