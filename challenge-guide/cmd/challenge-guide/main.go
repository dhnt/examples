package main

import (
	"os"

	challengeguide "github.com/qiangli/bashy/examples/challenge-guide"
)

func main() {
	os.Exit(challengeguide.Main(os.Args[1:], os.Stdout, os.Stderr))
}
