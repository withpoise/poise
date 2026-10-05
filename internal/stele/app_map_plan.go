package stele

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

const (
	appMapPlanVersion = 1
	appMapPlanFile    = "openspec/app-map/plan.json"
	// decisionKindMap marks an app map plan decision in the approval log
	// beside the plan.
	decisionKindMap = "app-map"
)

// The kinds of plan entry, the actions of an app entry, and who proposed it.
const (
	planKindApp     = "app"
	planKindJourney = "journey"
	planKindEntry   = "entry"
)

var (
	planKinds      = []string{planKindApp, planKindJourney, planKindEntry}
	planActions    = []string{"declare", "exclude"}
	planProposers  = []string{"agent", "human"}
	planKindFields = map[string][]string{planKindApp: {"path", "id", "title", "action"}, planKindJourney: {
		"id",
		"title", "category", "links", "target",
	}, planKindEntry: {"app", "screen", "target"}}
	errPlanStale = errors.New("the proposals changed since the review digest was shown; " +
		"run stele ui map approve --show again")
	errPlanNothing  = errors.New("there is nothing to approve: every entry of the app map plan is approved")
	errPlanApprover = errors.New("no approver: set git config user.name or pass --by NAME")
)

// AppMapPlanApproval records a person's approval of one plan entry: who,
// when, and the digest of the entry's canonical content, which makes the
// approval stale when the entry changes.
type AppMapPlanApproval struct {
	Approver string `json:"approver"`
	Date     string `json:"date"`
	Digest   string `json:"digest"`
	Via      string `json:"via"`
	Revision string `json:"revision,omitempty"`
	Decision string `json:"decision,omitempty"`
}

// AppMapPlanEntry is one proposal of the app map plan. An `app` entry declares
// or excludes a capability folder as an app, a `journey` entry names a
// recorded flow as a key journey, and an `entry` names the screen at which an
// app is entered. The fields are those of the kind; the others stay empty.
type AppMapPlanEntry struct {
	Kind       string              `json:"kind"`
	ProposedBy string              `json:"proposedBy"`
	Path       string              `json:"path,omitempty"`
	ID         string              `json:"id,omitempty"`
	Title      string              `json:"title,omitempty"`
	Action     string              `json:"action,omitempty"`
	Category   string              `json:"category,omitempty"`
	Links      []string            `json:"links,omitempty"`
	App        string              `json:"app,omitempty"`
	Screen     string              `json:"screen,omitempty"`
	Target     string              `json:"target,omitempty"`
	Approval   *AppMapPlanApproval `json:"approval,omitempty"`
}

// AppMapPlanV1 is openspec/app-map/plan.json: the apps, key journeys, and
// entry screens that an agent or a person proposes and a human approves.
type AppMapPlanV1 struct {
	SchemaVersion int               `json:"schemaVersion"`
	Entries       []AppMapPlanEntry `json:"entries"`
}

// key is the identity of an entry within the plan.
func (entry AppMapPlanEntry) key() string {
	switch entry.Kind {
	case planKindApp:
		return "app:" + entry.Path
	case planKindJourney:
		return "journey:" + entry.ID + entry.targetSuffix()
	}
	return "entry:" + entry.App + ":" + entry.Screen + entry.targetSuffix()
}

// targetSuffix names the target of an entry in its identity, so an entry for
// each target is its own; an entry without a target has none.
func (entry AppMapPlanEntry) targetSuffix() string {
	return choose(entry.Target == "", "", "@"+entry.Target)
}

// digest is the digest of an entry's canonical content, without its approval.
func (entry AppMapPlanEntry) digest() string {
	entry.Approval = nil
	// An entry is strings and a slice of strings; marshaling cannot fail.
	content, _ := json.Marshal(entry)
	return contentDigest(content)
}

// setFields names the fields of an entry that have a value.
func (entry AppMapPlanEntry) setFields() []string {
	set := make([]string, 0)
	for name, present := range map[string]bool{
		"path": entry.Path != "", "id": entry.ID != "", "title": entry.Title != "", "action": entry.Action != "",
		"category": entry.Category != "", "links": len(entry.Links) > 0, "app": entry.App != "",
		"screen": entry.Screen != "", "target": entry.Target != "",
	} {
		if present {
			set = append(set, name)
		}
	}
	slices.Sort(set)
	return set
}

