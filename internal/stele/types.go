package stele

import "encoding/json"

// Source identifies a location in a repository input.
type Source struct {
	Path string `json:"path"`
	Line int    `json:"line"`
}

// Diagnostic describes a deterministic validation finding.
type Diagnostic struct {
	Code       string  `json:"code"`
	Severity   string  `json:"severity"`
	Message    string  `json:"message"`
	IdentityID *string `json:"identityId"`
	Source     *Source `json:"source"`
	// target attributes a finding to one target for its verdicts.
	target string
	// detail is an extra line the human report shows under the finding.
	detail string
}

// ScenarioStep is one `- **KEYWORD** text` bullet of a scenario.
type ScenarioStep struct {
	Keyword string `json:"keyword"`
	Text    string `json:"text"`
}

// Scenario is a parsed OpenSpec behavior scenario.
type Scenario struct {
	ID     string
	Title  string
	Source Source
	// Text is the scenario title followed by its block, without the
	// Verification-ID line. The approval digest fingerprints it.
	Text string
	// Body is the raw Markdown below the heading, without the Verification-ID
	// line, and Steps are its keyword bullets.
	Body  string
	Steps []ScenarioStep
	// DeclaredTargets is the scenario's own `Targets:` line, Targets the
	// targets it applies to, sorted, and Targeted tells whether its
	// specification declares targets at all.
	DeclaredTargets []string
	Targets         []string
	Targeted        bool
	// targetsDeclared tells whether the scenario has a `Targets:` line, and
	// targetsLine where.
	targetsDeclared bool
	targetsLine     int
	// Sources lists the scenario's well-formed source lines in line order,
	// nil without any.
	Sources []SourceRef
	// endLine is the last non-blank line of the scenario's block.
	endLine int
}

// Requirement is a parsed OpenSpec requirement and its scenarios.
type Requirement struct {
	ID     string
	Title  string
	Source Source
	// Text is the Markdown under the heading, without the Verification-ID line
	// and without the scenarios.
	Text      string
	Scenarios []Scenario
	// DeclaredTargets, Targets, and Targeted are as for a scenario.
	DeclaredTargets []string
	Targets         []string
	Targeted        bool
	targetsDeclared bool
	targetsLine     int
	// ReliesOn lists the requirement's well-formed `Relies on:` lines in line
	// order, nil without any.
	ReliesOn []SpecLink
	// ReliesOnCapabilities lists the requirement's well-formed `Relies on:`
	// lines that name a capability path, in line order, nil without any.
	ReliesOnCapabilities []CapabilityLink
	// Sources lists the requirement's well-formed source lines in line order,
	// nil without any.
	Sources []SourceRef
	// endLine is the last non-blank line of the requirement's block, its
	// scenarios included.
	endLine int
}

// ParsedSpecs contains the canonical behaviors and diagnostics read from OpenSpec.
type ParsedSpecs struct {
	Requirements []Requirement
	Diagnostics  []Diagnostic
	Files        []string
	// Annotations holds the annotation of each file, in the order of Files.
	Annotations []SpecAnnotation
	// Removed lists the requirements named under `## REMOVED Requirements`,
	// and Renamed the old names under `## RENAMED Requirements`.
	Removed []RemovedRequirement
	Renamed []RemovedRequirement
	// links is the scope's resolved specification link graph.
	links specLinkGraph
	// changes is the dependency graph of the active changes, read for a
	// change's scope.
	changes *changeGraph
	// ChangeSources lists a change's change-level references, from the
	// `## Sources` section of its proposal, nil for the current
	// specifications.
	ChangeSources []SourceRef
}

// RemovedRequirement is a requirement that a delta spec removes, by name.
type RemovedRequirement struct {
	Name   string
	Source Source
}

