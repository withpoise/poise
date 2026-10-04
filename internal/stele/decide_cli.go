package stele

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"
	"unicode/utf8"
)

// decideStatementVersion is the schema version of a decision statement.
const decideStatementVersion = 1

// decideReviewer is the person a statement names: a name or username, and an
// email when the service knows it.
type decideReviewer struct {
	Name  string  `json:"name"`
	Email *string `json:"email"`
}

// decideStatement is the statement of one decision a service records for a
// person: what they saw, who they are, and what they decided. Its canonical
// form is what a proof signs.
type decideStatement struct {
	SchemaVersion int            `json:"schemaVersion"`
	Kind          string         `json:"kind"`
	Change        string         `json:"change"`
	ReviewDigest  string         `json:"reviewDigest"`
	Reviewer      decideReviewer `json:"reviewer"`
	Date          string         `json:"date"`
	RequestRef    string         `json:"requestRef"`
	Approve       []string       `json:"approve"`
	Reject        []string       `json:"reject"`
	Skip          []string       `json:"skip"`
	Note          *string        `json:"note"`
}

// decideEnvelope is the file `stele decide` reads: a statement and, optionally,
// the proof of a pinned key over its canonical form.
type decideEnvelope struct {
	Statement decideStatement `json:"statement"`
	Proof     *DecisionProof  `json:"proof"`
}

// DecideResultV1 is what `stele decide --json` prints: what the decision
// service recorded, or the earlier decision that holds the request reference.
type DecideResultV1 struct {
	SchemaVersion int            `json:"schemaVersion"`
	Recorded      bool           `json:"recorded"`
	Repeated      *PlanDecision  `json:"repeated,omitempty"`
	Approved      []string       `json:"approved"`
	Rejected      []string       `json:"rejected"`
	Skipped       []string       `json:"skipped"`
	Decisions     []PlanDecision `json:"decisions"`
	ReviewDigest  string         `json:"reviewDigest,omitempty"`
}

