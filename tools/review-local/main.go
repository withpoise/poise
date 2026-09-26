//go:build localreview

package main

import (
	"context"
	"flag"
	"fmt"
	"os"

	"github.com/jensvansteen/stele/internal/stele"
)

func main() {
	var root, change, renderer string
	flag.StringVar(&root, "root", "", "project root")
	flag.StringVar(&change, "change", "", "change ID")
	flag.StringVar(&renderer, "renderer", "", "local stele-ui dist/full directory")
	flag.Parse()
	if root == "" || change == "" || renderer == "" || flag.NArg() != 0 {
		_, _ = fmt.Fprintln(os.Stderr, "usage: go run ./tools/review-local --root PATH --change ID --renderer DIR")
		os.Exit(2)
	}
	if err := stele.ServeLocalReview(context.Background(), root, change, renderer, os.Stdout); err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
