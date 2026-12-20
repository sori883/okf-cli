// Command okf reads, checks, and writes Open Knowledge Format v0.3 bundles.
package main

import (
	"fmt"
	"os"
	"runtime/debug"
	"time"

	"github.com/sori883/okf-cli/internal/cli"
)

// version is set with -ldflags "-X main.version=..." by GoReleaser.
var version string

func main() {
	dir, err := os.Getwd()
	if err != nil {
		fmt.Fprintf(os.Stderr, "okf: %v\n", err)
		os.Exit(2)
	}
	os.Exit(cli.Run(os.Args[1:], cli.Env{
		Dir:     dir,
		Now:     time.Now(),
		Version: buildVersion(),
		Stdout:  os.Stdout,
		Stderr:  os.Stderr,
	}))
}

// buildVersion is the ldflags version, else the module version that go install records
// (v0.1.0 for go install .../cmd/okf@v0.1.0), else "dev".
func buildVersion() string {
	if version != "" {
		return version
	}
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return info.Main.Version
	}

	return "dev"
}
