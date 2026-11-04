package stele

import (
	"context"
	"errors"
	"fmt"
	"path"
	"path/filepath"
	"strings"
)

var errReviewMediaNotFound = errors.New("no stored record of this scope references that media")

// UIReview composes the UI review of a scope for a phase from stored state,
// without running the UI adapter.
//
// @implements req.designcoverage.ead23c685814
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
	for _, item := range model.diagnostics {
		if item.Code == "UI_PLAN_INVALID" || item.Code == "UI_PLAN_UNSUPPORTED" {
			return UiReviewV1{}, fmt.Errorf("fix the UI plan before reviewing visual changes: %s", item.Message)
		}
	}
	return composeUIReview(report, model, scope, input.Phase, uiReviewSelection{}), nil
}

// The kinds of media a review host serves.
const (
	reviewMediaUI         = "ui"
	reviewMediaExpected   = "expected"
	reviewMediaDesign     = "design"
	reviewMediaAttachment = "attachment"
)

// reviewInlineAttachmentTypes are the attachment types the host shows
// inline; any other attachment is only offered as a download.
var reviewInlineAttachmentTypes = []string{
	"image/png", "image/jpeg", "image/webp", "video/mp4", "video/webm", "application/json",
}

// reviewMediaRef is one reference of a scope to a media file: its kind, the
// file it names, its digest, its declared type, and its size bound.
type reviewMediaRef struct {
	kind  string
	media UiMediaRef
	// thumbnail marks a design coverage thumbnail among the UI media.
	thumbnail bool
}

// reviewMediaMatch is what the host knows about a requested digest: the
// references that name it, the verified local content of the first one
// that qualifies, the committed baseline directories, and the storage
// configuration of the project.
type reviewMediaMatch struct {
	refs      []reviewMediaRef
	served    reviewMediaRef
	local     []byte
	root      string
	baselines []string
	storage   *ArtifactStorageConfig
}

// readLocal reads the local file of the first reference that qualifies, and
// serves that reference. It leaves local nil when none qualifies.
func (match *reviewMediaMatch) readLocal() {
	for _, ref := range match.refs {
		if content, ok := readReviewMediaRef(match.root, ref, match.baselines); ok {
			match.served, match.local = ref, content
			return
		}
	}
}

// ReviewMedia finds the references a scope makes to a digest, served
// through the first one, with what the host needs to read their local
// files and to fetch the object from storage. It reads no media file; the
// match's readLocal does.
//
// @implements req.reviewhost.1c321682351e
func (backend *diskMCPReviewBackend) ReviewMedia(
	ctx context.Context, scope ReviewScope, digest string,
) (reviewMediaMatch, error) {
	if scope == appMapMediaScope {
		return backend.appMapMedia(ctx, digest)
	}
	input := mcpReviewInput{Phase: reviewPhaseImplementation, Scope: scope}
	snapshot, err := backend.GetReview(ctx, input)
	if err != nil {
		return reviewMediaMatch{}, err
	}
	// The snapshot was just composed from the same configuration.
	verification, _ := reviewVerificationScope(backend.root, backend.files, scope)
	match := reviewMediaMatch{root: backend.root, storage: verification.storage}
	refs := reviewAttachmentRefs(snapshot)
	// A scope whose UI verification cannot be loaded presents no UI media.
	if report, model, err := loadUIContext(backend.root, verification); err == nil && model != nil {
		review := composeUIReview(report, model, verification, reviewPhaseImplementation, uiReviewSelection{})
		refs = append(refs, reviewUIMediaRefs(review, model.config.limits().ImageBytes)...)
		for _, plan := range model.plans {
			if plan.plan.Baselines == "committed" && plan.plan.BaselineDir != "" {
				match.baselines = append(match.baselines, path.Clean(plan.plan.BaselineDir))
			}
		}
	}
	for _, ref := range refs {
		if ref.media.Digest == digest {
			match.refs = append(match.refs, ref)
		}
	}
	if len(match.refs) == 0 {
		return reviewMediaMatch{}, errReviewMediaNotFound
	}
	match.served = match.refs[0]
	return match, nil
}

// reviewMediaRefs lists every media reference of a UI review's captures and
// preview captures.
func reviewMediaRefs(review UiReviewV1) []UiMediaRef {
	refs := make([]UiMediaRef, 0)
	for _, ref := range reviewUIMediaRefs(review, 0) {
		if ref.kind == reviewMediaExpected || (ref.kind == reviewMediaUI && !ref.thumbnail) {
			refs = append(refs, ref.media)
		}
	}
	return refs
}

// reviewUIMediaRefs lists the capture and preview media, the design
// coverage thumbnails, and the design files of provider file that a UI
// review presents. A design file is bounded by the image limit.
func reviewUIMediaRefs(review UiReviewV1, imageLimit int64) []reviewMediaRef {
	refs := make([]reviewMediaRef, 0)
	for _, scope := range review.UiScopes {
		for _, member := range scope.Members {
			refs = append(refs, captureMediaRefs(member.Captures)...)
		}
		refs = append(refs, captureMediaRefs(scope.PreviewCaptures)...)
		refs = append(refs, designMediaRefs(scope, imageLimit)...)
	}
	return refs
}

// captureMediaRefs lists the media of captures, the expected images apart.
func captureMediaRefs(captures []UiReviewCapture) []reviewMediaRef {
	refs := make([]reviewMediaRef, 0)
	for _, capture := range captures {
		if capture.Expected != nil {
			refs = append(refs, reviewMediaRef{kind: reviewMediaExpected, media: *capture.Expected})
		}
		for _, media := range []*UiMediaRef{
			capture.Actual, capture.Diff, capture.Recording, capture.Accessibility, capture.Interaction,
		} {
			if media != nil {
				refs = append(refs, reviewMediaRef{kind: reviewMediaUI, media: *media})
			}
		}
	}
	return refs
}

