package seeders

import (
	"context"

	laravel "go.laravel.com"
	"go.laravel.com/hash"
	"go.laravel.com/model"

	"blog/models"
)

var All = []laravel.Seeder{
	{Name: "database", Run: database},
}

// database seeds the same rows as the PHP app's DatabaseSeeder, so parity
// compares both apps from identical data.
func database(ctx context.Context) error {
	password, err := hash.Make(ctx, "password")
	if err != nil {
		return err
	}

	admin := models.User{Name: "Admin", Email: "admin@example.com", Password: password}
	if err := model.Create(ctx, &admin); err != nil {
		return err
	}

	for _, p := range []models.Post{
		{Title: "First post", Body: "Merhaba dünya."},
		{Title: "Second post", Body: "Laravel Go ile taşındı."},
	} {
		p.UserID = admin.ID
		if err := model.Create(ctx, &p); err != nil {
			return err
		}
	}

	return nil
}
