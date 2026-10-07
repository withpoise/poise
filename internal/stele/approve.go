package stele

import (
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"
)

var (
	standardInput   io.Reader = os.Stdin
	inputIsTerminal           = stdinIsTerminal
	gitUserName               = configuredGitUserName
	gitUserEmail              = configuredGitUserEmail
	approvalDate              = func() string { return time.Now().Format(time.DateOnly) }
	writePlanFile             = writeJSON
)

// PlanApprovalResult names the entries decided by one approval request and
// the decisions it recorded.
type PlanApprovalResult struct {
	Approved  []string
	Rejected  []string
	Skipped   []string
	Decisions []PlanDecision
	// StartImplementation is the start intent the approval's plan.approved
	// event recorded, false when it wrote none.
	StartImplementation bool
	// Repeated is the decision that already holds the request's RequestRef,
	// when the request records nothing for that reason.
	Repeated *PlanDecision
}

type approvalResult = PlanApprovalResult

// planDocument is one v2 plan file together with the scenarios it plans.
type planDocument struct {
	path string
	file evidencePlanFile
}

// pendingEntry is an unapproved or stale evidence entry awaiting a decision.
type pendingEntry struct {
	document *planDocument
	scenario Scenario
	index    int
	state    string
}

// evidence returns the plan entry a pending entry refers to.
func (entry pendingEntry) evidence() *EvidenceEntry {
	return &entry.document.file.Scenarios[entry.scenario.ID].Evidence[entry.index]
}

// approvalDocuments are the v2 plans of a scope with the scenarios and
// requirements they may approve.
type approvalDocuments struct {
	documents    []*planDocument
	scenarios    map[string]Scenario
	requirements map[string]Requirement
	// requirementOf maps a scenario ID to its requirement ID, capabilityOf to
	// the capability of its specification, and order lists the requirement
	// IDs in specification order.
	requirementOf map[string]string
	capabilityOf  map[string]string
	order         []string
}

// decisionFilters narrow the entries a decision selects.
type decisionFilters struct {
	evidence     []string
	scenarios    []string
	requirements []string
	levels       []string
	capabilities []string
	targets      []string
}

// selects reports whether the filters select an entry of a scenario.
//
// @implements req.planapproval.524b803089d8
func (filters decisionFilters) selects(loaded approvalDocuments, scenarioID string, entry EvidenceEntry) bool {
	return (len(filters.evidence) == 0 || slices.Contains(filters.evidence, entry.ID)) &&
		(len(filters.scenarios) == 0 || slices.Contains(filters.scenarios, scenarioID)) &&
		(len(filters.requirements) == 0 || slices.Contains(filters.requirements, loaded.requirementOf[scenarioID])) &&
		(len(filters.levels) == 0 || slices.Contains(filters.levels, entry.Level)) &&
		(len(filters.capabilities) == 0 || slices.ContainsFunc(filters.capabilities, func(name string) bool {
			return capabilityAtOrBelow(loaded.capabilityOf[scenarioID], name)
		})) &&
		(len(filters.targets) == 0 || slices.Contains(filters.targets, entry.Target))
}

// capabilityAtOrBelow reports whether a capability is the named one or lies
// below it on a path segment boundary.
func capabilityAtOrBelow(capability, name string) bool {
	return capability == name || strings.HasPrefix(capability, name+"/")
}

// checkSelectionNames refuses a capability or target that the scope's plans
// do not have, so a mistyped selection never reads as nothing to decide.
//
// @implements req.planapproval.524b803089d8
func checkSelectionNames(loaded approvalDocuments, filters decisionFilters) error {
	for _, name := range filters.capabilities {
		if !slices.ContainsFunc(slices.Collect(maps.Values(loaded.capabilityOf)), func(capability string) bool {
			return capabilityAtOrBelow(capability, name)
		}) {
			return fmt.Errorf("capability %q is not part of this scope", name)
		}
	}
	targets := map[string]bool{}
	for _, document := range loaded.documents {
		for _, planned := range document.file.Scenarios {
			for _, entry := range planned.Evidence {
				targets[entry.Target] = true
			}
		}
	}
	for _, name := range filters.targets {
		if !targets[name] {
			return fmt.Errorf("target %q has no planned evidence in this scope", name)
		}
	}
	return nil
}

