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
	behavior []AppMapBehavior,
) []AppMapGap {
	gaps := make([]AppMapGap, 0)
	scope, link := project.ref, firstLink(behavior)
	add := func(kind, target, reason string) {
		gaps = append(gaps, AppMapGap{Kind: kind, Scope: &scope, Target: target, Link: link, Reason: reason})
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
// the status unspecified and as gaps. It returns the new screens and the
// gaps with the new ones added.
//
// @implements req.appmap.49d74d102032
func appendUnspecified(catalog *UiDesignCatalogV1, collected *appMapCollected, screens []AppMapScreen,
	gaps []AppMapGap,
) ([]AppMapScreen, []AppMapGap) {
	known := make(map[string]bool, len(screens))
	for _, screen := range screens {
		known[screen.Key] = true
	}
	unspecified := make([]AppMapScreen, 0)
	for _, entry := range catalog.Screens {
		if known[entry.Key] || collected.designRefs[appMapDesignName(entry.Design.Locator, entry.Design.Selector)] {
			continue
		}
		unspecified = append(unspecified, catalogScreen(entry))
		gaps = append(gaps, AppMapGap{
			Kind: gapUnspecifiedScreen, Target: entry.Key,
			Reason: fmt.Sprintf("the design catalog lists screen %s, which no UI scope presents", entry.Key),
		})
	}
	return unspecified, gaps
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

// sortGaps orders gaps by kind, then project scope, then target, then
// reason.
//
// @implements req.appmap.49d74d102032
func sortGaps(gaps []AppMapGap) {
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
		}
		return gaps[i].Reason < gaps[j].Reason
	})
}