// Anchor is a source or test declaration linked to a verification identity.
type Anchor struct {
	ID              string  `json:"id"`
	Annotation      string  `json:"annotation"`
	Kind            string  `json:"kind"`
	Path            string  `json:"path"`
	Line            int     `json:"line"`
	Selector        *string `json:"selector"`
	DeclarationLine *int    `json:"declarationLine"`
	// EvidenceID is the full level-qualified ID of a `@verifies` anchor, such as
	// scn.todo.0a1b2c3d4e5f.unit, and empty for a bare identity.
	EvidenceID string `json:"evidenceId,omitempty"`
	Level      string `json:"level,omitempty"`
	// Target is the target of a targeted evidence ID, such as ios.
	Target string `json:"target,omitempty"`
	// Step is the optional implementation step of an `@implements` anchor, and
	// Description the optional text after an anchor's identity. Neither is
	// part of an identity.
	Step        *int   `json:"step,omitempty"`
	Description string `json:"description,omitempty"`
	// flowInvalid is the token of an `@implements` anchor whose step suffix is
	// malformed. Such an anchor resolves nothing and is only reported.
	flowInvalid string
	// offset orders anchors that share a line: it grows with the anchor's
	// position in its file.
	offset int
}

// resolvable reports whether an anchor may link to its identity: every anchor
// except one with a malformed implementation step.
func (anchor Anchor) resolvable() bool {
	return anchor.flowInvalid == ""
}

// resolvableAnchors returns the anchors that may link to their identities.
func resolvableAnchors(anchors []Anchor) []Anchor {
	result := make([]Anchor, 0, len(anchors))
	for _, anchor := range anchors {
		if anchor.resolvable() {
			result = append(result, anchor)
		}
	}
	return result
}

// EvidenceApproval records who approved an evidence entry and what they saw.
type EvidenceApproval struct {
	Approver string `json:"approver"`
	Date     string `json:"date"`
	Digest   string `json:"digest"`
	Via      string `json:"via"`
	Revision string `json:"revision,omitempty"`
	// Decision is the ID of the recorded decision that approved the entry,
	// in the approval log beside the plan; empty for earlier approvals.
	Decision string `json:"decision,omitempty"`
	// StatementDigest is the statement digest of the entry's requirement when
	// a joint decision approved the entry together with its requirement;
	// empty for an evidence-only approval.
	StatementDigest string `json:"statementDigest,omitempty"`
}

// EvidenceEntry is one planned kind of evidence for a scenario.
type EvidenceEntry struct {
	ID string `json:"id"`
	// Target is present exactly when the scenario's specification declares
	// targets, and equals the target in the ID.
	Target    string            `json:"target,omitempty"`
	Level     string            `json:"level"`
	Rationale string            `json:"rationale"`
	Placement string            `json:"placement,omitempty"`
	Approval  *EvidenceApproval `json:"approval,omitempty"`
	// approvalRefused marks an approval that the project's human-only policy
	// does not accept; such an entry counts as unapproved.
	approvalRefused bool
	// policyNotMet is why the approval policy no longer allows the entry's
	// approval, empty while it does; such an entry counts as unapproved.
	policyNotMet string
	// statement is the current statement digest of the entry's requirement,
	// set when the plan is read with its specifications; an approval that
	// carries another statement digest is stale.
	statement string
}

// ScenarioEvidence lists the planned evidence of one scenario in a v2 plan.
type ScenarioEvidence struct {
	Evidence []EvidenceEntry `json:"evidence"`
}

// LinkagePlan records the planned links of a change: v1 code and test targets,
// or v2 evidence entries per scenario.
type LinkagePlan struct {
	SchemaVersion int               `json:"schemaVersion"`
	ChangeID      string            `json:"changeId"`
	Requirements  map[string]string `json:"requirements"`
	Scenarios     map[string]string `json:"scenarios"`
	// Evidence holds v2 entries by scenario. EvidenceOnly is set for a v2 change
	// plan, where every scenario follows the v2 rules.
	Evidence     map[string][]EvidenceEntry `json:"-"`
	EvidenceOnly bool                       `json:"-"`
	// Source is the repository path the plan was read from.
	Source string `json:"-"`
}

// PlannedEvidence is the report summary of one evidence entry.
type PlannedEvidence struct {
	ID        string `json:"id"`
	Target    string `json:"target,omitempty"`
	Level     string `json:"level"`
	Approval  string `json:"approval"`
	Placement string `json:"placement,omitempty"`
}