// designMediaRefs lists a scope's design coverage thumbnails and, for a
// scope of provider file, its design files.
func designMediaRefs(scope UiReviewScope, imageLimit int64) []reviewMediaRef {
	file := scope.Design.Provider == uiFileProvider
	designs := make([]UiCoverageDesign, 0)
	if file {
		designs = append(designs, UiCoverageDesign{Locator: scope.Design.Locator, Digest: scope.Design.Digest})
	}
	var rows []UiCoverageRow
	if scope.DesignCoverage != nil {
		rows = scope.DesignCoverage.Rows
	}
	for _, row := range rows {
		for _, cell := range row.Cells {
			if cell.Design != nil {
				designs = append(designs, *cell.Design)
			}
		}
	}
	refs := make([]reviewMediaRef, 0)
	for _, design := range designs {
		if design.Thumbnail != nil {
			refs = append(refs, reviewMediaRef{kind: reviewMediaUI, media: *design.Thumbnail, thumbnail: true})
		}
		if file {
			refs = append(refs, reviewMediaRef{kind: reviewMediaDesign, media: UiMediaRef{
				Ref: design.Locator, Digest: design.Digest, Bytes: imageLimit,
			}})
		}
	}
	return refs
}

// reviewAttachmentRefs lists the digested attachments of the stored
// executions an implementation snapshot shows.
func reviewAttachmentRefs(snapshot ReviewSnapshotV1) []reviewMediaRef {
	refs := make([]reviewMediaRef, 0)
	for _, specification := range snapshot.Implementation.Specifications {
		for _, requirement := range specification.Requirements {
			for _, scenario := range requirement.Scenarios {
				for _, evidence := range scenario.Evidence {
					for _, test := range evidence.Tests {
						refs = append(refs, sourceAttachmentRefs(test.Run)...)
					}
				}
			}
		}
	}
	return refs
}

// sourceAttachmentRefs lists the digested attachments of one test's stored
// run.
func sourceAttachmentRefs(run *ReviewSourceRun) []reviewMediaRef {
	refs := make([]reviewMediaRef, 0)
	var attachments []ReviewAttachment
	if run != nil {
		attachments = run.Attachments
	}
	for _, attachment := range attachments {
		if attachment.Digest != "" {
			refs = append(refs, reviewMediaRef{kind: reviewMediaAttachment, media: UiMediaRef{
				Ref: attachment.Path, Digest: attachment.Digest, MediaType: attachment.ContentType,
				Bytes: attachment.Bytes,
			}})
		}
	}
	return refs
}

// readReviewMedia reads a UI media reference only when it is a relative
// path under artifacts/ui/ that resolves there, even through symbolic
// links, has an allowed media type, fits its declared size, and matches its
// digest.
//
// @implements req.reviewhost.1c321682351e
func readReviewMedia(root string, media UiMediaRef) ([]byte, bool) {
	return readReviewMediaRef(root, reviewMediaRef{kind: reviewMediaUI, media: media}, nil)
}

// readReviewMediaRef reads the file a reference names when it qualifies:
// contained in the project, inside artifacts/ui/ for UI media or, for a
// committed expected image, inside a baseline directory, within its size
// bound, matching its digest, and with a type the host serves.
//
// @implements req.reviewhost.1c321682351e
func readReviewMediaRef(root string, ref reviewMediaRef, baselines []string) ([]byte, bool) {
	if !reviewMediaPlaced(root, ref, baselines) {
		return nil, false
	}
	content, problem, err := readContained(root, ref.media.Ref, ref.media.Bytes)
	if problem != "" || err != nil || uiContentDigest(content) != ref.media.Digest {
		return nil, false
	}
	if _, _, served := reviewMediaType(ref, content); !served {
		return nil, false
	}
	return content, true
}

// reviewMediaPlaced tells whether a reference names a file where its kind
// may lie: any file of the project for a design or an attachment, and for
// UI media only inside artifacts/ui/ or, for an expected image, a committed
// baseline directory, even through symbolic links.
func reviewMediaPlaced(root string, ref reviewMediaRef, baselines []string) bool {
	resolved, problem := containedPath(root, ref.media.Ref)
	if problem != "" {
		return false
	}
	directories := []string{uiArtifactsDir}
	switch ref.kind {
	case reviewMediaExpected:
		directories = append(directories, baselines...)
	case reviewMediaDesign, reviewMediaAttachment:
		return true
	}
	cleaned := path.Clean(ref.media.Ref)
	for _, directory := range directories {
		within, err := evalSymlinks(filepath.Join(root, filepath.FromSlash(directory)))
		if strings.HasPrefix(cleaned, directory+"/") && err == nil && pathWithin(within, resolved) {
			return true
		}
	}
	return false
}

// reviewMediaType is the type the host serves a file of a reference with,
// whether it is offered only as a download, and whether the host serves it
// at all. A design file is served only as the image its leading bytes show.
//
// @implements req.reviewhost.1c321682351e
func reviewMediaType(ref reviewMediaRef, head []byte) (string, bool, bool) {
	switch ref.kind {
	case reviewMediaDesign:
		mediaType := designImageType(head)
		return mediaType, false, mediaType != ""
	case reviewMediaAttachment:
		if contains(reviewInlineAttachmentTypes, ref.media.MediaType) {
			return ref.media.MediaType, false, true
		}
		return "application/octet-stream", true, true
	default:
		return ref.media.MediaType, false, contains(uiAllowedMediaTypes, ref.media.MediaType)
	}
}
