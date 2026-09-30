package stele

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// lspCard renders the lines of a hover card in Markdown or in plain text.
type lspCard struct {
	markdown bool
	lines    []string
}

func (card *lspCard) add(lines ...string) {
	card.lines = append(card.lines, lines...)
}

func (card *lspCard) bold(text string) string {
	return choose(card.markdown, "**"+text+"**", text)
}

func (card *lspCard) code(text string) string {
	return choose(card.markdown, "`"+text+"`", text)
}

// rule separates the parts of a card.
func (card *lspCard) rule() {
	card.add("", choose(card.markdown, "---", "—"), "")
}

// item is one list item.
func (card *lspCard) item(text string) string {
	return "- " + text
}

func (card *lspCard) String() string {
	return strings.Join(card.lines, "\n")
}

// lspHoverText renders the hover of a target: on an anchor, a card per scope
// that declares its ID, with the evidence's status for an evidence anchor; on
// a heading, the card of that scope and where the behavior is implemented and
// tested.
//
// @implements req.languageserver.c8c10808862b
func lspHoverText(index Index, target lspTarget, markdown bool) string {
	card := &lspCard{markdown: markdown}
	first := true
	for _, requirement := range index.Requirements {
		if requirement.ID != target.id || (target.heading() && requirement.Scope != target.scope) {
			continue
		}
		if !first {
			card.rule()
		}
		first = false
		requirementCard(card, index, requirement, target.heading())
	}
	for _, scenario := range index.Scenarios {
		if scenario.ID != target.id || (target.heading() && scenario.Scope != target.scope) {
			continue
		}
		if !first {
			card.rule()
		}
		first = false
		scenarioHoverCard(card, scenario, target)
	}
	if !first && !target.heading() {
		anchorFlowLines(card, index, target)
	}
	return card.String()
}

// scenarioHoverCard adds a scenario's card: on its heading with its
// Verification-ID and tests, and on an anchor with the evidence's status.
func scenarioHoverCard(card *lspCard, scenario IndexScenario, target lspTarget) {
	if target.heading() {
		identityLine(card, scenario.ID)
	}
	scenarioCard(card, scenario)
	switch {
	case target.heading():
		card.rule()
		card.add(card.bold("Tests"))
		evidenceLines(card, scenario, "")
	case target.evidence != "" || !isRequirementID(target.id):
		evidenceStatusLines(card, scenario, choose(target.evidence == "", target.id, target.evidence))
	}
}

// anchorFlowLines adds the step and description of the anchor under the
// cursor, when it has either. Anchors with the same ID on one line are told
// apart by their order on the line, which the index keeps.
//
// @implements req.languageserver.80fca8e387f2
func anchorFlowLines(card *lspCard, index Index, target lspTarget) {
	skip := target.ordinal
	for _, anchor := range index.Anchors {
		if anchor.Path != target.path || anchor.Line != target.line || anchor.ID != target.id ||
			anchor.EvidenceID != target.evidence {
			continue
		}
		if skip > 0 {
			skip--
			continue
		}
		if anchor.Step == nil && anchor.Description == "" {
			return
		}
		card.rule()
		card.add(flowText(card, anchor.Step, anchor.Description))
		return
	}
}

// flowText is a step and a description, whichever are present.
func flowText(card *lspCard, step *int, description string) string {
	parts := make([]string, 0, 2)
	if step != nil {
		parts = append(parts, card.bold(fmt.Sprintf("Step %d", *step)))
	}
	if description != "" {
		parts = append(parts, description)
	}
	return strings.Join(parts, " · ")
}

