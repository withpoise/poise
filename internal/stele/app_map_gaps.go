package stele

import (
	"fmt"
	"slices"
	"sort"
)

// firstLink is the first linked requirement or scenario, or nil.
func firstLink(behavior []AppMapBehavior) *AppMapBehavior {
	if len(behavior) == 0 {
		return nil
	}
	first := behavior[0]
	return &first
}

// scopeGaps lists one UI scope's gaps: no inventory, a design that is
// missing for a member and variant, and a required capture of an approved
// scope that is not run or unavailable. They are information only.
//
// @implements req.appmap.49d74d102032
func scopeGaps(project *appMapScope, state *uiScopeState, coverage UiDesignCoverage,
	behavior []AppMapBehavior, area string,
) []AppMapGap {
	gaps := make([]AppMapGap, 0)
	scope, link := project.ref, firstLink(behavior)
	add := func(kind, target, reason string) {
		gaps = append(gaps, AppMapGap{
			Kind: kind, Scope: &scope, Target: target, Link: link, Reason: reason,
			area: area, ForTarget: state.scope.Target,
		})
	}
	if state.current == nil {
		add(gapInventoryMissing, state.scope.ID,
			fmt.Sprintf("UI scope %s has no current inventory; run stele ui discover", state.scope.ID))
	}
	for _, row := range coverage.Rows {
		for _, cell := range row.Cells {
			if cell.State == coverageMissingRequired || cell.State == coverageMissingOptional {
				add(gapDesignMissing, state.scope.ID+"."+row.Key+"."+cell.Variant,
					fmt.Sprintf("member %s has no design for variant %s (%s)", row.Key, cell.Variant,
						cell.State[len("missing-"):]))
			}
		}
	}
	if state.approval != "approved" {
		return gaps
	}
	for _, capture := range state.captures {
		if capture.state == "not-run" || capture.state == "unavailable" {
			reason := fmt.Sprintf("the required %s capture of member %s in variant %s is %s", capture.capture.Kind,
				capture.capture.Member, capture.capture.Variant, capture.state)
			if detail := captureReason(capture); detail != "" {
				reason += ": " + detail
			}
			add(gapCaptureMissing, capture.capture.ID, reason)
		}
	}
	return gaps
}

// appendUnspecified lists the catalog screens that no screen of the map
// matches, by key or by exact design locator and selector, as screens with
// the status unspecified.
//
// @implements req.appmap.49d74d102032
func appendUnspecified(catalog *UiDesignCatalogV1, collected *appMapCollected, screens []AppMapScreen,
) []AppMapScreen {
	known := make(map[string]bool, len(screens))
	for _, screen := range screens {
		known[screen.Key] = true
	}
	unspecified := make([]AppMapScreen, 0)
	for _, entry := range catalog.Screens {
		if !known[entry.Key] && !collected.designRefs[appMapDesignName(entry.Design.Locator, entry.Design.Selector)] {
			unspecified = append(unspecified, catalogScreen(entry))
		}
	}
	return unspecified
}

// gaps lists every gap of the map in canonical order: the gaps of each UI
// scope, an unspecified-screen gap for each designed screen no scope
// presents, the static routes no recorded screen names, the specified screens
// the current record lacks, and for an app that has targets the same per
// target and the gaps of the targets. Gaps are information only.
//
// @implements req.appmap.49d74d102032
func (composer *appMapComposer) gaps() []AppMapGap {
	gaps := slices.Clone(composer.collected.gaps)
	for index := range gaps {
		if app := appOfArea(composer.apps, gaps[index].area); app != nil {
			gaps[index].App = app.id
			if !composer.hasTarget(app.id, gaps[index].ForTarget) {
				gaps[index].ForTarget = ""
			}
		} else {
			gaps[index].ForTarget = ""
		}
	}
	for _, screen := range composer.screens {
		switch {
		case screen.Status == appMapUnspecified:
			gaps = append(gaps, AppMapGap{
				Kind: gapUnspecifiedScreen, Target: screen.Key,
				Reason: fmt.Sprintf("the design catalog lists screen %s, which no UI scope presents", screen.Key),
			})
		case composer.targeted(screen.App):
			gaps = append(gaps, composer.screenTargetGaps(screen)...)
		case composer.current != nil && screen.Status == appMapSpecified && !screen.Recorded:
			gaps = append(gaps, AppMapGap{
				Kind: gapUnrecordedScreen, App: screen.App, Target: screen.Key, Link: firstLink(screen.Behavior),
				Reason: fmt.Sprintf("the current record has no screen %s, which the specifications present",
					screen.Key),
			})
		}
	}
	gaps = append(gaps, composer.routeGaps()...)
	gaps = append(gaps, composer.targetGaps()...)
	sortGaps(gaps, composer.targetRank)
	return gaps
}

