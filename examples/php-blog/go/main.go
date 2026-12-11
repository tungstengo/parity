package main

import (
	laravel "go.laravel.com"

	"blog/bootstrap"
)

func main() {
	laravel.Run(bootstrap.Options())
}
