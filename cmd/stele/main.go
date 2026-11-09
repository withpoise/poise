package main

import (
	"os"

	"github.com/stele-build/stele/internal/stele"
)

func main() {
	os.Exit(stele.Run(os.Args[1:], os.Stdout, os.Stderr))
}