// hasTarget tells whether an app has a target.
func (composer *appMapComposer) hasTarget(app, target string) bool {
	return slices.Contains(composer.appTargets[app], target)
}

// routeGaps lists the static routes no recorded screen names: the routes of
// the project against the current record, and the routes of each target
// against the record of the target.
func (composer *appMapComposer) routeGaps() []AppMapGap {
	gaps := make([]AppMapGap, 0)
	list := func(routes *appMapRoutes, record *appMapRecord, target string) {
		recorded := make(map[string]bool)
		if record != nil {
			for _, screen := range record.screens {
				recorded[screen.Route] = true
			}
		}
		if routes == nil {
			return
		}
		for _, route := range routes.Routes {
			if !recorded[route.Route] {
				gaps = append(gaps, AppMapGap{
					Kind: gapUnrecordedRoute, Target: route.Route, ForTarget: target,
					Reason: fmt.Sprintf("the code declares the route %s in %s, which no recorded screen%s names",
						route.Route, route.Source.Path, choose(target == "", "", " of the target "+target)),
				})
			}
		}
	}
	list(composer.input.routes, composer.current, "")
	for _, target := range composer.targetOrder {
		list(composer.input.targetRoutes[target], composer.records[target], target)
	}
	return gaps
}

// screenTargetGaps lists the gaps of a screen of an app that has targets: for
// every target whose record exists, a screen the current specifications place
// on the target and the record lacks, and a screen the record has that no
// occurrence places on the target. A screen narrowed to other targets is no
// gap.
//
// @implements req.appmap.fc4c96227518
func (composer *appMapComposer) screenTargetGaps(screen AppMapScreen) []AppMapGap {
	gaps := make([]AppMapGap, 0)
	for _, target := range composer.appTargets[screen.App] {
		if composer.records[target] == nil {
			continue
		}
		var side *AppMapScreenSide
		for index := range screen.Targets {
			if screen.Targets[index].Target == target {
				side = &screen.Targets[index]
			}
		}
		switch {
		case side != nil && side.Recorded && !side.Specified:
			gaps = append(gaps, AppMapGap{
				Kind: gapRecordedNotSpecified, App: screen.App, Target: screen.Key, ForTarget: target,
				Link: firstLink(screen.Behavior),
				Reason: fmt.Sprintf("the record of the target %s has screen %s, which no UI scope places on it",
					target, screen.Key),
			})
		case side != nil && !side.Recorded && screen.Status == appMapSpecified && composer.specifiedFor(screen.Key,
			target):
			gaps = append(gaps, AppMapGap{
				Kind: gapUnrecordedScreen, App: screen.App, Target: screen.Key, ForTarget: target,
				Link: firstLink(screen.Behavior),
				Reason: fmt.Sprintf("the record of the target %s has no screen %s, which the specifications "+
					"present for it", target, screen.Key),
			})
		}
	}
	return gaps
}

// specifiedFor tells whether a UI scope of the current specifications places a
// screen on a target.
func (composer *appMapComposer) specifiedFor(key, target string) bool {
	return slices.ContainsFunc(presented(composer.collected.byKey[key]), func(occurrence *appMapOccurrence) bool {
		return occurrence.project.ref.Kind == "specs" && occurrence.forTarget(target)
	})
}

