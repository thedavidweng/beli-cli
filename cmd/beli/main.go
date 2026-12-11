package main

import (
	"os"

	"github.com/thedavidweng/beli-cli/internal/cli"
)

var version = "dev"

func main() {
	os.Exit(cli.Execute(version))
}
