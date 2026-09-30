package stele

import "context"

// Project returns the canonical JSON of a page of the project snapshot,
// the same bytes `stele project --json` writes.
//
// @implements req.reviewhost.91f8a20df2c9
func (backend *diskMCPReviewBackend) Project(ctx context.Context, request ProjectRequest) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	snapshot, err := ComposeProjectSnapshot(backend.root, request)
	if err != nil {
		return nil, err
	}
	return canonicalProjectJSON(snapshot)
}