// Link describes a resolved or planned relationship between an identity and a repository target.
type Link struct {
	ID              string  `json:"id,omitempty"`
	Annotation      string  `json:"annotation,omitempty"`
	Kind            string  `json:"kind"`
	Path            string  `json:"path,omitempty"`
	Line            int     `json:"line,omitempty"`
	Selector        *string `json:"selector,omitempty"`
	DeclarationLine *int    `json:"declarationLine,omitempty"`
	State           string  `json:"state"`
	Target          *string `json:"target,omitempty"`
	EvidenceID      string  `json:"evidenceId,omitempty"`
	Level           string  `json:"level,omitempty"`
	// EvidenceTarget is the target of a targeted evidence ID; Target stays the
	// planned path of a version 1 plan until 0.2.0.
	EvidenceTarget string `json:"evidenceTarget,omitempty"`
	// Step and Description are the anchor's optional flow metadata.
	Step        *int   `json:"step,omitempty"`
	Description string `json:"description,omitempty"`
}

// ExecutionState separates test execution state from its outcome.
type ExecutionState struct {
	State   string `json:"state"`
	Outcome string `json:"outcome"`
	// Reason says why a stale state is stale.
	Reason *StaleReason `json:"reason,omitempty"`
}

// ScenarioReport is the verification result for one canonical scenario.
type ScenarioReport struct {
	ID        string         `json:"id"`
	Title     string         `json:"title"`
	Source    Source         `json:"source"`
	TestLinks []Link         `json:"testLinks"`
	Linkage   string         `json:"linkage"`
	Execution ExecutionState `json:"execution"`
	// Evidence lists the planned evidence of a scenario under a v2 plan.
	Evidence []PlannedEvidence `json:"evidence,omitempty"`
}

// RequirementReport is the verification result for one canonical requirement.
type RequirementReport struct {
	ID        string           `json:"id"`
	Title     string           `json:"title"`
	Status    string           `json:"status"`
	Source    Source           `json:"source"`
	CodeLinks []Link           `json:"codeLinks"`
	Linkage   string           `json:"linkage"`
	Scenarios []ScenarioReport `json:"scenarios"`
}

// VerifierMetadata identifies the producer of a verification report.
type VerifierMetadata struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

// OpenSpecMetadata identifies the OpenSpec input represented by a report.
type OpenSpecMetadata struct {
	Version  string `json:"version"`
	ChangeID string `json:"changeId"`
}

// RepositoryMetadata captures the repository state covered by verification.
type RepositoryMetadata struct {
	Revision    string `json:"revision"`
	Dirty       bool   `json:"dirty"`
	InputDigest string `json:"inputDigest"`
}

// StageStatus is the result of a verification stage without revision metadata.
type StageStatus struct {
	Status string `json:"status"`
}

// ExecutionStage is the test execution state included in a report.
type ExecutionStage struct {
	Status         string  `json:"status"`
	TestedRevision *string `json:"testedRevision"`
}

// ReviewStage is the human review state included in a report.
type ReviewStage struct {
	Status           string  `json:"status"`
	ReviewedRevision *string `json:"reviewedRevision"`
}

// VerificationStages keeps proposal, linkage, execution, and review states distinct.
type VerificationStages struct {
	Proposal  StageStatus    `json:"proposal"`
	Linkage   StageStatus    `json:"linkage"`
	Execution ExecutionStage `json:"execution"`
	Review    ReviewStage    `json:"review"`
}

// ReportSummary contains aggregate counts for a verification report.
type ReportSummary struct {
	Requirements       int `json:"requirements"`
	Scenarios          int `json:"scenarios"`
	LinkedRequirements int `json:"linkedRequirements"`
	LinkedScenarios    int `json:"linkedScenarios"`
	PassedScenarios    int `json:"passedScenarios"`
	Errors             int `json:"errors"`
	Warnings           int `json:"warnings"`
}

