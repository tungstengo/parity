package postsapi

import (
	"go.laravel.com/model"
	"go.laravel.com/web"

	"blog/models"
	"blog/support/demobugs"
)

func Index(r *web.Request) *web.Response {
	query := model.Query[models.Post]().OrderBy("id")
	if demobugs.Enabled() {
		query = model.Query[models.Post]().OrderByDesc("id")
	}

	posts, err := query.Get(r)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(map[string]any{"data": posts})
}