// problem explains why an entry breaks the plan format, or returns "".
func (entry AppMapPlanEntry) problem() string {
	allowed, known := planKindFields[entry.Kind]
	switch {
	case !known:
		return fmt.Sprintf("the entry kind %q is not one of %s", entry.Kind, strings.Join(planKinds, ", "))
	case !slices.Contains(planProposers, entry.ProposedBy):
		return fmt.Sprintf("%s: proposedBy must be agent or human", entry.key())
	}
	for _, name := range entry.setFields() {
		if !slices.Contains(allowed, name) {
			return fmt.Sprintf("%s: a %s entry has no field %q", entry.key(), entry.Kind, name)
		}
	}
	if entry.Target != "" && !targetNamePattern.MatchString(entry.Target) {
		return fmt.Sprintf("%s: the target %q is not a target name", entry.key(), entry.Target)
	}
	switch entry.Kind {
	case planKindApp:
		return entry.appProblem()
	case planKindJourney:
		return entry.journeyProblem()
	}
	if !uiKeyPattern.MatchString(entry.App) || !uiKeyPattern.MatchString(entry.Screen) {
		return fmt.Sprintf("%s: an entry names an app id and a screen id of lowercase letters, digits, and hyphens",
			entry.key())
	}
	return ""
}

func (entry AppMapPlanEntry) appProblem() string {
	if problem := appsPathProblem(entry.Path); problem != "" {
		return fmt.Sprintf("%s: %s", entry.key(), problem)
	}
	if entry.ID != "" && !uiKeyPattern.MatchString(entry.ID) {
		return fmt.Sprintf("%s: the app id %q must use lowercase letters, digits, and hyphens", entry.key(), entry.ID)
	}
	if !slices.Contains(planActions, entry.Action) {
		return fmt.Sprintf("%s: the action must be declare or exclude", entry.key())
	}
	return ""
}

func (entry AppMapPlanEntry) journeyProblem() string {
	switch {
	case !uiKeyPattern.MatchString(entry.ID) || strings.TrimSpace(entry.Title) == "":
		return fmt.Sprintf("%s: a journey names a recorded flow id and a title", entry.key())
	case entry.Category != "" && !uiKeyPattern.MatchString(entry.Category):
		return fmt.Sprintf("%s: the category %q must use lowercase letters, digits, and hyphens", entry.key(),
			entry.Category)
	}
	for _, link := range entry.Links {
		if !behaviorIdentityPattern.MatchString(link) {
			return fmt.Sprintf("%s: %q is not a requirement or scenario ID", entry.key(), link)
		}
	}
	return ""
}

// The approval states of a plan entry.
const (
	planApproved = "approved"
	planStale    = "stale"
	planPending  = "pending"
)

// plannedEntry is a plan entry with its identity, digest, and approval state.
type plannedEntry struct {
	entry  AppMapPlanEntry
	key    string
	digest string
	state  string
}

// appMapPlanLoad is the plan found in the repository: its entries in
// canonical order with their approval states, and what is wrong with it.
type appMapPlanLoad struct {
	present  bool
	plan     AppMapPlanV1
	entries  []plannedEntry
	problems []string
}

// planState judges an entry's approval.
func planState(entry AppMapPlanEntry) string {
	switch {
	case entry.Approval == nil:
		return planPending
	case entry.Approval.Digest == entry.digest():
		return planApproved
	}
	return planStale
}

// parseAppMapPlan reads a plan: strictly decoded, with every entry checked. A
// plan with a problem applies none of its entries.
//
// @implements req.appmap.5bf3c86e5678
func parseAppMapPlan(content []byte, known map[string]appMapLink) appMapPlanLoad {
	load := appMapPlanLoad{present: true}
	if err := decodeStrict(content, &load.plan); err != nil {
		load.problems = append(load.problems, "the plan is invalid: "+jsonProblem(err))
		return load
	}
	if load.plan.SchemaVersion != appMapPlanVersion {
		load.problems = append(load.problems, fmt.Sprintf("schemaVersion %d is not supported", load.plan.SchemaVersion))
		return load
	}
	seen := make(map[string]bool)
	for _, entry := range load.plan.Entries {
		if problem := entry.problem(); problem != "" {
			load.problems = append(load.problems, problem)
			continue
		}
		if seen[entry.key()] {
			load.problems = append(load.problems, fmt.Sprintf("%s appears twice", entry.key()))
		}
		seen[entry.key()] = true
		for _, link := range entry.Links {
			if _, found := known[link]; !found {
				load.problems = append(load.problems, fmt.Sprintf("%s: %s is no requirement or scenario of the "+
					"current specifications", entry.key(), link))
			}
		}
	}
	if len(load.problems) > 0 {
		return load
	}
	for _, entry := range load.plan.Entries {
		load.entries = append(load.entries, plannedEntry{
			entry: entry, key: entry.key(), digest: entry.digest(), state: planState(entry),
		})
	}
	slices.SortFunc(load.entries, func(left, right plannedEntry) int {
		if rank := slices.Index(planKinds, left.entry.Kind) - slices.Index(planKinds, right.entry.Kind); rank != 0 {
			return rank
		}
		return strings.Compare(left.key, right.key)
	})
	return load
}

