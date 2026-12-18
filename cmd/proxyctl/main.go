package main

import (
	"os"

	"github.com/Yang1999222/proxyctl/internal/cli"
)

func main() {
	os.Exit(cli.Run(os.Args[1:]))
}
