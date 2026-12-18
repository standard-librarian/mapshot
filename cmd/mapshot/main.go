package main

import (
	"os"

	"github.com/standard-librarian/mapshot/internal/cli"
)

func main() {
	os.Exit(cli.DefaultApp().Run(os.Args[1:]))
}
