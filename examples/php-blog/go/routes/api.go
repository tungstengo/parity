package routes

import (
	"go.laravel.com/config"
	"go.laravel.com/routing"

	"blog/handlers/postsapi"
)

func API(route *routing.Router, cfg *config.Config) {
	route.Get("/posts", postsapi.Index)
}
