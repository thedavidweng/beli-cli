package main

import (
	"os"

	"github.com/thedavidweng/beli-cli/internal/cli"
	"github.com/thedavidweng/beli-cli/internal/version"
)

func main() {
	os.Exit(cli.Execute(version.Version))
}
