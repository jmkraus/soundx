package main

import (
	"errors"
	"flag"
	"fmt"
	"os"

	"soundx/internal/cli"
)

func main() {
	if err := cli.Run(os.Args[1:], os.Stdout, os.Stderr); err != nil && !errors.Is(err, flag.ErrHelp) {
		fmt.Fprintln(os.Stderr, "soundx:", err)
		os.Exit(1)
	}
}
