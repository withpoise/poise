package stele

import (
	"context"
	"errors"
	"testing"
)

type failingOpenBackend struct{ mcpReviewBackend }

func (failingOpenBackend) GetReview(context.Context, mcpReviewInput) (ReviewSnapshotV1, error) {
	return ReviewSnapshotV1{}, errors.New("snapshot unavailable")
}

// @verifies scn.mcpreview.86bfd0f14cdb.unit
func TestCurrentFullReviewRequiresDisplayedDigest(t *testing.T) {
	snapshot := fakeSnapshot()
	backend := &fakeMCPBackend{snapshot: snapshot}
	input := mcpOpenFullInput{Phase: snapshot.Phase, Scope: snapshot.Scope, Digest: snapshot.Digest}
	current, err := currentFullReview(context.Background(), backend, input)
	if err != nil || current.Digest != snapshot.Digest {
		t.Fatalf("current review = %#v, %v", current, err)
	}
	input.Digest = "sha256:stale"
	_, err = currentFullReview(context.Background(), backend, input)
	var conflict *ReviewConflict
	if !errors.As(err, &conflict) || conflict.CurrentDigest != snapshot.Digest {
		t.Fatalf("stale request = %v", err)
	}
	input.Digest = ""
	if _, err := currentFullReview(context.Background(), backend, input); err == nil {
		t.Fatal("empty digest was accepted")
	}
	input.Digest = snapshot.Digest
	if _, err := currentFullReview(context.Background(), failingOpenBackend{}, input); err == nil {
		t.Fatal("backend failure was hidden")
	}
}
