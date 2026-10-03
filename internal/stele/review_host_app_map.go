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
// of screens and components, the latest capture image of each screen, and
// the recordings of flows.
func appMapMediaRefs(appMap ProjectAppMapV1) []reviewMediaRef {
	refs := make([]reviewMediaRef, 0)
	thumbnail := func(media *AppMapMedia) {
		if media != nil {
			refs = append(refs, reviewMediaRef{kind: reviewMediaUI, media: media.UiMediaRef, thumbnail: true})
		}
	}
	for _, screen := range appMap.Screens {
		thumbnail(screen.Design.Thumbnail)
		if image := screen.Capture.Image; image != nil {
			kind := choose(image.Role == "expected", reviewMediaExpected, reviewMediaUI)
			refs = append(refs, reviewMediaRef{kind: kind, media: image.Media.UiMediaRef})
		}
	}
	for _, component := range appMap.Components {
		thumbnail(component.Design.Thumbnail)
	}
	for _, flow := range appMap.Flows {
		for _, recording := range flow.Recordings {
			if recording.Media != nil {
				refs = append(refs, reviewMediaRef{kind: reviewMediaUI, media: recording.Media.UiMediaRef})
			}
		}
	}
	return refs
}
