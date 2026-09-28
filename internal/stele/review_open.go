package stele

import (
	"context"
	"errors"
	"io/fs"
)

type mcpOpenFullInput struct {
	Phase     string          `json:"phase"`
	Scope     ReviewScope     `json:"scope"`
	Selection ReviewSelection `json:"selection"`
	Digest    string          `json:"digest"`
}

type mcpOpenFullOutput struct {
	URL       string          `json:"url"`
	Phase     string          `json:"phase"`
	Scope     ReviewScope     `json:"scope"`
	Selection ReviewSelection `json:"selection"`
	Revision  string          `json:"revision"`
	Digest    string          `json:"digest"`
}

type fullReviewOpener func(context.Context, mcpReviewBackend, mcpOpenFullInput) (mcpOpenFullOutput, error)

var makeFullReviewOpener func(context.Context, fs.FS) fullReviewOpener

// @implements req.mcpreview.934577649ea6
func currentFullReview(
	ctx context.Context,
	backend mcpReviewBackend,
	input mcpOpenFullInput,
) (ReviewSnapshotV1, error) {
	if input.Digest == "" {
		return ReviewSnapshotV1{}, errors.New("opening full review needs the displayed digest")
	}
	snapshot, err := backend.GetReview(ctx, mcpReviewInput{
		Phase: input.Phase, Scope: input.Scope, Selection: input.Selection,
	})
	if err != nil {
		return ReviewSnapshotV1{}, err
	}
	if snapshot.Digest != input.Digest {
		return ReviewSnapshotV1{}, &ReviewConflict{CurrentDigest: snapshot.Digest}
	}
	return snapshot, nil
}