// stdinIsTerminal reports whether standard input is a terminal a person is
// typing at. A character device is not enough: /dev/null is one, and an agent
// could run `stele approve --all --yes < /dev/null` as an "interactive" human.
func stdinIsTerminal() bool {
	return fileIsTerminal(os.Stdin)
}

func configuredGitUserName(root string) string {
	return configuredGitValue(root, "user.name")
}

func configuredGitUserEmail(root string) string {
	return configuredGitValue(root, "user.email")
}

func configuredGitValue(root, key string) string {
	command := exec.Command("git", "config", key)
	command.Dir = root
	output, _ := command.Output()
	return strings.TrimSpace(string(output))
}

// gitIdentity is the person at a terminal or in the local browser review: the
// name `--by` or the browser names, otherwise Git's user.name, and Git's
// user.email only when the name is the Git user's own. A name given
// explicitly that is not Git's reads no email.
//
// @implements req.revieweridentity.a280f1d17867
func gitIdentity(root, named string) (string, string) {
	named = strings.TrimSpace(named)
	gitName := gitUserName(root)
	if named != "" && named != gitName {
		return named, ""
	}
	if gitName == "" {
		return "", ""
	}
	return gitName, gitUserEmail(root)
}

// PlanApprovalRequest is the one plan decision mutation of Stele's approval
// surfaces: the command line, the MCP tool, and the local review host. It
// names the digest of the review the reviewer saw and the entries decided:
// explicit IDs to approve, or with AllShown every pending or stale entry of
// that review the filters select, and optionally IDs to reject or skip.
type PlanApprovalRequest struct {
	Root        string
	Review      ReviewRequest
	EvidenceIDs []string
	AllShown    bool
	Skip        []string
	Reject      []string
	// Levels, RequirementIDs, ScenarioIDs, EvidenceFilter, Capabilities, and
	// Targets narrow the entries the decision selects.
	Levels         []string
	RequirementIDs []string
	ScenarioIDs    []string
	EvidenceFilter []string
	Capabilities   []string
	Targets        []string
	Approver       string
	// Email is the approver's email where the surface knows it.
	Email string
	Date  string
	// Via is how the decision is made: ui, cli, or agent-confirmed.
	Via string
	// Agent marks a request made on a path an agent can take, which does not
	// show that a person made it: an MCP tool call, or `stele decide` without
	// a proof. The human-only policy refuses it, whatever Via it records.
	Agent bool
	// Unattended marks a request made without a person at a terminal or in a
	// review UI: an MCP tool call, or a command line without an interactive
	// terminal. The approval policy gates it like an agent's confirmation.
	Unattended bool
	// RequestRef is a service's reference for its own request; a decision
	// that has one is recorded once. Proof is the optional proof the
	// decision was recorded with.
	RequestRef     string
	Proof          *DecisionProof
	ExpectedDigest string
	Note           string
	// StartImplementation is the approval's own choice whether an agent may
	// start implementing; nil leaves it to the project default.
	StartImplementation *bool
	// Statements are joint decisions, each about one whole requirement and
	// every evidence entry under it. A request with statements names no
	// evidence IDs, skips, or filters.
	Statements []StatementDecision
}