// ReportVerdicts separates the linkage verdict (pass or fail), the execution
// verdict (passed, failed, stale, or not-run), and the overall verdict (pass,
// fail, or incomplete).
type ReportVerdicts struct {
	Linkage   string `json:"linkage"`
	Execution string `json:"execution"`
	Overall   string `json:"overall"`
	// UI is the UI capture verdict, only when the scope has a UI plan.
	UI string `json:"ui,omitempty"`
}

// Report is the deterministic verification result for one OpenSpec change.
type Report struct {
	SchemaVersion string             `json:"schemaVersion"`
	Verifier      VerifierMetadata   `json:"verifier"`
	OpenSpec      OpenSpecMetadata   `json:"openspec"`
	Mode          string             `json:"mode"`
	Repository    RepositoryMetadata `json:"repository"`
	Complete      bool               `json:"complete"`
	// Verdict is the overall verdict, the same as Verdicts.Overall.
	Verdict      string              `json:"verdict"`
	Verdicts     ReportVerdicts      `json:"verdicts"`
	Stages       VerificationStages  `json:"stages"`
	Summary      ReportSummary       `json:"summary"`
	Requirements []RequirementReport `json:"requirements"`
	Diagnostics  []Diagnostic        `json:"diagnostics"`
	// SelectedTargets names the --target selection, and Targets gives the
	// verdicts of every covered target; both only when targets are in use.
	SelectedTargets []string                  `json:"selectedTargets,omitempty"`
	Targets         map[string]ReportVerdicts `json:"targets,omitempty"`
	// UI summarizes the UI captures, only when the scope has a UI plan.
	UI *UiReportSection `json:"ui,omitempty"`
	// matrix is the scenario by target matrix for the human report.
	matrix *TargetMatrix
	// freshness is why the stored executions are stale, for the human report.
	freshness inputFreshness
}

// ScenarioOutcome records the execution outcome associated with a scenario identity.
type ScenarioOutcome struct {
	ID      string `json:"id"`
	Outcome string `json:"outcome"`
	// FailedEvidence names the evidence IDs whose tests did not pass.
	FailedEvidence []string `json:"failedEvidence,omitempty"`
}

// TestExecution records one exact test invocation and the scenarios it covers.
type TestExecution struct {
	Path        string   `json:"path"`
	Selector    *string  `json:"selector"`
	ScenarioIDs []string `json:"scenarioIds"`
	EvidenceIDs []string `json:"evidenceIds,omitempty"`
	Outcome     string   `json:"outcome"`
	Reason      *string  `json:"reason"`
	// InputDigest is the digest of the execution's input set: its own
	// reachable files, or the repository input set when widened.
	InputDigest string `json:"inputDigest"`
	// Seeds are the files the input set was computed from besides the test
	// file, EndToEnd whether the test reaches the product through its entry
	// point, and Widened why it uses the repository input set.
	Seeds    []string        `json:"seeds,omitempty"`
	EndToEnd bool            `json:"endToEnd,omitempty"`
	Widened  []InputWidening `json:"widened,omitempty"`
	// TestedRevision is the repository revision the test ran at.
	TestedRevision string `json:"testedRevision,omitempty"`
	// Attachments are the attachment files a test runner reported for the
	// test, such as Playwright recordings; never their content.
	Attachments []TestAttachment `json:"attachments,omitempty"`
}

// TestAttachment is an attachment file a test runner reported, relative to
// the repository root.
//
// With artifact storage configured, Digest and Bytes record the file as the
// run's report named it, and Remote where Stele stored it.
type TestAttachment struct {
	Name        string          `json:"name"`
	ContentType string          `json:"contentType,omitempty"`
	Path        string          `json:"path"`
	Digest      string          `json:"digest,omitempty"`
	Bytes       int64           `json:"bytes,omitempty"`
	Remote      *ArtifactRemote `json:"remote,omitempty"`
}

// ArtifactRemote is where an artifact's object is known to exist: never a
// time, a link, or a credential. Only Stele writes it.
type ArtifactRemote struct {
	Endpoint string `json:"endpoint"`
	Bucket   string `json:"bucket"`
	Key      string `json:"key"`
}

