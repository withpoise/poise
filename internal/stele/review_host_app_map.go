package stele

import (
	"context"
	"net/http"
	"path"
)

// appMapMediaScope is the scope the media routes accept for `?map`: the
// whole app map instead of one project scope.
var appMapMediaScope = ReviewScope{Kind: "map", ID: "map"}

// init registers the app map route on the workspace host.
func init() {
	workspaceHostRoutes["api/app-map"] = serveAppMap
}

// serveAppMap answers the canonical app map, the bytes `stele ui map --json`
// prints. It composes from saved state only and never accepts a request that
// changes state.
//
// @implements req.appmap.c0f34b7ddc2b
func serveAppMap(ctx hostRouteContext, response http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet && request.Method != http.MethodHead {
		writeArchiveError(response, http.StatusMethodNotAllowed, "bad_request", "Method not allowed.", nil)
		return
	}
	appMap, err := ctx.Backend.GetAppMap(request.Context())
	if err != nil {
		writeArchiveError(response, http.StatusBadRequest, "bad_request", err.Error(), nil)
		return
	}
	writeMachineResponse(response, appMap)
}

// appMapMedia finds the references the app map makes to a digest: design
// thumbnails, capture images, and recordings, served as the media of a
// project scope is. A digest the map does not reference is not found.
//
// @implements req.appmap.c0f34b7ddc2b
func (backend *diskMCPReviewBackend) appMapMedia(ctx context.Context, digest string) (reviewMediaMatch, error) {
	if err := ctx.Err(); err != nil {
		return reviewMediaMatch{}, err
	}
	loaded, err := loadAppMap(backend.root, backend.files)
	if err != nil {
		return reviewMediaMatch{}, err
	}
	match := reviewMediaMatch{root: backend.root, storage: loaded.base.storage}
	for _, scope := range loaded.scopes {
		for _, plan := range scope.model.plans {
			if plan.plan.Baselines == "committed" && plan.plan.BaselineDir != "" {
				match.baselines = append(match.baselines, path.Clean(plan.plan.BaselineDir))
			}
		}
	}
	for _, ref := range appMapMediaRefs(loaded.appMap) {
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

// appMapMediaRefs lists every media reference of an app map: the thumbnails
// of screens and components, the latest capture image of each screen, the
// captures of the record, the same for each target's side of a screen, the recordings of flows, and the designs and
// captures an overlay compares.
//
// @implements req.appmap.c432dbf1711a
func appMapMediaRefs(appMap ProjectAppMapV1) []reviewMediaRef {
	refs := make([]reviewMediaRef, 0)
	for _, screen := range appMap.Screens {
		refs = appendThumbnail(refs, screen.Design.Thumbnail)
		refs = appendCaptureImage(refs, &screen.Capture)
		for _, capture := range screen.RecordedCaptures {
			refs = appendImage(refs, capture.Image)
		}
		for _, side := range screen.Targets {
			refs = appendSideMedia(refs, side)
		}
	}
	for _, component := range appMap.Components {
		refs = appendThumbnail(refs, component.Design.Thumbnail)
	}
	for _, flow := range appMap.Flows {
		for _, recording := range flow.Recordings {
			if recording.Media != nil {
				refs = appendImage(refs, *recording.Media)
			}
		}
	}
	for _, overlay := range appMap.Overlays {
		for _, screen := range overlay.Screens {
			refs = appendOverlayScreenMedia(refs, screen)
		}
	}
	return refs
}

// appendSideMedia adds the design thumbnail, the capture image, and the
// recorded captures of one target's side of a screen.
func appendSideMedia(refs []reviewMediaRef, side AppMapScreenSide) []reviewMediaRef {
	if side.Design != nil {
		refs = appendThumbnail(refs, side.Design.Thumbnail)
	}
	refs = appendCaptureImage(refs, side.Capture)
	for _, capture := range side.RecordedCaptures {
		refs = appendImage(refs, capture.Image)
	}
	return refs
}

// appendOverlayScreenMedia adds the designs and captures an overlay screen
// compares.
func appendOverlayScreenMedia(refs []reviewMediaRef, screen AppMapOverlayScreen) []reviewMediaRef {
	refs = appendComparison(refs, screen.Design)
	for _, state := range screen.States {
		refs = appendComparison(refs, state.Design)
	}
	refs = appendCaptureImage(refs, screen.Capture)
	for _, capture := range screen.Captures {
		refs = appendImage(refs, capture.Image)
	}
	return refs
}

// appendThumbnail adds a design thumbnail reference.
func appendThumbnail(refs []reviewMediaRef, media *AppMapMedia) []reviewMediaRef {
	if media == nil {
		return refs
	}
	return append(refs, reviewMediaRef{kind: reviewMediaUI, media: media.UiMediaRef, thumbnail: true})
}

// appendImage adds a capture image or recording reference.
func appendImage(refs []reviewMediaRef, media AppMapMedia) []reviewMediaRef {
	return append(refs, reviewMediaRef{kind: reviewMediaUI, media: media.UiMediaRef})
}

// appendCaptureImage adds the image a capture summary names.
func appendCaptureImage(refs []reviewMediaRef, capture *AppMapCapture) []reviewMediaRef {
	if capture == nil || capture.Image == nil {
		return refs
	}
	kind := choose(capture.Image.Role == "expected", reviewMediaExpected, reviewMediaUI)
	return append(refs, reviewMediaRef{kind: kind, media: capture.Image.Media.UiMediaRef})
}

// appendComparison adds the thumbnails of both sides of a design comparison.
func appendComparison(refs []reviewMediaRef, design AppMapDesignComparison) []reviewMediaRef {
	for _, side := range []*AppMapDesignSide{design.Base, design.Proposed} {
		if side != nil {
			refs = appendThumbnail(refs, side.Thumbnail)
		}
	}
	return refs
}
