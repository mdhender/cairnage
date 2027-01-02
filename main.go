package main

import (
	laravel "go.laravel.com"

	"github.com/mdhender/cairnage/bootstrap"
)

func main() {
	laravel.Run(bootstrap.Options())
}