// Evidence is the deterministic execution manifest consumed by verification.
type Evidence struct {
	SchemaVersion  int               `json:"schemaVersion"`
	Runner         string            `json:"runner"`
	TestedRevision string            `json:"testedRevision"`
	InputDigest    string            `json:"inputDigest"`
	Outcome        string            `json:"outcome"`
	Scenarios      []ScenarioOutcome `json:"scenarios"`
	Executions     []TestExecution   `json:"executions"`
	// LanguageAdapters are the language adapters that analyzed the run.
	LanguageAdapters []EvidenceLanguageAdapter `json:"languageAdapters"`
	// InputSets are the input sets the executions use, by digest.
	InputSets []InputSet `json:"inputSets,omitempty"`
}

// IdentityInsertion is one Verification-ID that was inserted or, when checking, is missing.
type IdentityInsertion struct {
	ID     string `json:"id"`
	Kind   string `json:"kind"`
	Title  string `json:"title"`
	Path   string `json:"path"`
	Line   int    `json:"line"`
	Origin string `json:"origin"`
}

// IdentityResult reports the Verification-IDs assigned to a change's delta specs.
type IdentityResult struct {
	SchemaVersion int                 `json:"schemaVersion"`
	ChangeID      string              `json:"changeId"`
	Mode          string              `json:"mode"`
	Verdict       string              `json:"verdict"`
	Insertions    []IdentityInsertion `json:"insertions"`
	Annotations   []AnnotationFile    `json:"annotations"`
}

// Config selects the adapter and default OpenSpec change for a project.
type Config struct {
	SchemaVersion int    `json:"schemaVersion"`
	Adapter       string `json:"adapter"`
	Change        string `json:"change,omitempty"`
	// UnannotatedSpecs is warn or error; empty means the release default.
	UnannotatedSpecs string `json:"unannotatedSpecs,omitempty"`
	// Targets maps each target name to its definition.
	Targets map[string]json.RawMessage `json:"targets,omitempty"`
	// UI is the optional UI verification configuration.
	UI json.RawMessage `json:"ui,omitempty"`
	// Runners is the optional ordered test-runner configuration.
	Runners json.RawMessage `json:"runners,omitempty"`
	// Languages maps language adapter names to their entries.
	Languages json.RawMessage `json:"languages,omitempty"`
	// Approval is the optional approval policy.
	Approval json.RawMessage `json:"approval,omitempty"`
	// ApprovalPolicy is the optional policy that decides which plans an agent
	// or Stele may approve.
	ApprovalPolicy json.RawMessage `json:"approvalPolicy,omitempty"`
	// Inputs declares input files of test files.
	Inputs json.RawMessage `json:"inputs,omitempty"`
	// Execution sets how many batches may run at once.
	Execution json.RawMessage `json:"execution,omitempty"`
	// Review is the optional review configuration, such as remote people.
	Review json.RawMessage `json:"review,omitempty"`
	// ArtifactStorage is the optional S3-compatible artifact storage.
	ArtifactStorage json.RawMessage `json:"artifactStorage,omitempty"`
	// Advisory is the optional advisory command configuration.
	Advisory json.RawMessage `json:"advisory,omitempty"`
	// Sources is the source registry, and RequireSources the policy for
	// behavior without a source reference.
	Sources        json.RawMessage `json:"sources,omitempty"`
	RequireSources string          `json:"requireSources,omitempty"`
	// Agents is the optional agent coordination configuration.
	Agents json.RawMessage `json:"agents,omitempty"`
	// GitHub selects what `stele github publish` publishes.
	GitHub json.RawMessage `json:"github,omitempty"`
	// RepositoryPlans sets where Stele creates the worktrees it opens plans in.
	RepositoryPlans json.RawMessage `json:"repositoryPlans,omitempty"`
	// DecisionKeys pins the ed25519 public keys whose proofs `stele decide`
	// accepts.
	DecisionKeys json.RawMessage `json:"decisionKeys,omitempty"`
}
