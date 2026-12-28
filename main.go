package main

import (
	"os"

	"github.com/SavNico/just/internal/cli"
)

func main() {
	os.Exit(cli.Run(os.Args[1:]))
}
