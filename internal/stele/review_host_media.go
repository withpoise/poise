package stele

import (
	"context"
	"errors"
	"path"
	"path/filepath"
	"strings"
)

var errReviewMediaNotFound = errors.New("no stored capture of this scope references that media")

// UIReview composes the UI review of a scope for a phase from stored state,
// without running the UI adapter.
//
// @implements req.reviewhost.1c321682351e
func (backend *diskMCPReviewBackend) UIReview(ctx context.Context, input mcpReviewInput) (UiReviewV1, error) {
	if err := backend.validateReview(ctx, input); err != nil {
		return UiReviewV1{}, err
	}
	scope, err := reviewVerificationScope(backend.root, backend.files, input.Scope)
	if err != nil {
		return UiReviewV1{}, err
	}
	report, model, err := loadUIContext(backend.root, scope)
	if err != nil {
		return UiReviewV1{}, err
	}
	if model == nil {
		return UiReviewV1{}, errNoUIPlan
	}
	return composeUIReview(report, model, scope, input.Phase, uiReviewSelection{}), nil
}

// ReviewMedia returns the media file with a digest, when a stored capture or
// preview of the scope references it and the file is safe to serve.
//
// @implements req.reviewhost.1c321682351e
func (backend *diskMCPReviewBackend) ReviewMedia(
	ctx context.Context, scope ReviewScope, digest string,
) (UiMediaRef, []byte, error) {
	review, err := backend.UIReview(ctx, mcpReviewInput{Phase: reviewPhaseImplementation, Scope: scope})
	if err != nil {
		return UiMediaRef{}, nil, err
	}
	for _, media := range reviewMediaRefs(review) {
		if media.Digest != digest {
			continue
		}
		if content, ok := readReviewMedia(backend.root, media); ok {
			return media, content, nil
		}
	}
	return UiMediaRef{}, nil, errReviewMediaNotFound
}

// reviewMediaRefs lists every media reference of a UI review's captures and
// preview captures.
func reviewMediaRefs(review UiReviewV1) []UiMediaRef {
	refs := make([]UiMediaRef, 0)
	add := func(captures []UiReviewCapture) {
		for _, capture := range captures {
			for _, media := range []*UiMediaRef{
				capture.Expected, capture.Actual, capture.Diff, capture.Recording, capture.Accessibility,
				capture.Interaction,
			} {
				if media != nil {
					refs = append(refs, *media)
				}
			}
		}
	}
	for _, scope := range review.UiScopes {
		for _, member := range scope.Members {
			add(member.Captures)
		}
		add(scope.PreviewCaptures)
	}
	return refs
}

// readReviewMedia reads a media reference only when it is a relative path
// under artifacts/ui/ that resolves there, even through symbolic links, has
// an allowed media type, fits its declared size, and matches its digest.
//
// @implements req.reviewhost.1c321682351e
func readReviewMedia(root string, media UiMediaRef) ([]byte, bool) {
	if strings.HasPrefix(media.Ref, "/") || !strings.HasPrefix(path.Clean(media.Ref), uiArtifactsDir+"/") ||
		!contains(uiAllowedMediaTypes, media.MediaType) {
		return nil, false
	}
	resolved, problem := containedPath(root, media.Ref)
	artifacts, err := filepath.EvalSymlinks(filepath.Join(root, filepath.FromSlash(uiArtifactsDir)))
	if problem != "" || err != nil || !pathWithin(artifacts, resolved) {
		return nil, false
	}
	content, problem, err := readContained(root, media.Ref, media.Bytes)
	if problem != "" || err != nil || uiContentDigest(content) != media.Digest {
		return nil, false
	}
	return content, true
}
