package stele

import (
	"fmt"
	"regexp"
	"sort"
)

// uiAnchorPattern finds the UI anchor families: @presents and @captures on
// any identity, and @implements or @verifies on a UI identity, so a mix of
// families is reported instead of ignored. The behavioral pattern is not
// changed by it.
var uiAnchorPattern = regexp.MustCompile(
	`@(presents|captures)\s+((?:ui|req|scn)\.[a-z0-9]+\.[a-f0-9]{12})\b` +
		`|@(implements|verifies)\s+(ui\.[a-z0-9]+\.[a-f0-9]{12})\b`,
)

// uiAnchors are the @presents and @captures anchors and the behavioral
// anchors that name UI identities.
var uiAnchors = anchorGrammar{
	pattern: uiAnchorPattern,
	build: func(match []string) Anchor {
		if match[1] != "" {
			return Anchor{Annotation: match[1], ID: match[2]}
		}
		return Anchor{Annotation: match[3], ID: match[4]}
	},
}

// scanUIAnchors finds the UI anchor families in the files the behavioral
// scanner reads, with the same comment forms and declaration binding.
//
// @implements req.uiverification.8336345897c2
func scanUIAnchors(repo repoFiles, root string) ([]Anchor, error) {
	anchors := make([]Anchor, 0)
	for _, file := range discoverAnchorFiles(repo, root) {
		found, err := scanAnchorFileWith(repo, root, file, uiAnchors)
		if err != nil {
			return nil, err
		}
		anchors = append(anchors, found...)
	}
	sort.Slice(anchors, func(i, j int) bool { return anchorSortKey(anchors[i]) < anchorSortKey(anchors[j]) })
	return anchors, nil
}

// uiAnchorInput is what UI anchor checks need: the scope's UI scopes, the
// UI identities any plan declares, the behavior the scope and the project
// declare, the targets, and the stage.
type uiAnchorInput struct {
	mode     string
	anchors  []Anchor
	scopes   map[string]*uiScopeState
	declared map[string]bool
	known    map[string]bool
	behavior map[string]bool
	targets  *projectTargets
}

// uiAnchorDiagnostics checks the UI anchor families. Both stages report a
// mix of families as ANCHOR_KIND. The implementation stage also reports
// anchors for unplanned scopes, unattached anchors, anchors outside their
// scope's target paths, and approved scopes without a surface or producer.
//
// @implements req.uiverification.8336345897c2
func uiAnchorDiagnostics(input uiAnchorInput) []Diagnostic {
	diagnostics := make([]Diagnostic, 0)
	for _, anchor := range input.anchors {
		diagnostics = append(diagnostics, uiAnchorFindings(input, anchor)...)
	}
	if input.mode != "implementation" {
		return diagnostics
	}
	for _, id := range sortedScopeIDs(input.scopes) {
		state := input.scopes[id]
		if state.scope.Approval == nil || !state.selected {
			continue
		}
		for _, family := range []struct{ annotation, code, noun string }{
			{"presents", "UI_SURFACE_MISSING", "implementation surface"},
			{"captures", "UI_CAPTURE_PRODUCER_MISSING", "capture producer"},
		} {
			if len(state.anchorsOf(family.annotation)) == 0 {
				diagnostics = append(diagnostics, diagnostic(family.code, "error",
					fmt.Sprintf("No @%s anchor marks the %s of %s.", family.annotation, family.noun, id),
					state.source, state.scope.extra.line, id))
			}
		}
	}
	return diagnostics
}

// uiAnchorFindings checks one UI anchor.
func uiAnchorFindings(input uiAnchorInput, anchor Anchor) []Diagnostic {
	report := func(code, message string) Diagnostic {
		return diagnostic(code, "error", message, anchor.Path, anchor.Line, anchor.ID)
	}
	state, planned := input.scopes[anchor.ID]
	uiIdentity := uiIdentityPattern.MatchString(anchor.ID)
	switch {
	case uiIdentity && !planned && input.declared[anchor.ID]:
		// The scope belongs to another change or to the current specifications.
		return nil
	case !uiIdentity && !input.known[anchor.ID] && input.behavior[anchor.ID]:
		return nil
	case anchor.Annotation == "implements" || anchor.Annotation == "verifies" || !uiIdentity:
		return []Diagnostic{report("ANCHOR_KIND", fmt.Sprintf("@%s cannot target %s; use @presents or @captures "+
			"for UI scopes and @implements or @verifies for behavior.", anchor.Annotation, anchor.ID))}
	case input.mode != "implementation":
		return nil
	case !planned:
		return []Diagnostic{report("ANCHOR_UI_UNPLANNED",
			fmt.Sprintf("@%s names %s, which the UI plan does not list.", anchor.Annotation, anchor.ID))}
	case !state.selected:
		return nil
	case anchor.Selector == nil:
		return []Diagnostic{report("ANCHOR_TARGET_MISSING",
			fmt.Sprintf("@%s %s is not attached to a nearby compatible declaration.", anchor.Annotation, anchor.ID))}
	}
	target := state.scope.Target
	if target == "" || !input.targets.configured(target) || input.targets.matches(target, anchor.Path) {
		return nil
	}
	outside := report("ANCHOR_TARGET_OUTSIDE_PATHS",
		fmt.Sprintf("@%s %s is for target %s, but %s is outside its paths (%s).", anchor.Annotation, anchor.ID,
			target, anchor.Path, input.targets.paths(target)))
	outside.target = target
	return []Diagnostic{outside}
}

// sortedScopeIDs lists the identities of loaded scopes in order.
func sortedScopeIDs(scopes map[string]*uiScopeState) []string {
	ids := make([]string, 0, len(scopes))
	for id := range scopes {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}
