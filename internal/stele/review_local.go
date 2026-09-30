//go:build localreview

package stele

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// ServeLocalReview runs the local review host for renderer development,
// serving a local renderer build directory instead of the embedded files,
// until ctx ends.
func ServeLocalReview(ctx context.Context, root, change, renderer string, output io.Writer) error {
	if change == "" || strings.ContainsAny(change, `/\\`) || change == "." || change == ".." {
		return fmt.Errorf("invalid change ID %q", change)
	}
	backend, err := newDiskMCPReviewBackend(root)
	if err != nil {
		return err
	}
	assets, err := filepath.EvalSymlinks(renderer)
	if err != nil {
		return fmt.Errorf("resolve renderer: %w", err)
	}
	host, err := startReviewHost(ctx, reviewHostConfig{
		backend: backend, scope: ReviewScope{Kind: "change", ID: change}, renderer: os.DirFS(assets),
	})
	if err != nil {
		return err
	}
	_, _ = fmt.Fprintln(output, host.pageURL(reviewPhasePlan))
	<-host.done
	return nil
}