// ApprovePlanEntries records one decision about the selected pending or stale
// entries of the displayed review, or changes nothing when the review is
// stale, a named entry is not selectable, or the provenance is refused. It
// appends the decision to the approval log beside each plan it decides, then
// writes the approvals, each naming its decision.
//
// @implements req.verificationstrategy.c09342159cf0
// @implements req.planapproval.0c97d5755ec9
func ApprovePlanEntries(request PlanApprovalRequest) (PlanApprovalResult, error) {
	if err := validatePlanApprovalRequest(request); err != nil {
		return approvalResult{}, err
	}
	release, err := lockProjectMutations(request.Root)
	if err != nil {
		return approvalResult{}, err
	}
	defer release()
	current, err := ComposeReviewSnapshot(request.Root, request.Review)
	if err != nil {
		return approvalResult{}, err
	}
	files := request.Review.files
	if files == nil {
		files = diskFiles{}
	}
	if request.agentPath() && projectApprovalPolicy(files, request.Root).humanOnly() {
		return approvalResult{}, errHumanApprovalRequired
	}
	if repeated, err := repeatedRequest(request, current, files); err != nil || repeated != nil {
		result := emptyApprovalResult()
		result.Repeated = repeated
		return result, err
	}
	if request.ExpectedDigest == "" || request.ExpectedDigest != current.Digest {
		return approvalResult{}, &ReviewConflict{CurrentDigest: current.Digest}
	}
	scope, err := reviewVerificationScope(request.Root, files, current.Scope)
	if err != nil {
		return approvalResult{}, err
	}
	loaded, err := loadApprovalDocuments(request.Root, scope)
	if err != nil {
		return approvalResult{}, err
	}
	filters := decisionFilters{
		evidence: request.EvidenceFilter, scenarios: request.ScenarioIDs, requirements: request.RequirementIDs,
		levels: request.Levels, capabilities: request.Capabilities, targets: request.Targets,
	}
	if err := checkSelectionNames(loaded, filters); err != nil {
		return approvalResult{}, err
	}
	allowedBy, err := policyGate(request, scope, loaded)
	if err != nil {
		return approvalResult{}, err
	}
	var candidates []pendingEntry
	var outcomes map[string]string
	var joint *jointDecision
	if len(request.Statements) > 0 {
		candidates, outcomes, joint, err = statementOutcomes(request, current, scope, loaded)
	} else {
		candidates = decisionCandidates(loaded, approvableEvidence(current), filters)
		outcomes, err = decisionOutcomes(request, current, candidates)
	}
	if err != nil {
		return approvalResult{}, err
	}
	if request.Date == "" {
		request.Date = approvalDate()
	}
	decision := PlanDecision{
		Reviewer: strings.TrimSpace(request.Approver), Email: strings.TrimSpace(request.Email),
		Date: request.Date, Via: request.Via, RequestRef: request.RequestRef, Proof: request.Proof,
		Revision: current.Revision, Scope: current.Scope, Selection: current.Selection,
		ReviewDigest: current.Digest, Note: strings.TrimSpace(request.Note), Policy: allowedBy,
	}
	result, err := writePlanDecision(files, candidates, outcomes, decision, joint)
	if err != nil || current.Scope.Kind != "change" || len(result.Decisions) == 0 {
		return result, err
	}
	result.StartImplementation, err = recordPlanEvents(request, current, result)
	return result, err
}

// agentPath reports whether the request is made on a path an agent can take:
// a confirmation given in conversation, or an MCP tool call. The human-only
// policy refuses these paths by the surface, not by the recorded provenance.
//
// @implements req.revieweridentity.c4b102a0cec0
func (request PlanApprovalRequest) agentPath() bool {
	return agentPath(request.Via, request.Agent)
}

// agentPath is whether a decision made with a provenance on a path is one an
// agent can make.
func agentPath(via string, agent bool) bool {
	return agent || via == viaAgentConfirmed || via == viaPolicy
}

// repeatedRequest finds the decision that already holds the request's
// reference in the approval logs of the plans of the scope, so a second
// application of the same request records nothing.
//
// @implements req.revieweridentity.a086bc7dd8dd
func repeatedRequest(request PlanApprovalRequest, current ReviewSnapshotV1, files repoFiles) (*PlanDecision, error) {
	if request.RequestRef == "" {
		return nil, nil
	}
	scope, err := reviewVerificationScope(request.Root, files, current.Scope)
	if err != nil {
		return nil, err
	}
	for _, path := range scope.spec().PlanPaths(request.Root, scope) {
		log, err := readApprovalLog(files, approvalLogPath(path))
		if err != nil {
			return nil, err
		}
		for _, decision := range log.Decisions {
			if decision.RequestRef == request.RequestRef {
				return &decision, nil
			}
		}
	}
	return nil, nil
}

