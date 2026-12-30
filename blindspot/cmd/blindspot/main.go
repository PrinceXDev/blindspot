package main

import (
	"os"

	"github.com/PrinceXDev/blindspot/internal/cli"
)

func main() {
	os.Exit(cli.Run(os.DirFS("."), os.Args[1:], os.Stdout, os.Stderr))
}