// requirementCard adds a requirement's title, scope, and text, and on its
// heading where it is implemented and tested.
func requirementCard(card *lspCard, index Index, requirement IndexRequirement, heading bool) {
	if heading {
		identityLine(card, requirement.ID)
	}
	card.add(card.bold("Requirement:")+" "+requirement.Title+" · "+card.code(requirement.Scope), "",
		requirement.Text)
	if !heading {
		return
	}
	if len(requirement.ReliesOn) > 0 || len(requirement.ReliedOnBy) > 0 {
		card.rule()
		linkLines(card, requirement)
	}
	card.rule()
	if requirement.ImplementationFlow != nil {
		implementationFlowLines(card, requirement)
	} else {
		card.add(card.bold("Implementations"))
		if len(requirement.Implementations) == 0 {
			card.add("none yet")
		}
		for _, location := range requirement.Implementations {
			card.add(card.item(locationText(card, location)))
		}
	}
	card.add("", card.bold("Tests"))
	for _, scenario := range index.Scenarios {
		if scenario.Requirement == requirement.ID && scenario.Scope == requirement.Scope {
			evidenceLines(card, scenario, scenario.Title+": ")
		}
	}
}

// identityLine shows a heading's Verification-ID, which a version 2
// specification keeps out of its rendered text.
//
// @implements req.languageserver.696723f6204d
func identityLine(card *lspCard, id string) {
	card.add(card.bold("Verification-ID:")+" "+card.code(id), "")
}

// linkLines lists the requirements a requirement relies on, in line order,
// and those that rely on it, each with its ID, title, capability path, and
// scope; a link the index cannot resolve is marked unknown.
//
// @implements req.languageserver.696723f6204d
func linkLines(card *lspCard, requirement IndexRequirement) {
	if len(requirement.ReliesOn) > 0 {
		card.add(card.bold("Relies on"))
		for _, link := range requirement.ReliesOn {
			if link.Status != "linked" {
				written := ""
				if link.Title != nil {
					written = " (" + *link.Title + ")"
				}
				card.add(card.item(card.code(link.ID) + written + " · unknown"))
				continue
			}
			card.add(card.item(linkEndText(card, link.ID, link.RequirementTitle, link.Capability, link.Scope)))
		}
	}
	if len(requirement.ReliedOnBy) > 0 {
		if len(requirement.ReliesOn) > 0 {
			card.add("")
		}
		card.add(card.bold("Relied on by"))
		for _, end := range requirement.ReliedOnBy {
			card.add(card.item(linkEndText(card, end.ID, end.Title, end.Capability, end.Scope)))
		}
	}
}

func linkEndText(card *lspCard, id, title, capability, scope string) string {
	return card.code(id) + " " + title + " · " + capability + " · " + card.code(scope)
}

// implementationFlowLines adds a requirement's implementation flow: each step
// in order with its contributors, then the described contributors without a
// step, then the implementations the flow does not describe.
//
// @implements req.languageserver.80fca8e387f2
func implementationFlowLines(card *lspCard, requirement IndexRequirement) {
	flow := requirement.ImplementationFlow
	card.add(card.bold("Implementation flow"))
	for _, step := range flow.Steps {
		card.add(card.item(card.bold(fmt.Sprintf("Step %d", step.Step))))
		for _, contributor := range step.Contributors {
			card.add("  " + card.item(contributorText(card, contributor)))
		}
	}
	if len(flow.Unnumbered) > 0 {
		card.add(card.item(card.bold("Unnumbered")))
		for _, contributor := range flow.Unnumbered {
			card.add("  " + card.item(contributorText(card, contributor)))
		}
	}
	other := make([]string, 0)
	for _, location := range requirement.Implementations {
		if location.Step == nil && location.Description == "" {
			other = append(other, card.item(locationText(card, location)))
		}
	}
	if len(other) > 0 {
		card.add("", card.bold("Other implementations"))
		card.add(other...)
	}
}

// contributorText is a flow contributor's description, if any, and location.
func contributorText(card *lspCard, contributor IndexFlowContributor) string {
	location := locationText(card, IndexLocation{
		Path: contributor.Path, Line: contributor.Line, Selector: contributor.Selector,
	})
	if contributor.Description == "" {
		return location
	}
	return contributor.Description + " — " + location
}

