package stele

import (
	"context"
	"io/fs"
)

// makeFullReviewOpener returns the handler of `stele_open_full_review` for a
// renderer's files. Tests replace it.
var makeFullReviewOpener = func(parent context.Context, renderer fs.FS) fullReviewOpener {
	return func(ctx context.Context, backend mcpReviewBackend, input mcpOpenFullInput) (mcpOpenFullOutput, error) {
		return startEmbeddedFullReview(parent, ctx, backend, input, renderer)
	}
}

// startEmbeddedFullReview checks that the displayed snapshot is current and
// starts a local review host for its phase, scope, and selection, which
// lives as long as the MCP server. Its first load must show the same digest.
//
// @implements req.mcpreview.934577649ea6
func startEmbeddedFullReview(
	parent, requestCtx context.Context,
	backend mcpReviewBackend,
	input mcpOpenFullInput,
	renderer fs.FS,
) (mcpOpenFullOutput, error) {
	snapshot, err := currentFullReview(requestCtx, backend, input)
	if err != nil {
		return mcpOpenFullOutput{}, err
	}
	if err := parent.Err(); err != nil {
		return mcpOpenFullOutput{}, err
	}
	host, err := startReviewHost(parent, reviewHostConfig{
		backend: backend, scope: snapshot.Scope, selection: snapshot.Selection,
		renderer: fullReviewRenderer(renderer), initialDigest: snapshot.Digest,
	})
	if err != nil {
		return mcpOpenFullOutput{}, err
	}
	return mcpOpenFullOutput{
		URL:   host.pageURL(snapshot.Phase),
		Phase: snapshot.Phase, Scope: snapshot.Scope, Selection: snapshot.Selection,
		Revision: snapshot.Revision, Digest: snapshot.Digest,
	}, nil
}
