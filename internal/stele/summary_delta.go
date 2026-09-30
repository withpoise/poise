package stele

import (
	"fmt"
	"strings"
)

// Delta marks of a pull request summary.
const (
	deltaAdded     = "+"
	deltaModified  = "~"
	deltaUnchanged = "="
	deltaRemoved   = "−"
)

// summaryRow is one requirement or scenario row of a capability's delta.
type summaryRow struct {
	mark        string
	requirement bool
	title, id   string
	// plan and evidence are the plan approval and evidence status of a
	// scenario; empty for requirements and removed rows.
	plan, evidence string
}

// summaryCapability is one capability of a scope: its count line and, for a
// change, its delta rows.
type summaryCapability struct {
	name, line string
	rows       []summaryRow
}

// summaryBreaking is one removed requirement or scenario.
type summaryBreaking struct {
	requirement bool
	title, id   string
	// owner is the title of the requirement a removed scenario belonged to.
	owner string
}

// deltaCounts counts added, modified, and removed requirements and scenarios.
type deltaCounts struct {
	requirements, scenarios map[string]int
}

func (counts deltaCounts) add(row summaryRow) {
	target := choose(row.requirement, "requirements", "scenarios")
	if target == "requirements" {
		counts.requirements[row.mark]++
	} else {
		counts.scenarios[row.mark]++
	}
}

func (counts deltaCounts) text() string {
	format := func(values map[string]int, noun string) string {
		return fmt.Sprintf("%s%d %s%d %s%d %s", deltaAdded, values[deltaAdded], deltaModified, values[deltaModified],
			deltaRemoved, values[deltaRemoved], noun)
	}
	return format(counts.requirements, "requirements") + " · " + format(counts.scenarios, "scenarios")
}

// currentBehavior is the current specification of one capability, indexed by
// Verification-ID.
type currentBehavior struct {
	requirements map[string]Requirement
	scenarios    map[string]Scenario
	all          []Requirement
}

func loadCurrentBehavior(root string, scope verificationScope, capability string) currentBehavior {
	requirements := currentRequirements(scope.files(), root, scope.spec().CurrentSpecFile(root, capability))
	current := currentBehavior{
		requirements: map[string]Requirement{}, scenarios: map[string]Scenario{}, all: requirements,
	}
	for _, requirement := range requirements {
		current.requirements[requirement.ID] = requirement
		for _, scenario := range requirement.Scenarios {
			current.scenarios[scenario.ID] = scenario
		}
	}
	return current
}

// scenarioContent is what decides whether a scenario changed: its title,
// body, and declared targets, without its Verification-ID line.
func scenarioContent(scenario Scenario) string {
	return scenario.Title + "\n" + scenario.Body + "\n" + strings.Join(scenario.DeclaredTargets, ",")
}

// deltaInput is what a change's delta is derived from.
type deltaInput struct {
	root   string
	scope  verificationScope
	parsed ParsedSpecs
	// scenarios are the scenario reports by ID, for plan and evidence.
	scenarios map[string]ScenarioReport
	evidence  func(ScenarioReport) (string, string)
}

// deltaBuilder collects a change's delta rows per capability.
type deltaBuilder struct {
	input        deltaInput
	order        []string
	capabilities map[string]*summaryCapability
	counts       map[string]deltaCounts
	current      map[string]currentBehavior
	declared     map[string]bool
	breaking     []summaryBreaking
}

// changeDelta classifies a change's requirements and scenarios against the
// current specification of each capability by Verification-ID and text, per
// capability in specification file order, and lists removed behavior.
//
// @implements req.prsummary.8311851c796c
func changeDelta(input deltaInput) ([]summaryCapability, []summaryBreaking) {
	builder := &deltaBuilder{
		input: input, capabilities: map[string]*summaryCapability{}, counts: map[string]deltaCounts{},
		current: map[string]currentBehavior{}, declared: knownIdentities(input.parsed),
		breaking: []summaryBreaking{},
	}
	for _, file := range input.parsed.Files {
		builder.capability(file)
	}
	for _, requirement := range input.parsed.Requirements {
		builder.requirement(requirement)
	}
	for _, item := range input.parsed.Removed {
		capability := builder.capability(item.Source.Path)
		if requirement, found := requirementNamed(builder.current[capability].all, item.Name); found {
			builder.removeRequirement(capability, requirement)
		}
	}
	capabilities := make([]summaryCapability, 0, len(builder.order))
	for _, name := range builder.order {
		capability := *builder.capabilities[name]
		capability.line = builder.counts[name].text()
		capabilities = append(capabilities, capability)
	}
	return capabilities, builder.breaking
}

// capability returns the capability of a specification path, reading its
// current specification the first time.
func (builder *deltaBuilder) capability(path string) string {
	name := builder.input.scope.spec().Capability(builder.input.scope, path)
	if _, seen := builder.capabilities[name]; !seen {
		builder.order = append(builder.order, name)
		builder.capabilities[name] = &summaryCapability{name: name}
		builder.counts[name] = deltaCounts{requirements: map[string]int{}, scenarios: map[string]int{}}
		builder.current[name] = loadCurrentBehavior(builder.input.root, builder.input.scope, name)
	}
	return name
}

func (builder *deltaBuilder) add(capability string, row summaryRow) {
	builder.capabilities[capability].rows = append(builder.capabilities[capability].rows, row)
	builder.counts[capability].add(row)
}

// requirement adds a delta requirement, its scenarios, and the scenarios a
// modified requirement no longer declares anywhere in the change.
func (builder *deltaBuilder) requirement(requirement Requirement) {
	capability := builder.capability(requirement.Source.Path)
	base, modified := builder.current[capability].requirements[requirement.ID]
	builder.add(capability, summaryRow{
		mark: choose(modified, deltaModified, deltaAdded), requirement: true,
		title: requirement.Title, id: requirement.ID,
	})
	for _, scenario := range requirement.Scenarios {
		mark := deltaAdded
		if previous, found := builder.current[capability].scenarios[scenario.ID]; modified && found {
			mark = choose(scenarioContent(previous) == scenarioContent(scenario), deltaUnchanged, deltaModified)
		}
		row := summaryRow{mark: mark, title: scenario.Title, id: scenario.ID, plan: "–", evidence: "–"}
		if report, found := builder.input.scenarios[scenario.ID]; found {
			row.plan, row.evidence = builder.input.evidence(report)
		}
		builder.add(capability, row)
	}
	if !modified {
		return
	}
	for _, scenario := range base.Scenarios {
		if !builder.declared[scenario.ID] {
			builder.add(capability, summaryRow{mark: deltaRemoved, title: scenario.Title, id: scenario.ID})
			builder.breaking = append(builder.breaking,
				summaryBreaking{title: scenario.Title, id: scenario.ID, owner: base.Title})
		}
	}
}

// removeRequirement adds a removed requirement and its scenarios that the
// change does not declare elsewhere.
func (builder *deltaBuilder) removeRequirement(capability string, requirement Requirement) {
	builder.add(capability, summaryRow{
		mark: deltaRemoved, requirement: true, title: requirement.Title,
		id: requirement.ID,
	})
	builder.breaking = append(builder.breaking,
		summaryBreaking{requirement: true, title: requirement.Title, id: requirement.ID})
	for _, scenario := range requirement.Scenarios {
		if !builder.declared[scenario.ID] {
			builder.add(capability, summaryRow{mark: deltaRemoved, title: scenario.Title, id: scenario.ID})
		}
	}
}