// loadAppMapPlan reads the plan of the project, or reports it absent.
func loadAppMapPlan(files repoFiles, root string, known map[string]appMapLink) appMapPlanLoad {
	content, err := files.readFile(filepath.Join(root, filepath.FromSlash(appMapPlanFile)))
	if errors.Is(err, os.ErrNotExist) {
		return appMapPlanLoad{}
	}
	if err != nil {
		return appMapPlanLoad{present: true, problems: []string{"the plan cannot be read: " + err.Error()}}
	}
	return parseAppMapPlan(content, known)
}

// appEntries lists the `app` entries as the identification of apps takes them.
func (load appMapPlanLoad) appEntries() []appMapPlanApp {
	apps := make([]appMapPlanApp, 0)
	for _, planned := range load.entries {
		if planned.entry.Kind == planKindApp {
			apps = append(apps, appMapPlanApp{entry: planned.entry, approved: planned.state == planApproved})
		}
	}
	return apps
}

// unapproved lists the entries that are pending or stale.
func (load appMapPlanLoad) unapproved() []plannedEntry {
	return slices.DeleteFunc(slices.Clone(load.entries), func(planned plannedEntry) bool {
		return planned.state == planApproved
	})
}

// reviewDigest is the digest a human is shown for a set of entries: it covers
// every entry's identity and content, so approving with it approves exactly
// those.
func reviewDigest(entries []plannedEntry) string {
	lines := make([]string, 0, len(entries))
	for _, planned := range entries {
		lines = append(lines, planned.key+" "+planned.digest)
	}
	return contentDigest([]byte(strings.Join(lines, "\n")))
}

// describePlannedEntry is the line that shows an entry to a reviewer.
func describePlannedEntry(planned plannedEntry) string {
	entry := planned.entry
	detail := ""
	onTarget := choose(entry.Target == "", "", " on the target "+entry.Target)
	switch entry.Kind {
	case planKindApp:
		detail = fmt.Sprintf("%s the folder %s as an app", entry.Action, entry.Path)
	case planKindJourney:
		detail = fmt.Sprintf("key journey %s %q%s", entry.ID, entry.Title, onTarget)
		if entry.Category != "" {
			detail += " in category " + entry.Category
		}
		if len(entry.Links) > 0 {
			detail += ", linking " + strings.Join(entry.Links, ", ")
		}
	default:
		detail = fmt.Sprintf("screen %s as the entry of app %s%s", entry.Screen, entry.App, onTarget)
	}
	return fmt.Sprintf("  %s (%s, proposed by %s)\n    %s\n", planned.key, planned.state, entry.ProposedBy, detail)
}

// appMapApprovalRequest is one `stele ui map approve` run.
type appMapApprovalRequest struct {
	root         string
	files        repoFiles
	approver     string
	date         string
	revision     string
	via          string
	expectDigest string
}

// approveAppMapPlan records the approval of every unapproved or stale entry
// of the plan, bound to the review digest that was shown. The plan and the
// approval log are written together or not at all, and nothing is written for
// a digest that is not current.
//
// @implements req.appmap.5bf3c86e5678
func approveAppMapPlan(request appMapApprovalRequest, known map[string]appMapLink) ([]string, error) {
	load := loadAppMapPlan(request.files, request.root, known)
	if len(load.problems) > 0 {
		return nil, fmt.Errorf("fix the app map plan before approving: %s", strings.Join(load.problems, "; "))
	}
	pending := load.unapproved()
	if request.expectDigest != "" && request.expectDigest != reviewDigest(pending) {
		return nil, errPlanStale
	}
	if len(pending) == 0 {
		return nil, errPlanNothing
	}
	logPath := filepath.Join(request.root, filepath.FromSlash(filepath.Join(filepath.Dir(appMapPlanFile),
		approvalLogFile)))
	log, err := readApprovalLog(request.files, logPath)
	if err != nil {
		return nil, err
	}
	decision := PlanDecision{
		Kind: decisionKindMap, Reviewer: request.approver, Date: request.date, Via: request.via,
		Revision: request.revision, Scope: ReviewScope{Kind: "map", ID: "map"}, ReviewDigest: reviewDigest(pending),
	}
	approved := make([]string, 0, len(pending))
	for _, planned := range pending {
		decision.Entries = append(decision.Entries, DecidedEntry{
			ID: planned.key, Outcome: outcomeApproved,
			Digest: planned.digest,
		})
		approved = append(approved, planned.key)
	}
	decision.ID = decisionID(decision)
	approvals := make(map[string]AppMapPlanApproval, len(pending))
	for _, planned := range pending {
		approvals[planned.key] = AppMapPlanApproval{
			Approver: request.approver, Date: request.date, Digest: planned.digest, Via: request.via,
			Revision: request.revision, Decision: decision.ID,
		}
	}
	plan := AppMapPlanV1{SchemaVersion: appMapPlanVersion, Entries: make([]AppMapPlanEntry, 0, len(load.entries))}
	for _, planned := range load.entries {
		entry := planned.entry
		if approval, decided := approvals[planned.key]; decided {
			entry.Approval = &approval
		}
		plan.Entries = append(plan.Entries, entry)
	}
	log.SchemaVersion = approvalLogUIVersion
	log.Decisions = append(log.Decisions, decision)
	// A plan and a log are strings, slices, and structs of strings; marshaling cannot fail.
	planBytes, _ := MarshalDeterministic(plan)
	logBytes, _ := MarshalDeterministic(log)
	return approved, writeFilesTogether(map[string][]byte{
		filepath.Join(request.root, filepath.FromSlash(appMapPlanFile)): planBytes, logPath: logBytes,
	})
}