// validatePlanApprovalRequest checks a request before any file is read.
func validatePlanApprovalRequest(request PlanApprovalRequest) error {
	if err := validateReviewer(request.Approver); err != nil {
		return err
	}
	if !recordableProvenance(request.Via) {
		return fmt.Errorf("unsupported plan approval provenance %q; use %s", request.Via,
			strings.Join(provenanceNames(false), ", "))
	}
	if request.Via == viaPolicy && (request.Approver != policyReviewer || request.Email != "") {
		return fmt.Errorf("an approval by the policy is recorded as %q, with no email", policyReviewer)
	}
	if len(request.Statements) > 0 {
		return validateStatementRequest(request)
	}
	if !request.AllShown && len(request.EvidenceIDs) == 0 && len(request.Reject) == 0 {
		return errors.New("at least one evidence entry or statement is required")
	}
	for _, level := range request.Levels {
		if !slices.Contains(evidenceLevels, level) {
			return fmt.Errorf("unknown level %q; use unit, integration, or e2e", level)
		}
	}
	return nil
}

// decisionOutcomes assigns an outcome to each decided entry. Every named ID
// must be a selected pending entry of the displayed review, named once.
func decisionOutcomes(
	request PlanApprovalRequest,
	current ReviewSnapshotV1,
	candidates []pendingEntry,
) (map[string]string, error) {
	approvable := approvableEvidence(current)
	selectable := make(map[string]bool, len(candidates))
	for _, candidate := range candidates {
		selectable[candidate.evidence().ID] = true
	}
	outcomes := make(map[string]string)
	named := []struct {
		ids     []string
		outcome string
	}{
		{request.EvidenceIDs, outcomeApproved}, {request.Reject, outcomeRejected}, {request.Skip, outcomeSkipped},
	}
	for _, group := range named {
		for _, id := range group.ids {
			switch {
			case !slices.Contains(approvable, id):
				return nil, fmt.Errorf("evidence entry %q is not a pending entry of the displayed review", id)
			case !selectable[id]:
				return nil, fmt.Errorf("evidence entry %q is not selected by this decision", id)
			case outcomes[id] != "":
				return nil, fmt.Errorf("evidence entry %q is repeated", id)
			}
			outcomes[id] = group.outcome
		}
	}
	if request.AllShown {
		for _, candidate := range candidates {
			if id := candidate.evidence().ID; outcomes[id] == "" {
				outcomes[id] = outcomeApproved
			}
		}
	}
	return outcomes, nil
}

// emptyApprovalResult decides nothing.
func emptyApprovalResult() PlanApprovalResult {
	return approvalResult{Approved: []string{}, Rejected: []string{}, Skipped: []string{}, Decisions: []PlanDecision{}}
}

// decidedDocuments groups the decided entries by plan document, in order,
// and names them by outcome in the result.
func decidedDocuments(
	candidates []pendingEntry,
	outcomes map[string]string,
	result *PlanApprovalResult,
) ([]*planDocument, map[*planDocument][]pendingEntry) {
	byDocument := make(map[*planDocument][]pendingEntry)
	order := make([]*planDocument, 0)
	lists := map[string]*[]string{
		outcomeApproved: &result.Approved, outcomeRejected: &result.Rejected, outcomeSkipped: &result.Skipped,
	}
	for _, candidate := range candidates {
		id := candidate.evidence().ID
		list, decided := lists[outcomes[id]]
		if !decided {
			continue
		}
		if _, seen := byDocument[candidate.document]; !seen {
			order = append(order, candidate.document)
		}
		byDocument[candidate.document] = append(byDocument[candidate.document], candidate)
		*list = append(*list, id)
	}
	return order, byDocument
}

