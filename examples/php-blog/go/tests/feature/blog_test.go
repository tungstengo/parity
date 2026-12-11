package feature_test

import (
	"net/url"
	"testing"

	"go.laravel.com/db"

	"blog/tests"
)

var admin = url.Values{"email": {"admin@example.com"}, "password": {"password"}}

func TestGuestsAreSentToLogin(t *testing.T) {
	client := tests.New(t)

	client.Get("/posts").AssertRedirect("/login")
	client.Get("/login").AssertOK().AssertInertia("Auth/Login")
}

func TestLoginShowsPosts(t *testing.T) {
	client := tests.New(t)
	client.Seed("database")

	client.Post("/login", admin).AssertRedirect("/posts")

	client.Get("/posts").AssertOK().
		AssertInertia("Posts/Index").
		AssertProp("posts.1.title", "Second post")
}

func TestWrongPasswordGoesBack(t *testing.T) {
	client := tests.New(t)
	client.Seed("database")

	client.Get("/login")
	client.Post("/login", url.Values{"email": {"admin@example.com"}, "password": {"wrong"}}).
		AssertRedirect("/login")
}

func TestCreatePost(t *testing.T) {
	client := tests.New(t)
	client.Seed("database")
	client.Post("/login", admin)

	client.Post("/posts", url.Values{"title": {"  Merhaba  "}, "body": {"İlk gönderi"}}).
		AssertRedirect("/posts")

	client.AssertDatabaseHas("posts", db.Values{"title": "Merhaba", "body": "İlk gönderi", "user_id": 1})
}

func TestAPIListsPosts(t *testing.T) {
	client := tests.New(t)
	client.Seed("database")

	client.GetJSON("/api/posts").AssertOK()
}