// uiMapApproveCommand runs `stele ui map approve`: `--show` lists the
// unapproved and stale entries with the review digest and writes nothing,
// `--confirmed-in-chat --expect-digest DIGEST` records the approvals of
// exactly the entries that digest covers, and a person in a terminal is shown
// the entries and asked once.
//
// @implements req.appmap.5bf3c86e5678
func uiMapApproveCommand(parsed options, stdout, stderr io.Writer) int {
	files := repoFiles(diskFiles{})
	known, err := specsLinks(parsed.root, files)
	if err != nil {
		return writeCommandError(stderr, err)
	}
	if parsed.show {
		_, _, code := showAppMapPlan(parsed, files, known, stdout, stderr)
		return code
	}
	mode, err := selectApprovalMode(parsed, "stele ui map approve")
	if err != nil {
		return writeCommandError(stderr, err)
	}
	approver := parsed.approver
	if approver == "" {
		approver = gitUserName(parsed.root)
	}
	if approver == "" {
		return writeCommandError(stderr, errPlanApprover)
	}
	if mode == approveInteractively {
		digest, count, code := showAppMapPlan(parsed, files, known, stdout, stderr)
		if code != 0 || count == 0 {
			return code
		}
		if !confirmAllShown(bufio.NewScanner(standardInput), stdout, count, "entries") {
			_, _ = fmt.Fprintln(stdout, "Nothing was approved.")
			return 0
		}
		parsed.expectDigest = digest
	}
	revision, _ := gitState(parsed.root)
	approved, err := approveAppMapPlan(appMapApprovalRequest{
		root: parsed.root, files: files, approver: approver, date: approvalDate(),
		revision: choose(revision == "uncommitted", "", revision), expectDigest: parsed.expectDigest,
		via: choose(mode == approveConfirmedInChat, "agent-confirmed", "cli"),
	}, known)
	if err != nil {
		return writeCommandError(stderr, err)
	}
	for _, key := range approved {
		_, _ = fmt.Fprintf(stdout, "✓ approved %s by %s\n", key, approver)
	}
	return 0
}

// showAppMapPlan prints the unapproved and stale entries and their review
// digest, writes nothing, and returns the digest, the number of entries
// shown, and the exit code.
func showAppMapPlan(parsed options, files repoFiles, known map[string]appMapLink, stdout, stderr io.Writer,
) (string, int, int) {
	load := loadAppMapPlan(files, parsed.root, known)
	if len(load.problems) > 0 {
		return "", 0, writeCommandError(stderr, fmt.Errorf("the app map plan is invalid: %s",
			strings.Join(load.problems, "; ")))
	}
	pending := load.unapproved()
	if len(pending) == 0 {
		_, _ = fmt.Fprintln(stdout, "No unapproved or stale entries in the app map plan.")
		return "", 0, 0
	}
	digest := reviewDigest(pending)
	_, _ = fmt.Fprintf(stdout, "App map plan approval\n%d %s to decide\n", len(pending),
		choose(len(pending) == 1, "entry", "entries"))
	for _, planned := range pending {
		_, _ = io.WriteString(stdout, describePlannedEntry(planned))
	}
	_, _ = fmt.Fprintf(stdout, "\nReview digest: %s\n", digest)
	_, _ = fmt.Fprintf(stdout,
		"Approve exactly these entries: stele ui map approve --confirmed-in-chat --expect-digest %s\n",
		digest)
	return digest, len(pending), 0
}