// targetGaps lists the gaps of the targets of every app: a target no record
// exists for, and a journey specified for a target whose record exists that
// the record has no flow for.
//
// @implements req.appmap.fc4c96227518
func (composer *appMapComposer) targetGaps() []AppMapGap {
	gaps := make([]AppMapGap, 0)
	for _, app := range composer.apps {
		for _, target := range app.targetNames() {
			if state := composer.input.targetRecords[target].state; state != recordRecorded && state != recordInvalid {
				gaps = append(gaps, AppMapGap{
					Kind: gapUnrecordedTarget, App: app.id, Target: target, ForTarget: target,
					Reason: fmt.Sprintf("the specifications cover the target %s of app %s, and no record of it exists",
						target, app.id),
				})
			}
		}
	}
	for _, flow := range composer.flows {
		if flow.Origin != flowOriginScope || flow.Scope != appMapSpecsScope || flow.Target == "" ||
			len(flow.Behavior) == 0 || composer.records[flow.Target] == nil || composer.recordsJourney(flow) {
			continue
		}
		scope := flow.Scope
		gaps = append(gaps, AppMapGap{
			Kind: gapUnrecordedJourney, Scope: &scope, App: flow.App, Target: flow.ID, ForTarget: flow.Target,
			Link: firstLink(flow.Behavior),
			Reason: fmt.Sprintf("the record of the target %s has no flow for the journey %q", flow.Target,
				flow.Title),
		})
	}
	return gaps
}

// recordsJourney tells whether the record of the flow's target has a flow of
// the journey: a recorded flow that links the journey's first requirement or
// scenario.
func (composer *appMapComposer) recordsJourney(flow AppMapFlow) bool {
	return slices.ContainsFunc(composer.flows, func(other AppMapFlow) bool {
		return other.Origin == flowOriginRecord && other.Scope == flow.Scope && other.App == flow.App &&
			other.Target == flow.Target && slices.ContainsFunc(other.Behavior, func(behavior AppMapBehavior) bool {
			return behavior.ID == flow.Behavior[0].ID
		})
	})
}

// catalogScreen is a catalog entry as an unspecified screen: without an area
// or behavior, with its catalog group, design reference, thumbnail, and
// element counts. Its design is the catalog's reference, so its presence is
// design-only.
func catalogScreen(entry UiCatalogScreen) AppMapScreen {
	screen := AppMapScreen{
		Key: entry.Key, Title: entry.Title, Group: entry.Group, Status: appMapUnspecified,
		Behavior: []AppMapBehavior{}, Occurrences: []AppMapOccurrence{}, Changes: []AppMapTouchingChange{},
		Variants: []AppMapVariant{}, Capture: AppMapCapture{State: "none"},
		Design: AppMapDesign{
			Cells: UiCoverageCounts{Present: 1},
			Reference: &AppMapDesignRef{
				Locator: entry.Design.Locator, Selector: entry.Design.Selector,
				Digest: entry.Design.Digest,
			},
		},
	}
	if entry.Thumbnail != nil {
		screen.Design.Thumbnail = &AppMapMedia{UiMediaRef: *entry.Thumbnail}
	}
	screen.Presence = screenPresence(screen.Design, screen.Capture)
	if len(entry.Elements) > 0 {
		screen.Elements = elementsOf(entry.Elements)
	}
	return screen
}

// sortGaps orders gaps by kind, then project scope, then target, then reason,
// then the target a gap of an app that has targets concerns, in the order of
// the app's targets.
//
// @implements req.appmap.49d74d102032
// @implements req.appmap.fc4c96227518
func sortGaps(gaps []AppMapGap, targetRank func(app, target string) int) {
	rank := func(gap AppMapGap) (int, string) {
		scope := ""
		if gap.Scope != nil {
			scope = scopeRank(*gap.Scope)
		}
		return slices.Index(appMapGapKinds, gap.Kind), scope
	}
	sort.SliceStable(gaps, func(i, j int) bool {
		leftKind, leftScope := rank(gaps[i])
		rightKind, rightScope := rank(gaps[j])
		switch {
		case leftKind != rightKind:
			return leftKind < rightKind
		case leftScope != rightScope:
			return leftScope < rightScope
		case gaps[i].Target != gaps[j].Target:
			return gaps[i].Target < gaps[j].Target
		case gaps[i].Reason != gaps[j].Reason:
			return gaps[i].Reason < gaps[j].Reason
		}
		return targetRank(gaps[i].App, gaps[i].ForTarget) < targetRank(gaps[j].App, gaps[j].ForTarget)
	})
}