// writePlanDecision writes one decision per plan document it decides: first the
// approval logs, then the approvals. A decision without an approval or a
// rejection writes nothing. A joint decision also records its statements and
// binds or withdraws the approvals of their entries. It writes only the
// approval logs and the plans: no test runs and no review record is written.
//
// @implements req.statementapproval.4f867ecdb4e1
func writePlanDecision(
	files repoFiles,
	candidates []pendingEntry,
	outcomes map[string]string,
	template PlanDecision,
	joint *jointDecision,
) (PlanApprovalResult, error) {
	result := emptyApprovalResult()
	order, byDocument := decidedDocuments(candidates, outcomes, &result)
	if len(result.Approved) == 0 && len(result.Rejected) == 0 {
		return emptyApprovalResult(), nil
	}
	logs := make([]ApprovalLog, len(order))
	for index, document := range order {
		log, err := readApprovalLog(files, approvalLogPath(document.path))
		if err != nil {
			return emptyApprovalResult(), err
		}
		decision := documentDecision(joint.template(template), byDocument[document], outcomes)
		log.Decisions = append(log.Decisions, decision)
		stampLogVersion(&log)
		logs[index] = log
		result.Decisions = append(result.Decisions, decision)
	}
	for index, document := range order {
		if err := writeApprovalLogFile(approvalLogPath(document.path), logs[index]); err != nil {
			return result, err
		}
	}
	for index, document := range order {
		applyApprovals(byDocument[document], outcomes, template, result.Decisions[index].ID, joint)
		if err := writePlanFile(document.path, document.file); err != nil {
			return result, err
		}
	}
	return result, nil
}

// applyApprovals records the approvals of one decision in its plan. A joint
// approval also carries its statement digest, and a joint rejection withdraws
// the entry's approval.
//
// @implements req.statementapproval.3e9fcb0ed0e5
// @implements req.statementapproval.87fb56ea4d85
func applyApprovals(
	entries []pendingEntry,
	outcomes map[string]string,
	template PlanDecision,
	decision string,
	joint *jointDecision,
) {
	for _, entry := range entries {
		evidence := entry.evidence()
		switch {
		case outcomes[evidence.ID] == outcomeRejected && joint != nil:
			evidence.Approval = nil
		case outcomes[evidence.ID] == outcomeApproved:
			evidence.Approval = &EvidenceApproval{
				Approver: template.Reviewer, Date: template.Date, Digest: evidenceDigest(entry.scenario, *evidence),
				Via: template.Via, Revision: template.Revision, Decision: decision,
				StatementDigest: joint.digestOf(evidence.ID),
			}
			evidence.approvalRefused = false
		}
	}
}

// documentDecision builds the decision about one plan's entries, with the
// content the reviewer saw and its content-digest ID.
func documentDecision(template PlanDecision, entries []pendingEntry, outcomes map[string]string) PlanDecision {
	decision := template
	decision.Entries = make([]DecidedEntry, 0, len(entries))
	decision.Scenarios = make(map[string]string)
	for _, entry := range entries {
		evidence := entry.evidence()
		decision.Entries = append(decision.Entries, DecidedEntry{
			ID: evidence.ID, Outcome: outcomes[evidence.ID], Digest: evidenceDigest(entry.scenario, *evidence),
			Scenario: entry.scenario.ID, Level: evidence.Level, Target: evidence.Target, Rationale: evidence.Rationale,
		})
		decision.Scenarios[entry.scenario.ID] = normalizedScenarioText(entry.scenario)
	}
	decision.ID = decisionID(decision)
	return decision
}