// scenarioCard adds a scenario's title, scope, and steps.
func scenarioCard(card *lspCard, scenario IndexScenario) {
	card.add(card.bold("Scenario:")+" "+scenario.Title+" · "+card.code(scenario.Scope), "")
	if len(scenario.Steps) == 0 {
		card.add(scenario.Text)
		return
	}
	for _, step := range scenario.Steps {
		line := step.Text
		if step.Keyword != "" {
			line = card.bold(step.Keyword) + " " + step.Text
		}
		card.add(choose(card.markdown, card.item(line), line))
	}
}

// evidenceStatusLines adds the status of the evidence entries an anchor names.
func evidenceStatusLines(card *lspCard, scenario IndexScenario, evidenceID string) {
	for _, evidence := range scenario.Evidence {
		if evidence.ID == evidenceID {
			card.rule()
			card.add(evidenceStatus(card, evidence))
		}
	}
}

// evidenceLines lists a scenario's evidence with its tests, or says it has none.
func evidenceLines(card *lspCard, scenario IndexScenario, prefix string) {
	if len(scenario.Evidence) == 0 {
		card.add(card.item(prefix + "no planned evidence or tests"))
	}
	for _, evidence := range scenario.Evidence {
		line := prefix + evidenceStatus(card, evidence)
		if len(evidence.Tests) == 0 {
			line = prefix + evidenceLevel(card, evidence) + " · " + approvalLabel(evidence.Approval) +
				" · planned, no test"
		}
		locations := make([]string, 0, len(evidence.Tests))
		for _, test := range evidence.Tests {
			locations = append(locations, locationText(card, test))
		}
		if len(locations) > 0 {
			line += " — " + strings.Join(locations, ", ")
		}
		card.add(card.item(line))
	}
}

// evidenceStatus is an evidence entry's level, approval, and last outcome.
func evidenceStatus(card *lspCard, evidence IndexEvidence) string {
	outcome := strings.ReplaceAll(evidence.Execution.Outcome, "-", " ")
	if evidence.Execution.State == "stale" {
		outcome += " (" + staleSummary(evidence.Execution.Reason) + ")"
	}
	return evidenceLevel(card, evidence) + " · " + approvalLabel(evidence.Approval) + " · " + outcome
}

func evidenceLevel(card *lspCard, evidence IndexEvidence) string {
	return card.code(choose(evidence.Level == "", "tests", evidence.Level))
}

// approvalText describes an evidence entry's approval state.
func approvalLabel(approval string) string {
	switch approval {
	case "stale":
		return "approval stale"
	case "v1":
		return "v1 plan"
	default:
		return approval
	}
}

func locationText(card *lspCard, location IndexLocation) string {
	text := card.code(fmt.Sprintf("%s:%d", location.Path, location.Line))
	if location.Selector != nil {
		text += " " + *location.Selector
	}
	return text
}

// hover answers textDocument/hover with the card of the target under the
// cursor, in Markdown when the client declares it and plain text otherwise.
func (server *lspServer) hover(raw json.RawMessage) ([]byte, error) {
	var params lspTextDocumentPositionParams
	if err := json.Unmarshal(raw, &params); err != nil {
		return nil, err
	}
	project, relative, lines, found := server.document(params.TextDocument.URI)
	if !found {
		return []byte("null"), nil
	}
	target, found := lspTargetAt(project.build.index, relative, lines, params.Position, server.encoding)
	if !found {
		return []byte("null"), nil
	}
	markdown := slices.Contains(server.client.TextDocument.Hover.ContentFormat, "markdown")
	text := lspHoverText(project.build.index, target, markdown)
	if text == "" {
		return []byte("null"), nil
	}
	return json.Marshal(lspHover{
		Contents: lspMarkupContent{Kind: choose(markdown, "markdown", "plaintext"), Value: text},
		Range:    target.span,
	})
}
