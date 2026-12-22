package main

import (
	"errors"
	"flag"
	"fmt"
	"os"

	"navi/internal/cli"
)

func main() {
	err := cli.Run(os.Args[1:])
	switch {
	case err == nil:
	case errors.Is(err, flag.ErrHelp):
	default:
		fmt.Fprintln(os.Stderr, "navi:", err)
		os.Exit(1)
	}
}