// loadApprovalDocuments reads the v2 plans of a scope and the scenarios and
// requirements they may approve. In a change of a human-only project,
// approvals recorded by an agent count as unapproved.
func loadApprovalDocuments(root string, scope verificationScope) (approvalDocuments, error) {
	if err := requireScopeSpecs(root, scope); err != nil {
		return approvalDocuments{}, err
	}
	parsed, err := parseScopeSpecs(root, scope)
	if err != nil {
		return approvalDocuments{}, err
	}
	loaded := approvalDocuments{
		scenarios: map[string]Scenario{}, requirements: map[string]Requirement{}, requirementOf: map[string]string{},
		capabilityOf: map[string]string{},
	}
	for _, requirement := range parsed.Requirements {
		loaded.requirements[requirement.ID] = requirement
		loaded.order = append(loaded.order, requirement.ID)
		for _, scenario := range requirement.Scenarios {
			loaded.scenarios[scenario.ID] = scenario
			loaded.requirementOf[scenario.ID] = requirement.ID
			loaded.capabilityOf[scenario.ID] = scope.spec().Capability(scope, scenario.Source.Path)
		}
	}
	humanOnly := !scope.currentSpecs && projectApprovalPolicy(scope.files(), root).humanOnly()
	for _, path := range scope.spec().PlanPaths(root, scope) {
		if !scope.files().isFile(path) {
			continue
		}
		document, err := readPlanDocumentFrom(scope.files(), path, scope.currentSpecs)
		if err != nil {
			return approvalDocuments{}, err
		}
		if document == nil {
			continue
		}
		evidence := map[string][]EvidenceEntry{}
		for id, scenario := range document.file.Scenarios {
			evidence[id] = scenario.Evidence
		}
		if humanOnly {
			refuseAgentApprovals(evidence)
		}
		markPolicyNotMet(root, scope, evidence)
		markPlanStatements(root, scope, parsed, path, evidence)
		loaded.documents = append(loaded.documents, document)
	}
	if len(loaded.documents) == 0 {
		return approvalDocuments{}, errors.New(
			"no v2 linkage plan found; write one with the stele-plan skill or run stele plan migrate",
		)
	}
	return loaded, nil
}

// markPlanStatements marks a plan's entries with their requirements' current
// statement digests: a change's against its delta specifications, an
// archived plan's against the delta specifications archived with it.
func markPlanStatements(
	root string,
	scope verificationScope,
	parsed ParsedSpecs,
	path string,
	evidence map[string][]EvidenceEntry,
) {
	if scope.currentSpecs {
		markSpecStatements(archivedSpecs(scope, root, path), evidence)
		return
	}
	markStatementDigests(parsed.Requirements, evidence)
}

func readPlanDocumentFrom(files repoFiles, path string, skipV1 bool) (*planDocument, error) {
	plan, err := readLinkagePlanFrom(files, path)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", filepath.ToSlash(path), err)
	}
	if plan.SchemaVersion != evidencePlanVersion {
		if skipV1 {
			return nil, nil
		}
		return nil, fmt.Errorf("%s uses schema version 1; run stele plan migrate first", filepath.ToSlash(path))
	}
	document := &planDocument{path: path, file: evidencePlanFile{
		SchemaVersion: evidencePlanVersion,
		ChangeID:      plan.ChangeID,
		Scenarios:     map[string]ScenarioEvidence{},
	}}
	for id, entries := range plan.Evidence {
		document.file.Scenarios[id] = ScenarioEvidence{Evidence: entries}
	}
	return document, nil
}

// decisionCandidates lists, in a stable order, the valid unapproved and stale
// entries of declared scenarios that the displayed review offers for approval
// and the filters select.
func decisionCandidates(loaded approvalDocuments, approvable []string, filters decisionFilters) []pendingEntry {
	candidates := make([]pendingEntry, 0)
	for _, document := range loaded.documents {
		ids := make([]string, 0, len(document.file.Scenarios))
		for id := range document.file.Scenarios {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		for _, id := range ids {
			scenario, declared := loaded.scenarios[id]
			if !declared {
				continue
			}
			for index, entry := range document.file.Scenarios[id].Evidence {
				state := approvalState(scenario, entry)
				if state == "approved" || evidenceEntryProblem(scenario, entry, map[string]bool{}) != "" ||
					!slices.Contains(approvable, entry.ID) || !filters.selects(loaded, id, entry) {
					continue
				}
				candidates = append(candidates, pendingEntry{
					document: document, scenario: scenario, index: index, state: state,
				})
			}
		}
	}
	return candidates
}