// decideCommand runs `stele decide`: it records one plan decision with
// `via: ui` for the person a service's statement names, through the same
// decision service as every other surface. It reads no network, terminal, or
// environment value. A proof that is present must be valid, and a project
// that is human-only requires one.
//
// @implements req.revieweridentity.a086bc7dd8dd
// @implements req.revieweridentity.da18f5a3e03c
func decideCommand(arguments []string, stdout, stderr io.Writer) int {
	root, err := currentWorkingDirectory()
	if err != nil {
		return writeCommandError(stderr, err)
	}
	var change, statementPath string
	var jsonOutput bool
	flags := flag.NewFlagSet("decide", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.StringVar(&root, "root", root, "project root")
	flags.StringVar(&change, "change", "", "change")
	flags.StringVar(&statementPath, "statement", "", "the statement file")
	flags.BoolVar(&jsonOutput, "json", false, "JSON output")
	if err := flags.Parse(arguments); err != nil {
		return writeCommandError(stderr, err)
	}
	if flags.NArg() > 0 {
		return writeCommandError(stderr, fmt.Errorf("unknown option: %s", strings.Join(flags.Args(), " ")))
	}
	if change == "" || statementPath == "" {
		return writeCommandError(stderr, errors.New("stele decide needs --change and --statement"))
	}
	result, err := applyStatement(root, change, statementPath)
	if err != nil {
		return writeCommandError(stderr, err)
	}
	if jsonOutput {
		writeMachineJSON(stdout, result)
		return 0
	}
	renderDecision(stdout, result)
	return 0
}

// applyStatement checks an envelope against the project and records its
// decision, or reports the decision that already holds its request reference.
func applyStatement(root, change, statementPath string) (DecideResultV1, error) {
	config, err := readConfig(root)
	if err != nil {
		return DecideResultV1{}, err
	}
	content, err := os.ReadFile(statementPath)
	if err != nil {
		return DecideResultV1{}, fmt.Errorf("read the statement: %w", err)
	}
	envelope, err := parseEnvelope(content)
	if err != nil {
		return DecideResultV1{}, err
	}
	statement := envelope.Statement
	if statement.Change != change {
		return DecideResultV1{}, fmt.Errorf("the statement is for change %q, not %q", statement.Change, change)
	}
	keys, _ := parseDecisionKeys(config.DecisionKeys) // readConfig validated them.
	if err := requireProof(envelope, keys, projectApprovalPolicy(diskFiles{}, root)); err != nil {
		return DecideResultV1{}, err
	}
	request := PlanApprovalRequest{
		Root: root, Review: ReviewRequest{Phase: reviewPhasePlan, Scope: ReviewScope{Kind: "change", ID: change}},
		EvidenceIDs: statement.Approve, Reject: statement.Reject, Skip: statement.Skip,
		Approver: statement.Reviewer.Name, Email: deref(statement.Reviewer.Email), Date: statement.Date,
		Via: viaUI, Agent: envelope.Proof == nil, RequestRef: statement.RequestRef, Proof: envelope.Proof,
		ExpectedDigest: statement.ReviewDigest, Note: deref(statement.Note),
	}
	recorded, err := ApprovePlanEntries(request)
	var conflict *ReviewConflict
	if errors.As(err, &conflict) {
		return DecideResultV1{}, fmt.Errorf("the plan changed after the person saw the review: the current review "+
			"digest is %s, not %s", conflict.CurrentDigest, statement.ReviewDigest)
	}
	if err != nil {
		return DecideResultV1{}, err
	}
	if recorded.Repeated != nil {
		return DecideResultV1{
			SchemaVersion: 1, Repeated: recorded.Repeated, Approved: []string{}, Rejected: []string{},
			Skipped: []string{}, Decisions: []PlanDecision{},
		}, nil
	}
	// The decision was just recorded for a review that composes.
	now, _ := ComposeReviewSnapshot(root, request.Review)
	return DecideResultV1{
		SchemaVersion: 1, Recorded: true, Approved: recorded.Approved, Rejected: recorded.Rejected,
		Skipped: recorded.Skipped, Decisions: recorded.Decisions, ReviewDigest: now.Digest,
	}, nil
}

// deref is the value a pointer holds, or "" for nil.
func deref(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

// requireProof refuses a proof that is present and not valid in every
// project, and an envelope without a valid proof in a human-only project.
//
// @implements req.revieweridentity.da18f5a3e03c
func requireProof(envelope decideEnvelope, keys []decisionKey, policy approvalPolicy) error {
	if envelope.Proof == nil {
		if policy.humanOnly() {
			return errors.New("this project requires a human to approve (\"approval\": {\"agents\": false} in " +
				"stele.config.json), so stele decide needs a proof by a key pinned in decisionKeys; the statement " +
				"has none")
		}
		return nil
	}
	if reason := checkProof(keys, *envelope.Proof, canonicalStatement(envelope.Statement)); reason != "" {
		return fmt.Errorf("the proof is not valid: %s (key %q)", reason, envelope.Proof.KeyID)
	}
	return nil
}

// renderDecision prints what `stele approve` prints for a decision, or says
// which decision already holds the request reference.
func renderDecision(stdout io.Writer, result DecideResultV1) {
	if result.Repeated != nil {
		_, _ = fmt.Fprintf(stdout, "Request %s is already recorded in decision %s; nothing was written.\n",
			result.Repeated.RequestRef, result.Repeated.ID)
		return
	}
	renderApprovals(stdout, approvalResult{
		Approved: result.Approved, Rejected: result.Rejected, Skipped: result.Skipped, Decisions: result.Decisions,
	}, viaUI, result.Decisions[0].Reviewer)
	_, _ = fmt.Fprintf(stdout, "Review digest now: %s\n", result.ReviewDigest)
}

// parseEnvelope reads and checks an envelope: the statement has exactly the
// fields of the format, the entry lists are in ascending order, and nothing
// else is present.
func parseEnvelope(content []byte) (decideEnvelope, error) {
	var envelope decideEnvelope
	if err := decodeStrict(content, &envelope); err != nil {
		return decideEnvelope{}, fmt.Errorf("the statement is malformed: %w", err)
	}
	if problem := statementProblem(envelope.Statement); problem != "" {
		return decideEnvelope{}, fmt.Errorf("the statement is malformed: %s", problem)
	}
	if envelope.Statement.Kind != "plan" {
		return decideEnvelope{}, fmt.Errorf("a %q decision is not supported by stele decide yet; only plan "+
			"decisions are", envelope.Statement.Kind)
	}
	return envelope, nil
}

// statementProblem names what is wrong with a statement's fields, or "".
func statementProblem(statement decideStatement) string {
	reviewer := statement.Reviewer
	date, dateErr := time.Parse(time.DateOnly, statement.Date)
	switch {
	case statement.SchemaVersion != decideStatementVersion:
		return "schemaVersion must be " + strconv.Itoa(decideStatementVersion)
	case statement.Kind == "" || statement.Change == "" || statement.ReviewDigest == "":
		return "kind, change, and reviewDigest are required"
	case validateReviewer(reviewer.Name) != nil || strings.TrimSpace(reviewer.Name) != reviewer.Name:
		return "reviewer.name must be one line of at most 200 characters, without leading or trailing space"
	case reviewer.Email != nil && validateEmail(*reviewer.Email) != nil:
		return "reviewer.email must be an email address of one line, or absent"
	case dateErr != nil || date.Format(time.DateOnly) != statement.Date:
		return "date must be YYYY-MM-DD"
	case statement.RequestRef == "" || utf8.RuneCountInString(statement.RequestRef) > 200:
		return "requestRef must be 1 to 200 characters"
	case statement.Note != nil && (*statement.Note == "" || strings.TrimSpace(*statement.Note) != *statement.Note):
		return "note must be absent or text without leading or trailing space"
	}
	for _, list := range []struct {
		name    string
		entries []string
	}{{"approve", statement.Approve}, {"reject", statement.Reject}, {"skip", statement.Skip}} {
		if list.entries == nil || !slices.IsSortedFunc(list.entries, strings.Compare) ||
			len(slices.Compact(slices.Clone(list.entries))) != len(list.entries) || slices.Contains(list.entries, "") {
			return list.name + " must be a list of evidence IDs in ascending order, each named once"
		}
	}
	if len(statement.Approve)+len(statement.Reject) == 0 {
		return "approve or reject must name at least one entry"
	}
	return ""
}

// canonicalStatement is the statement in its RFC 8785 canonical form: the
// bytes a proof signs. Core recomputes it from the parsed statement, so the
// signed bytes never depend on the file's spacing or key order.
//
// @implements req.revieweridentity.da18f5a3e03c
func canonicalStatement(statement decideStatement) []byte {
	reviewer := map[string]any{"name": statement.Reviewer.Name}
	if statement.Reviewer.Email != nil {
		reviewer["email"] = *statement.Reviewer.Email
	}
	fields := map[string]any{
		"schemaVersion": statement.SchemaVersion, "kind": statement.Kind, "change": statement.Change,
		"reviewDigest": statement.ReviewDigest, "reviewer": reviewer, "date": statement.Date,
		"requestRef": statement.RequestRef, "approve": statement.Approve, "reject": statement.Reject,
		"skip": statement.Skip,
	}
	if statement.Note != nil {
		fields["note"] = *statement.Note
	}
	var canonical bytes.Buffer
	writeCanonical(&canonical, fields)
	return canonical.Bytes()
}

// writeCanonical writes a value as RFC 8785 JSON: no space, object members in
// the order of their names' UTF-16 code units, and strings escaped as
// ECMAScript's JSON.stringify does. It handles the values a statement holds:
// objects, lists of strings, strings, and integers.
func writeCanonical(out *bytes.Buffer, value any) {
	switch typed := value.(type) {
	case map[string]any:
		names := make([]string, 0, len(typed))
		for name := range typed {
			names = append(names, name)
		}
		slices.SortFunc(names, func(left, right string) int {
			return slices.Compare(utf16.Encode([]rune(left)), utf16.Encode([]rune(right)))
		})
		out.WriteByte('{')
		for index, name := range names {
			if index > 0 {
				out.WriteByte(',')
			}
			writeCanonicalString(out, name)
			out.WriteByte(':')
			writeCanonical(out, typed[name])
		}
		out.WriteByte('}')
	case []string:
		out.WriteByte('[')
		for index, item := range typed {
			if index > 0 {
				out.WriteByte(',')
			}
			writeCanonicalString(out, item)
		}
		out.WriteByte(']')
	case string:
		writeCanonicalString(out, typed)
	case int:
		out.WriteString(strconv.Itoa(typed))
	}
}

// writeCanonicalString writes a JSON string with only the escapes RFC 8785
// allows: the quotation mark, the backslash, \b \f \n \r \t, and \u00xx in
// lower case for the other control characters.
func writeCanonicalString(out *bytes.Buffer, text string) {
	out.WriteByte('"')
	for _, character := range text {
		switch {
		case character == '"' || character == '\\':
			out.WriteByte('\\')
			out.WriteRune(character)
		case strings.ContainsRune("\b\f\n\r\t", character):
			out.WriteString(map[rune]string{'\b': `\b`, '\f': `\f`, '\n': `\n`, '\r': `\r`, '\t': `\t`}[character])
		case character < 0x20:
			fmt.Fprintf(out, `\u%04x`, character)
		default:
			out.WriteRune(character)
		}
	}
	out.WriteByte('"')
}
