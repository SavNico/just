package cli

import (
	"fmt"
	"os"

	"github.com/SavNico/just/internal/update"
)

var selfUpdate = update.Run

func runUpdate(args []string) int {
	if len(args) != 1 {
		fmt.Fprintln(os.Stderr, "Usage: just", args[0])
		return 1
	}
	install := args[0] == "--update"
	tag, err := selfUpdate(version, install)
	if err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err)
		return 1
	}
	switch {
	case tag == "":
		fmt.Printf("just %s is up to date.\n", version)
	case install:
		fmt.Printf("Updated just from %s to %s.\n", version, tag)
	default:
		fmt.Printf("Update available: %s -> %s. Run just --update to install.\n", version, tag)
	}
	return 0
}
