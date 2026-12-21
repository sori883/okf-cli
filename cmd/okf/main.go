// Command okf reads, checks, and writes Open Knowledge Format v0.3 bundles.
package main

import (
	"fmt"
	"os"
	"time"

	"github.com/sori883/okf-cli/internal/cli"
)

// version is set with -ldflags "-X main.version=...".
var version = "dev"

func main() {
	dir, err := os.Getwd()
	if err != nil {
		fmt.Fprintf(os.Stderr, "okf: %v\n", err)
		os.Exit(2)
	}
	os.Exit(cli.Run(os.Args[1:], cli.Env{
		Dir:     dir,
		Now:     time.Now(),
		Version: version,
		Stdout:  os.Stdout,
		Stderr:  os.Stderr,
	}))
}
