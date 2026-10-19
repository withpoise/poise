package stele

import "strings"

// The stages a diagnostic belongs to, as the human report names them.
const (
	stageSpecifications = "Specifications"
	stagePlan           = "Plan approval"
	stageLinkage        = "Linkage (anchors)"
	// stageExecution holds the execution codes, which only the language
	// server reports; the CLI reports execution in its verdicts.
	stageExecution = "Test execution"
	// stageUI holds the capture findings, which the report shows per capture
	// rather than as linkage diagnostics.
	stageUI = "UI captures"
)

// diagnosticGuide explains one diagnostic code: the stage it fails, a
// one-line meaning, a short label for the verdict line, and a fix step.
// "{scope}" in the fix becomes the scope's flag, such as --specs.
type diagnosticGuide struct {
	stage   string
	meaning string
	short   string
	fix     string
}

// diagnosticGuides is the catalogue of every diagnostic code Stele reports.
var diagnosticGuides = map[string]diagnosticGuide{
	"ID_REQUIREMENT_MISSING": {
		stageSpecifications, "A requirement has no Verification-ID.", "missing ID{s}",
		"run `stele ids {scope}` to insert the missing IDs",
	},
	"ID_SCENARIO_MISSING": {
		stageSpecifications, "A scenario has no Verification-ID.", "missing ID{s}",
		"run `stele ids {scope}` to insert the missing IDs",
	},
	"ID_FORMAT": {
		stageSpecifications, "A Verification-ID is malformed or of the wrong kind.", "malformed ID{s}",
		"remove the line and run `stele ids {scope}`; never write an ID by hand",
	},
	"ID_MULTIPLE": {
		stageSpecifications, "A heading has more than one Verification-ID.", "repeated ID{s}",
		"keep one `Verification-ID:` line under the heading",
	},
	"ID_DUPLICATE": {
		stageSpecifications, "Two headings declare the same Verification-ID.", "duplicate ID{s}",
		"remove the copied line and run `stele ids {scope}` for the new heading",
	},
	"SCENARIO_MISSING": {
		stageSpecifications, "A requirement has no scenarios.", "requirement{s} without scenarios",
		"add at least one `#### Scenario:` with WHEN and THEN steps",
	},
	"SPEC_ANNOTATION_MISSING": {
		stageSpecifications, "A specification file has no Stele annotation.",
		"unannotated file{s}", "run `stele annotate {scope}`",
	},
	"SPEC_ANNOTATION_MISPLACED": {
		stageSpecifications, "The Stele annotation is not on the first line.",
		"misplaced annotation{s}", "move `<!-- stele: spec v2 -->` to line 1",
	},
	"SPEC_ANNOTATION_MALFORMED": {
		stageSpecifications, "The first-line Stele annotation is malformed.",
		"malformed annotation{s}", "write the first line as `<!-- stele: spec v2 -->`",
	},
	"SPEC_ANNOTATION_UNSUPPORTED": {
		stageSpecifications, "The annotation declares an unsupported format version.",
		"unsupported annotation{s}", "upgrade Stele, or write `<!-- stele: spec v2 -->`",
	},
	"SPEC_ANNOTATION_FIELD_IGNORED": {
		stageSpecifications, "The annotation has a field that the format ignores.",
		"ignored field{s}", "remove the field from the annotation",
	},
	"SPEC_TARGETS_MALFORMED": {
		stageSpecifications,
		"A target list is empty, repeats a name, holds an invalid name, or a heading has two Targets: lines.",
		"malformed target list{s}", "write one comma-separated list of distinct configured target names",
	},
	"SPEC_TARGET_UNKNOWN": {
		stageSpecifications, "A specification or Targets: line names a target stele.config.json does not configure.",
		"unknown target{s}", "fix the name, or add the target with its paths to stele.config.json",
	},
	"SPEC_TARGETS_WIDENED": {
		stageSpecifications, "A Targets: line names a target its parent does not apply to.", "widened target list{s}",
		"narrow only: remove the name, or add it to the requirement or the annotation",
	},
	"SPEC_TARGETS_MISPLACED": {
		stageSpecifications, "A Targets: line is not in a heading's metadata block.", "misplaced Targets: line{s}",
		"move it directly below the heading, next to its Verification-ID",
	},
	"SPEC_TARGETS_UNDECLARED": {
		stageSpecifications, "A Targets: line appears in a specification without a targets field.",
		"undeclared Targets: line{s}", "add `; targets: …` to the first line, or remove the line",
	},
	"SPEC_METADATA_FORM": {
		stageSpecifications,
		"A Verification-ID or link is written in the other format version's form: a visible line in a " +
			"version 2 specification, or a hidden comment in a version 1 one.",
		"metadata line{s} of the other form",
		"run `stele ids --migrate` to move the project to version 2, or `stele annotate {scope}` to rewrite the line",
	},
	"SPEC_LINK_MALFORMED": {
		stageSpecifications,
		"A Relies on: line names neither a requirement ID nor a capability path, has an unclosed title, " +
			"names its own requirement or capability, or repeats an ID or path.",
		"malformed link{s}",
		"write `<!-- relies-on: <requirement-id> (<title>) -->` or `<!-- relies-on: <capability-path> -->` " +
			"(`Relies on:` in version 1), one distinct requirement or capability per line",
	},
	"SPEC_LINK_PROSE": {
		stageSpecifications, "A Depends-On: line in a requirement is text, not a link.",
		"prose dependenc{ies}", "write one `Relies on:` line per item in the requirement's metadata block",
	},
	"SPEC_LINK_MISPLACED": {
		stageSpecifications, "A Relies on: line is not in a requirement heading's metadata block.",
		"misplaced link{s}", "move it directly below the requirement heading, next to its Verification-ID",
	},
	"SPEC_LINK_UNKNOWN": {
		stageSpecifications,
		"A Relies on: line names a requirement or capability the scope does not declare.",
		"dangling link{s}",
		"fix the ID or path, retarget the link, plan the capability with a README.md, or archive the change " +
			"that declares it first",
	},
	"SPEC_LINK_REMOVED": {
		stageSpecifications, "The change removes a requirement that current requirements rely on.",
		"removed relied-on requirement{s}",
		"in the same change, modify each relying requirement to drop or retarget the link, or remove it",
	},
	"SPEC_LINK_AMBIGUOUS": {
		stageSpecifications, "A Relies on: line names a requirement that several other active changes declare.",
		"ambiguous link{s}", "link a requirement only one change declares, or archive one of the changes first",
	},
	"SPEC_LINK_REMOVED_ELSEWHERE": {
		stageSpecifications,
		"The change removes a current requirement that another active change relies on.",
		"removed requirement{s} relied on elsewhere",
		"tell the relying change; it must drop or retarget its link before this change is archived",
	},
	"CHANGE_DEPENDENCY_UNKNOWN": {
		stageSpecifications, "A Depends on entry names the change itself or no active or archived change.",
		"unknown dependenc{ies}", "fix the change name, or remove the entry",
	},
	"CHANGE_DEPENDENCY_CYCLE": {
		stageSpecifications, "Active changes depend on each other, so none of them can be archived.",
		"dependency cycle{s}", "move the requirements into one change, or drop a link",
	},
	"SPEC_LINK_TITLE_STALE": {
		stageSpecifications, "A Relies on: line carries a title the relied-on requirement no longer has.",
		"stale link title{s}", "copy the relied-on requirement's current title, or drop the title",
	},
	"SPEC_LINK_UPSTREAM_CHANGED": {
		stageSpecifications, "The change modifies a requirement that other requirements rely on.",
		"changed relied-on requirement{s}",
		"check that each relying requirement still holds, and change it in this change if it does not",
	},
	"SOURCE_REF_MALFORMED": {
		stageSpecifications,
		"A source line has no reference, no source name, a link without a host, an empty locator, or repeats one.",
		"malformed source reference{s}",
		"write `<!-- source: <source> <reference> [<resolve>] -->` (`Source:` in version 1), or `none`",
	},
	"SOURCE_REF_DEPRECATED": {
		stageSpecifications, "A source line ends with a relation or reads `none assumption`, which Stele 0.1.0 drops.",
		"deprecated source reference{s}",
		"remove the relation and state a deliberate difference in the text; write `none` for an assumption",
	},
	"SOURCE_REF_MISPLACED": {
		stageSpecifications, "A source line is not in a requirement or scenario heading's metadata block.",
		"misplaced source reference{s}",
		"move it directly below the heading, next to its Verification-ID, starting with a source name",
	},
	"SOURCE_UNKNOWN": {
		stageSpecifications, "A reference names a source that the sources of stele.config.json do not declare.",
		"unknown source{s}", "declare the source under sources in stele.config.json, or fix the name",
	},
	"SOURCE_NO_ADAPTER": {
		stageSpecifications, "A reference has a locator, but its source has no adapter to resolve it.",
		"unresolvable locator{s}", "give the source an adapter in stele.config.json, or remove the locator",
	},
	"SOURCE_UNRESOLVED": {
		stageSpecifications, "A reference has no entry in openspec/sources.lock.json.",
		"unresolved source reference{s}",
		"run `stele sources resolve`, or `stele sources record` with what you read for a recorded source",
	},
	"SOURCE_LOCK_MALFORMED": {
		stageSpecifications, "openspec/sources.lock.json is not a valid lock.", "invalid source lock",
		"restore the lock from version control, or remove it and run `stele sources resolve`",
	},
	"SOURCE_LOCK_MISMATCH": {
		stageSpecifications, "A lock entry's excerpt or Git text does not match its digest.",
		"mismatched lock entr{ies}", "remove the entry and run `stele sources resolve`; never edit the lock by hand",
	},
	"SOURCE_LOCATOR_UNRESOLVED": {
		stageSpecifications, "A Git lock entry's path or lines do not exist at its revision.",
		"unresolvable source locator{s}", "fix the locator and run `stele sources resolve`",
	},
	"SOURCE_REPOSITORY_UNAVAILABLE": {
		stageSpecifications, "A Git source's repository or revision is not available locally.",
		"unavailable source repositor{ies}", "run `stele sources resolve` to fetch it, or check the repository path",
	},
	"SOURCE_DRIFT": {
		stageSpecifications, "A referenced source changed or disappeared since it was recorded.",
		"drifted source{s}",
		"check the behavior against the observed source, then run `stele sources accept` or change the reference",
	},
	"SOURCE_MISSING": {
		stageSpecifications, "A requirement or scenario of a change has no source reference, under requireSources.",
		"unsourced item{s}",
		"add a source line, a reference to the change's proposal, or `none`",
	},
	"SPEC_TARGETS_MISMATCH": {
		stageSpecifications,
		"A delta spec declares targets differently from its current specification, with or without the field.",
		"mismatched target field{s}",
		"copy the current `targets` field, or change targets deliberately and list the affected requirements",
	},
	"SPEC_TARGETS_CHANGE_UNCOVERED": {
		stageSpecifications,
		"A delta spec changes its capability's targets without listing a current requirement whose targets change.",
		"uncovered target change{s}",
		"add that requirement as MODIFIED (narrow it if it should keep its targets), and plan its evidence",
	},
	"SPEC_REMOVED_UNMATCHED": {
		stageSpecifications,
		"A removed requirement name matches no current requirement, so nothing is checked.", "unmatched removal{s}",
		"copy the exact name from openspec/specs/<capability>/spec.md; when another active change adds the " +
			"requirement, archive that change first; or remove the entry",
	},
	"PLAN_UNAPPROVED": {
		stagePlan, "Planned evidence has no human approval yet.", "unapproved",
		"ask a human to review the planned levels in linkage-plan.json " +
			"and approve them with `stele approve {scope}`; " +
			"an agent never approves without the human's explicit yes",
	},
	"PLAN_APPROVAL_STALE": {
		stagePlan, "The scenario or the entry changed after it was approved.", "stale approval{s}",
		"review the change, then run `stele approve {scope}` again",
	},
	"PLAN_APPROVAL_NOT_ALLOWED": {
		stagePlan, "An approval was recorded by an agent, which this project does not accept.",
		"refused approval{s}",
		"ask a human to review the entry and approve it in an interactive terminal with `stele approve {scope}`, " +
			"or in the browser review with `stele open {scope} --phase plan`",
	},
	"PLAN_POLICY_NOT_MET": {
		stagePlan, "An approval recorded by an agent or by the policy no longer satisfies the approval policy.",
		"policy approval{s} not met",
		"ask a human to review the entry and approve it in an interactive terminal with `stele approve {scope}`, " +
			"or in the browser review with `stele open {scope} --phase plan`; `stele approve {scope} --show` " +
			"prints the rating and what the policy checks",
	},
	"PLAN_EVIDENCE_MISSING": {
		stagePlan, "A scenario has no planned evidence.", "unplanned scenario{s}",
		"add an evidence entry for the scenario to linkage-plan.json, as the stele-plan skill describes",
	},
	"PLAN_EVIDENCE_INVALID": {
		stagePlan, "An evidence entry is malformed.", "invalid entr{ies}",
		"fix the entry's ID, level, and rationale in linkage-plan.json",
	},
	"PLAN_TARGET_NOT_APPLICABLE": {
		stagePlan, "A plan entry names a target its scenario does not apply to.", "inapplicable entr{ies}",
		"remove the entry, or widen the scenario deliberately",
	},
	"PLAN_UNKNOWN_ID": {
		stagePlan, "The plan names an ID the scope does not declare.", "unknown ID{s}",
		"remove the entry from linkage-plan.json, or fix its ID",
	},
	"PLAN_CHANGE_MISMATCH": {
		stagePlan, "The linkage plan belongs to another change.", "foreign plan{s}",
		"store the change's own plan in openspec/changes/<change>/linkage-plan.json",
	},
	"PLAN_CODE_MISSING": {
		stagePlan, "A version 1 plan has no code target for a requirement.", "missing target{s}",
		"migrate the plan with `stele plan migrate {scope}`",
	},
	"PLAN_TEST_MISSING": {
		stagePlan, "A version 1 plan has no test target for a scenario.", "missing target{s}",
		"migrate the plan with `stele plan migrate {scope}`",
	},
	"PLAN_V1_DEPRECATED": {
		stagePlan, "The linkage plan uses schema version 1, supported until 0.2.0.",
		"version 1 plan{s}", "run `stele plan migrate {scope}`, review the migrated levels, and approve them",
	},
	"PLAN_ARCHIVE_ORDER_AMBIGUOUS": {
		stagePlan,
		"Two changes archived on the same date plan an ID differently.", "ambiguous archive{s}",
		"approve the intended entries with `stele approve --specs`, or make the archived plans agree",
	},
	"PLAN_REMOVED_BEHAVIOR_PLANNED": {
		stagePlan, "The plan still lists evidence for removed behavior.",
		"removed-behavior entr{ies}", "delete the entry from linkage-plan.json, then run the proposal check again",
	},
	"LINK_CODE_MISSING": {
		stageLinkage, "No code has `@implements` for a requirement.", "unimplemented requirement{s}",
		"add `@implements <requirement-id>` above the implementing declaration",
	},
	"LINK_TEST_MISSING": {
		stageLinkage, "No test has `@verifies` for a scenario.", "untested scenario{s}",
		"add `@verifies <scenario-id>` above the test",
	},
	"LINK_EVIDENCE_MISSING": {
		stageLinkage, "No test has `@verifies` for an approved evidence entry.",
		"missing evidence test{s}", "add `@verifies <evidence-id>` above the test the plan's placement names",
	},
	"LINK_TARGET_MISMATCH": {
		stageLinkage, "An anchor does not resolve to the planned target.", "mismatched target{s}",
		"move the anchor to the planned declaration, or migrate the plan",
	},
	"LINK_REMOVED_BEHAVIOR_ANCHORED": {
		stageLinkage, "Code or a test is still anchored to removed behavior.",
		"removed-behavior anchor{s}",
		"delete the code or test, or move its anchor to the behavior it now serves",
	},
	"ANCHOR_TARGET_OUTSIDE_PATHS": {
		stageLinkage, "A `@verifies` anchor for a target lives outside that target's paths.",
		"evidence outside its target{s}", "fix the evidence ID to the target the test belongs to, or move the test",
	},
	"LINK_TARGET_IMPLEMENTATION_MISSING": {
		stageLinkage, "A requirement has no `@implements` anchor within the paths of a target it applies to.",
		"unimplemented target{s}", "add `@implements <requirement-id>` to that target's implementation, " +
			"or narrow the requirement with Targets:",
	},
	"CONFIG_PATH_NESTED_PROJECT": {
		stageLinkage, "A configured target or runner path lies inside a nested Stele project, which is never scanned.",
		"path{s} inside a nested project", "run Stele in the nested project's folder, or remove the pattern",
	},
	"ANCHOR_DANGLING": {
		stageLinkage, "An anchor names an ID no specification declares.", "dangling anchor{s}",
		"fix the ID, or remove the anchor",
	},
	"ANCHOR_KIND": {
		stageLinkage, "An anchor has the wrong kind for its ID.", "wrong anchor kind{s}",
		"use `@implements` for req IDs and `@verifies` for scn and evidence IDs",
	},
	"ANCHOR_FLOW_INVALID": {
		stageLinkage, "An `@implements` anchor has a malformed step suffix.", "malformed flow step{s}",
		"write the step as a positive number without a leading zero, such as `.2`, or remove the suffix",
	},
	"LANGUAGE_FILE_ERROR": {
		stageLinkage, "A language adapter could not analyze a source file, so it has no anchors.",
		"unanalyzed file{s}", "fix the syntax error the adapter names; the file's anchors return once it parses",
	},
	"ANCHOR_TARGET_MISSING": {
		stageLinkage, "An anchor is not directly above a declaration or named test.",
		"unattached anchor{s}", "put the anchor comment directly above the declaration or test with an exact name",
	},
	"EXECUTION_FAILED": {
		stageExecution, "The last run of an evidence entry's tests failed.", "failed test{s}",
		"fix the code or the test, then run `stele test <evidence-id> {scope}`",
	},
	"EXECUTION_STALE": {
		stageExecution, "The stored outcome was recorded before the verified inputs changed.", "stale result{s}",
		"run `stele test <evidence-id> {scope}` to record a current outcome",
	},
	"UI_PLAN_INVALID": {
		stagePlan, "A UI plan, scope, variant, or inventory is malformed.", "invalid UI scope{s}",
		"fix the named field in ui-verification-plan.json, or discover the inventory again",
	},
	"UI_PLAN_UNSUPPORTED": {
		stagePlan, "A UI plan uses a schema version this release does not support.", "unsupported UI plan{s}",
		"write the plan with schemaVersion 1, or upgrade Stele",
	},
	"UI_PLAN_UNKNOWN_ID": {
		stagePlan, "A UI scope or result names behavior, evidence, a target, or a capture that is not planned.",
		"unknown UI link{s}", "link only requirements, scenarios, evidence, and targets the scope declares",
	},
	"UI_INVENTORY_MISSING": {
		stagePlan, "A UI scope has no discovered or approved inventory.", "missing UI inventor{ies}",
		"run `stele ui discover {scope}`",
	},
	"UI_MAPPING_UNAPPROVED": {
		stagePlan, "A UI mapping has no human approval yet.", "unapproved UI mapping{s}",
		"ask a human to review it with `stele ui show {scope} --phase plan` and approve it with " +
			"`stele ui approve {scope}`; an agent never approves without the human's explicit yes",
	},
	"UI_MAPPING_APPROVAL_STALE": {
		stagePlan, "A UI mapping or its inventory changed after it was approved.", "stale UI approval{s}",
		"review the member changes with `stele ui show {scope} --phase plan`, then run `stele ui approve {scope}`",
	},
	"UI_DESIGN_MISSING": {
		stagePlan, "A UI member has no design for a variant whose design coverage policy requires one.",
		"missing required design{s}",
		"add the design in the design tool and run `stele ui discover {scope}`, or make the variant optional in " +
			"the scope's `designCoverage` or `ui.designCoverage` of stele.config.json",
	},
	"UI_REFERENCE_UNSAFE": {
		stageLinkage, "A UI reference leaves the project, sits outside artifacts/ui/, or carries a secret.",
		"unsafe UI reference{s}", "use a workspace-relative path, or an allowlisted locator without credentials",
	},
	"UI_DESIGN_DIGEST_MISMATCH": {
		stageLinkage, "A file design no longer matches its planned digest.", "changed design file{s}",
		"review the design change, update design.digest, and approve the mapping again",
	},
	"APP_MAP_RECORD_INVALID": {
		stageUI, "The recorded app map breaks the record format, or names a screen or state it does not define.",
		"invalid app map record{s}",
		"run `stele ui map normalize` to repair form and order, and fix the entries it names; " +
			"an explorer writes the record",
	},
	"APP_MAP_SOURCE_STALE": {
		stageUI, "A recorded screen's source file is missing or changed since it was recorded.",
		"stale recorded source file{s}", "run the explorer again so the record describes the current code",
	},
	"APP_MAP_SCREEN_UNRECORDED": {
		stageUI, "A screen the specifications present through a `screen` key is not in the current record.",
		"unrecorded screen{s}", "run the explorer again, or check the `screen` key of the UI inventory member",
	},
	"APP_MAP_ENTRY_UNKNOWN": {
		stageUI, "An entry of the record or of the app map plan names an app that is no app of the project.",
		"entr{ies} for an unknown app", "name an app by its id, or declare the folder as an app in `ui.apps`",
	},
	"APP_MAP_FLOW_BROKEN": {
		stageUI, "Two consecutive steps of a recorded flow have no recorded edge between them.",
		"recorded flow{s} with a missing edge", "run the explorer again so the flow's screens are connected by edges",
	},
	"APP_MAP_FLOW_FILE_STALE": {
		stageUI, "A recorded flow's replay file is missing or changed since it was recorded.",
		"stale flow file{s}", "record the flow again, or restore the flow file",
	},
	"APP_MAP_ROUTE_UNKNOWN": {
		stageUI, "A recorded screen's route is not in the stored list of the routes the code declares.",
		"unknown recorded route{s}", "run `stele ui map routes` and the explorer again",
	},
	"APP_MAP_SOURCE_OUTSIDE_TARGET": {
		stageUI, "A source file of a screen in a target's record lies outside the `paths` of that target.",
		"recorded source file{s} outside their target",
		"record the screen from the target's own code, or put the file in the target's `paths`",
	},
	"APP_MAP_RECORD_TARGET_MISSING": {
		stageUI,
		"A screen of an app that has targets is in `record.jsonl`, or a target record belongs to a target no app has.",
		"record{s} not split by target",
		"move the lines into `record.<target>.jsonl` for each target and run `stele ui map normalize`",
	},
	"APP_MAP_PLAN_INVALID": {
		stageUI, "The app map plan breaks its format or links a requirement or scenario that does not exist.",
		"invalid app map plan entr{ies}",
		"fix openspec/app-map/plan.json; list what waits with `stele ui map approve --show`",
	},
	"UI_SURFACE_MISSING": {
		stageLinkage, "An approved UI scope has no `@presents` anchor.", "UI scope{s} without a surface",
		"add `@presents <ui-id>` above the flow, route collection, view, or catalog declaration",
	},
	"UI_CAPTURE_PRODUCER_MISSING": {
		stageLinkage, "An approved UI scope has no `@captures` anchor.", "UI scope{s} without a producer",
		"add `@captures <ui-id>` above the suite or function that discovers and captures the scope",
	},
	"ANCHOR_UI_UNPLANNED": {
		stageLinkage, "A `@presents` or `@captures` anchor names a UI scope no plan lists.",
		"unplanned UI anchor{s}", "fix the identity, or add the scope to ui-verification-plan.json",
	},
	"UI_GENERATED_MEDIA_TRACKED": {
		stageLinkage, "Git tracks generated UI media under artifacts/ui/.", "tracked UI media file{s}",
		"remove the file from Git with `git rm --cached` and keep artifacts/ ignored",
	},
	"UI_RESULT_MISMATCHED": {
		stageUI, "The provider reports a visual difference.", "mismatched capture{s}",
		"review the diff; fix the implementation, or update the design or baseline deliberately",
	},
	"UI_RESULT_ERROR": {
		stageUI, "The provider reported an error for a capture.", "capture error{s}",
		"fix the adapter or its environment, then run `stele ui capture {scope}` again",
	},
	"UI_RESULT_DESIGN_MISMATCH": {
		stageUI, "A capture was rendered against another design than the planned one.", "wrong-design capture{s}",
		"make the adapter resolve the planned design digest, then capture again",
	},
	"UI_RESULT_INVENTORY_MISMATCH": {
		stageUI, "A capture reports another inventory than the approved one.", "wrong-inventory capture{s}",
		"discover and approve the inventory again, then capture again",
	},
	"UI_RESULT_ENVIRONMENT_MISMATCH": {
		stageUI, "A capture ran in another environment than its planned variant.", "wrong-environment capture{s}",
		"make the adapter apply the planned variant, then capture again",
	},
	"UI_MEDIA_INVALID": {
		stageUI, "A capture reference is missing, of a disallowed type, or beyond the media limits.",
		"invalid media reference{s}", "write the references the capture kind needs within the ui.limits bounds",
	},
	"UI_MEDIA_DIGEST_MISMATCH": {
		stageUI, "A capture reference's bytes do not match its digest.", "changed media file{s}",
		"capture again; never edit generated media by hand",
	},
	"ANCHOR_EVIDENCE_UNPLANNED": {
		stageLinkage, "A test verifies evidence the plan does not list.",
		"unplanned evidence anchor{s}", "use a planned evidence ID, or add the entry to the plan and approve it",
	},
}

// label returns a guide's short label for a count: "{s}" becomes "s" and
// "{ies}" becomes "ies" for more than one finding.
func (guide diagnosticGuide) label(count int) string {
	if count == 1 {
		return strings.NewReplacer("{s}", "", "{ies}", "y").Replace(guide.short)
	}
	return strings.NewReplacer("{s}", "s", "{ies}", "ies").Replace(guide.short)
}

// guideFor returns a code's guide from the catalogue. An unknown code counts
// as linkage.
//
// @implements req.terminalreport.1183f56d16a2
func guideFor(code string) diagnosticGuide {
	if guide, known := diagnosticGuides[code]; known {
		return guide
	}
	return diagnosticGuide{
		stageLinkage, "Unknown diagnostic.", strings.ToLower(code),
		"see the diagnostics table in docs/reference/cli.md",
	}
}

// fixFor fills the scope flag into a guide's fix step. Approval steps ask a
// human to approve the structured plan and never name a command for an agent.
//
// @implements req.verificationstrategy.93b7bcbcfbd6
// @implements req.verificationstrategy.e6a2f9170bc7
func (guide diagnosticGuide) fixFor(scopeFlag string) string {
	return strings.ReplaceAll(guide.fix, "{scope}", scopeFlag)
}
