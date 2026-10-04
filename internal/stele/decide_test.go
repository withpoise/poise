package stele

import (
	"bytes"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// decideSigner is a fixed ed25519 key a test pins and signs with.
type decideSigner struct {
	id      string
	private ed25519.PrivateKey
}

// newDecideSigner derives a key from a one-byte seed pattern.
func newDecideSigner(id string, fill byte) decideSigner {
	return decideSigner{id: id, private: ed25519.NewKeyFromSeed(bytes.Repeat([]byte{fill}, ed25519.SeedSize))}
}

// public is the key as a project pins it.
func (signer decideSigner) public() string {
	return base64.StdEncoding.EncodeToString(signer.private[ed25519.SeedSize:])
}

// pin is the decisionKeys entry that pins the key.
func (signer decideSigner) pin(retired bool) string {
	return `{"id":"` + signer.id + `","publicKey":"` + signer.public() + `","retired":` +
		map[bool]string{true: "true", false: "false"}[retired] + `}`
}

// sign is the proof of the key over a statement's canonical form.
func (signer decideSigner) sign(statement decideStatement) *DecisionProof {
	return &DecisionProof{
		KeyID:     signer.id,
		Signature: base64.StdEncoding.EncodeToString(ed25519.Sign(signer.private, canonicalStatement(statement))),
	}
}

// serviceStatement is the statement a service sends for the three-entry plan:
// one entry to approve, one to reject, and one to skip, for a person with an
// email, at the digest the review has now.
func serviceStatement(t *testing.T, root string) decideStatement {
	t.Helper()
	email, note := "maya@example.com", "Checked with the librarians"
	return decideStatement{
		SchemaVersion: 1, Kind: "plan", Change: "example", ReviewDigest: planDigest(t, root),
		Reviewer: decideReviewer{Name: "maya", Email: &email}, Date: "2026-10-04", RequestRef: "cloud-req-1",
		Approve: []string{evidenceScenarioID + ".unit"}, Reject: []string{evidenceScenarioID + ".e2e"},
		Skip: []string{otherScenarioID + ".unit"}, Note: &note,
	}
}

// writeEnvelope writes an envelope outside the project and returns its path.
func writeEnvelope(t *testing.T, statement decideStatement, proof *DecisionProof) string {
	t.Helper()
	content, err := json.Marshal(decideEnvelope{Statement: statement, Proof: proof})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "statement.json")
	if err := os.WriteFile(path, content, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// runDecide runs stele decide with no terminal and no Git identity.
func runDecide(t *testing.T, root, statement string, extra ...string) (int, string, string) {
	t.Helper()
	withTerminal(t, false, "")
	gitUserName = func(string) string { return "" }
	var stdout, stderr bytes.Buffer
	arguments := append([]string{"decide", "--change", "example", "--statement", statement, "--root", root}, extra...)
	code := Run(arguments, &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

// projectFiles is every file of a project by path and content.
func snapshotProject(t *testing.T, root string) map[string]string {
	t.Helper()
	files := map[string]string{}
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		content, readErr := os.ReadFile(path)
		relative, _ := filepath.Rel(root, path)
		files[relative] = string(content)
		return readErr
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

// pinKeys writes a configuration that pins keys, and makes the project
// human-only when asked.
func pinKeys(t *testing.T, root string, humanOnly bool, keys ...string) {
	t.Helper()
	policy := ""
	if humanOnly {
		policy = `,"approval":{"agents":false}`
	}
	writeFixture(t, root, "stele.config.json",
		`{"schemaVersion":1,"adapter":"openspec"`+policy+`,"decisionKeys":[`+strings.Join(keys, ",")+`]}`)
}

// @verifies scn.revieweridentity.5d2815823b8c.unit
func TestDecideRecordsAPersonWithoutAGitAccount(t *testing.T) {
	root := threeEntryPlan(t)
	statement := serviceStatement(t, root)
	path := writeEnvelope(t, statement, nil)
	code, stdout, stderr := runDecide(t, root, path)
	if code != 0 || stderr != "" {
		t.Fatalf("decide = %d, %q, %q", code, stdout, stderr)
	}
	log := readChangeLog(t, root)
	if len(log.Decisions) != 1 || log.SchemaVersion != approvalLogIdentityVersion {
		t.Fatalf("log = %#v", log)
	}
	decision := log.Decisions[0]
	outcomes := map[string]string{}
	for _, entry := range decision.Entries {
		outcomes[entry.ID] = entry.Outcome
	}
	if decision.Via != viaUI || decision.Reviewer != "maya" || decision.Email != "maya@example.com" ||
		decision.RequestRef != "cloud-req-1" || decision.Date != "2026-10-04" || decision.Proof != nil ||
		decision.Login != "" || decision.Note != "Checked with the librarians" ||
		outcomes[evidenceScenarioID+".unit"] != outcomeApproved ||
		outcomes[evidenceScenarioID+".e2e"] != outcomeRejected ||
		outcomes[otherScenarioID+".unit"] != outcomeSkipped || len(outcomes) != 3 || !decisionIntact(decision) {
		t.Fatalf("decision = %#v", decision)
	}
	for _, value := range planEntries(t, root, evidenceScenarioID) {
		approved := value.Approval != nil
		if approved != (value.ID == evidenceScenarioID+".unit") ||
			(approved && (value.Approval.Via != viaUI || value.Approval.Approver != "maya" ||
				value.Approval.Decision != decision.ID)) {
			t.Fatalf("entry %s approval = %#v", value.ID, value.Approval)
		}
	}
	if entries := planEntries(t, root, otherScenarioID); entries[0].Approval != nil {
		t.Fatal("a skipped entry was approved")
	}
	if want := "Review digest now: " + planDigest(t, root) + "\n"; !strings.HasSuffix(stdout, want) ||
		!strings.Contains(stdout, "✓ approved "+evidenceScenarioID+".unit by maya (via ui)") ||
		!strings.Contains(stdout, "Rejected, revise these entries and ask again: "+evidenceScenarioID+".e2e") ||
		!strings.Contains(stdout, "Skipped, offered again next time: "+otherScenarioID+".unit") {
		t.Fatalf("output = %q", stdout)
	}
	feed := mustEvents(t, root, EventQuery{})
	if len(feed.Events) != 2 || feed.Events[0].Kind != eventPlanApproved ||
		feed.Events[0].Actor != (EventActor{Via: viaUI, Name: "maya"}) || feed.Events[1].Kind != eventPlanRejected {
		t.Fatalf("events = %#v", feed.Events)
	}
	// The same envelope over the same repository writes the same bytes.
	other := threeEntryPlan(t)
	if code, _, stderr := runDecide(t, other, path); code != 0 {
		t.Fatalf("decide again = %d, %q", code, stderr)
	}
	for _, file := range []string{changePlanPath, changeLogPath} {
		if readTestFile(t, root, file) != readTestFile(t, other, file) {
			t.Fatalf("%s differs between repositories", file)
		}
	}
}

// @verifies scn.revieweridentity.b8b7f1db5bfe.unit
func TestDecideRecordsARepeatedRequestOnce(t *testing.T) {
	root := threeEntryPlan(t)
	path := writeEnvelope(t, serviceStatement(t, root), nil)
	if code, _, stderr := runDecide(t, root, path); code != 0 {
		t.Fatalf("first = %d, %q", code, stderr)
	}
	first := readChangeLog(t, root).Decisions[0]
	before := snapshotProject(t, root)
	code, stdout, stderr := runDecide(t, root, path)
	want := "Request cloud-req-1 is already recorded in decision " + first.ID + "; nothing was written.\n"
	if code != 0 || stdout != want || stderr != "" {
		t.Fatalf("repeat = %d, %q, %q", code, stdout, stderr)
	}
	code, stdout, _ = runDecide(t, root, path, "--json")
	var result DecideResultV1
	if code != 0 || !decodeJSONString(stdout, &result) || result.Recorded || result.Repeated == nil ||
		result.Repeated.ID != first.ID || len(result.Decisions) != 0 {
		t.Fatalf("repeat as JSON = %d, %q", code, stdout)
	}
	if after := snapshotProject(t, root); len(after) != len(before) {
		t.Fatalf("a repeated request wrote files: %v", after)
	} else {
		for name, content := range before {
			if after[name] != content {
				t.Fatalf("%s changed", name)
			}
		}
	}
}

func TestDecideAnswersWithTheDecisionAsJSON(t *testing.T) {
	root := threeEntryPlan(t)
	code, stdout, stderr := runDecide(t, root, writeEnvelope(t, serviceStatement(t, root), nil), "--json")
	var result DecideResultV1
	if code != 0 || stderr != "" || !decodeJSONString(stdout, &result) || !result.Recorded ||
		len(result.Decisions) != 1 || result.Decisions[0].ID != readChangeLog(t, root).Decisions[0].ID ||
		result.ReviewDigest != planDigest(t, root) || len(result.Approved) != 1 || len(result.Rejected) != 1 ||
		len(result.Skipped) != 1 {
		t.Fatalf("decide --json = %d, %q, %q", code, stdout, stderr)
	}
}

// @verifies scn.revieweridentity.6af7917f3feb.unit
func TestDecideRefusesAStatementThatNoLongerApplies(t *testing.T) {
	root := threeEntryPlan(t)
	statement := serviceStatement(t, root)
	staleDigest := statement.ReviewDigest
	other := serviceStatement(t, root)
	other.Kind = "ui-mapping"
	approvedFirst := serviceStatement(t, root)
	approvedFirst.RequestRef = "cloud-req-2"
	if code, _, stderr := runDecide(t, root, writeEnvelope(t, approvedFirst, nil)); code != 0 {
		t.Fatalf("setup = %d, %q", code, stderr)
	}
	// An entry the earlier decision approved is no longer pending.
	notPending := serviceStatement(t, root)
	notPending.Approve = []string{evidenceScenarioID + ".unit"}
	notPending.Reject, notPending.Skip = []string{}, []string{}
	named := serviceStatement(t, root)
	named.Approve, named.Reject = []string{otherScenarioID + ".unit"}, []string{otherScenarioID + ".unit"}
	named.Skip = []string{}
	wrongChange := serviceStatement(t, root)
	wrongChange.Change = "elsewhere"
	for name, test := range map[string]struct {
		statement decideStatement
		want      string
	}{
		"stale digest":   {statement, "the current review digest is " + planDigest(t, root) + ", not " + staleDigest},
		"other kind":     {other, `a "ui-mapping" decision is not supported by stele decide yet`},
		"not pending":    {notPending, "is not a pending entry of the displayed review"},
		"named twice":    {named, "is repeated"},
		"another change": {wrongChange, `the statement is for change "elsewhere", not "example"`},
	} {
		test.statement.RequestRef = "cloud-req-" + strings.ReplaceAll(name, " ", "-")
		before := snapshotProject(t, root)
		code, stdout, stderr := runDecide(t, root, writeEnvelope(t, test.statement, nil))
		if code != 2 || stdout != "" || !strings.Contains(stderr, test.want) {
			t.Fatalf("%s = %d, %q, %q", name, code, stdout, stderr)
		}
		for file, content := range snapshotProject(t, root) {
			if before[file] != content {
				t.Fatalf("%s wrote %s", name, file)
			}
		}
	}
}

func TestDecideRefusesAMalformedStatement(t *testing.T) {
	root := threeEntryPlan(t)
	good := serviceStatement(t, root)
	text := func(value string) *string { return &value }
	for name, test := range map[string]struct {
		change func(*decideStatement)
		want   string
	}{
		"version":        {func(s *decideStatement) { s.SchemaVersion = 2 }, "schemaVersion must be 1"},
		"no kind":        {func(s *decideStatement) { s.Kind = "" }, "kind, change, and reviewDigest are required"},
		"no digest":      {func(s *decideStatement) { s.ReviewDigest = "" }, "reviewDigest are required"},
		"no name":        {func(s *decideStatement) { s.Reviewer.Name = "" }, "reviewer.name"},
		"padded name":    {func(s *decideStatement) { s.Reviewer.Name = " maya" }, "reviewer.name"},
		"two-line name":  {func(s *decideStatement) { s.Reviewer.Name = "maya\nlee" }, "reviewer.name"},
		"bad email":      {func(s *decideStatement) { s.Reviewer.Email = text("maya") }, "reviewer.email"},
		"empty email":    {func(s *decideStatement) { s.Reviewer.Email = text("") }, "reviewer.email"},
		"bad date":       {func(s *decideStatement) { s.Date = "04/10/2026" }, "date must be YYYY-MM-DD"},
		"impossible day": {func(s *decideStatement) { s.Date = "2026-02-30" }, "date must be YYYY-MM-DD"},
		"no reference":   {func(s *decideStatement) { s.RequestRef = "" }, "requestRef must be 1 to 200 characters"},
		"long reference": {func(s *decideStatement) { s.RequestRef = strings.Repeat("r", 201) }, "requestRef must be"},
		"empty note":     {func(s *decideStatement) { s.Note = text("") }, "note must be absent"},
		"padded note":    {func(s *decideStatement) { s.Note = text("ok ") }, "note must be absent"},
		"missing list":   {func(s *decideStatement) { s.Skip = nil }, "skip must be a list"},
		"unordered":      {func(s *decideStatement) { s.Approve = []string{"b", "a"} }, "approve must be a list"},
		"repeated id":    {func(s *decideStatement) { s.Reject = []string{"a", "a"} }, "reject must be a list"},
		"empty id":       {func(s *decideStatement) { s.Reject = []string{""} }, "reject must be a list"},
		"nothing": {func(s *decideStatement) {
			s.Approve, s.Reject = []string{}, []string{}
		}, "at least one entry"},
	} {
		statement := good
		test.change(&statement)
		if code, _, stderr := runDecide(t, root, writeEnvelope(t, statement, nil)); code != 2 ||
			!strings.Contains(stderr, "the statement is malformed") || !strings.Contains(stderr, test.want) {
			t.Fatalf("%s = %d, %q", name, code, stderr)
		}
	}
	if files := snapshotProject(t, root); fileExists(filepath.Join(root, changeLogPath)) || len(files) == 0 {
		t.Fatal("a malformed statement wrote a decision")
	}
}

func TestDecideRefusesBadCommandLinesAndFiles(t *testing.T) {
	root := threeEntryPlan(t)
	good := writeEnvelope(t, serviceStatement(t, root), nil)
	badFile := filepath.Join(t.TempDir(), "bad.json")
	for name, content := range map[string]string{
		"not json":      `{`,
		"unknown field": `{"statement":{},"extra":1}`,
		"trailing data": `{"statement":{}} {}`,
		"unknown inner": `{"statement":{"schemaVersion":1,"surprise":true}}`,
		"unknown proof": `{"proof":{"keyId":"a","signature":"b","extra":1}}`,
	} {
		if err := os.WriteFile(badFile, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		if code, _, stderr := runDecide(t, root, badFile); code != 2 ||
			!strings.Contains(stderr, "the statement is malformed") {
			t.Fatalf("%s = %d, %q", name, code, stderr)
		}
	}
	withTerminal(t, false, "")
	absent := filepath.Join(root, "absent")
	for name, arguments := range map[string][]string{
		"no change":     {"decide", "--statement", good, "--root", root},
		"no statement":  {"decide", "--change", "example", "--root", root},
		"extra word":    {"decide", "--change", "example", "--statement", good, "--root", root, "oops"},
		"unknown flag":  {"decide", "--change", "example", "--statement", good, "--root", root, "--nope"},
		"missing file":  {"decide", "--change", "example", "--statement", absent, "--root", root},
		"missing root":  {"decide", "--change", "example", "--statement", good, "--root", absent},
		"unreadable":    {"decide", "--change", "example", "--statement", root, "--root", root},
		"missing value": {"decide", "--change", "example", "--statement"},
	} {
		var stdout, stderr bytes.Buffer
		if code := Run(arguments, &stdout, &stderr); code != 2 || stdout.Len() != 0 || stderr.Len() == 0 {
			t.Fatalf("%s = %d, %q, %q", name, code, stdout.String(), stderr.String())
		}
	}
	writeFixture(t, root, "stele.config.json", `{"schemaVersion":1,"decisionKeys":{}}`)
	if code, _, stderr := runDecide(t, root, good); code != 2 || !strings.Contains(stderr, "decisionKeys") {
		t.Fatalf("invalid configuration = %d, %q", code, stderr)
	}
}

func TestDecideUsesTheWorkingDirectoryWithoutRoot(t *testing.T) {
	root := threeEntryPlan(t)
	path := writeEnvelope(t, serviceStatement(t, root), nil)
	t.Chdir(root)
	withTerminal(t, false, "")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"decide", "--change", "example", "--statement", path}, &stdout, &stderr); code != 0 {
		t.Fatalf("decide = %d, %q", code, stderr.String())
	}
}

func TestDecideFailsWhenThereIsNoWorkingDirectory(t *testing.T) {
	original := currentWorkingDirectory
	t.Cleanup(func() { currentWorkingDirectory = original })
	currentWorkingDirectory = func() (string, error) { return "", os.ErrNotExist }
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"decide"}, &stdout, &stderr); code != 2 || stderr.Len() == 0 {
		t.Fatalf("decide = %d, %q", code, stderr.String())
	}
}

// @verifies scn.revieweridentity.00b2bc0bf4c0.unit
func TestHumanOnlyProjectRequiresAValidProof(t *testing.T) {
	cloud, other, old := newDecideSigner("cloud", 1), newDecideSigner("cloud", 2), newDecideSigner("old-cloud", 3)
	root := threeEntryPlan(t)
	pinKeys(t, root, true, cloud.pin(false), old.pin(true))
	statement := serviceStatement(t, root)
	altered := statement
	reviewer := "maya@example.org"
	altered.Reviewer.Email = &reviewer
	unpinned := newDecideSigner("never-pinned", 4)
	for name, test := range map[string]struct {
		statement decideStatement
		proof     *DecisionProof
		want      string
	}{
		"no proof":        {statement, nil, "needs a proof by a key pinned in decisionKeys"},
		"another key":     {statement, other.sign(statement), "signature does not verify"},
		"retired key":     {statement, old.sign(statement), "retired key"},
		"unpinned key":    {statement, unpinned.sign(statement), "unknown key"},
		"altered":         {altered, cloud.sign(statement), "signature does not verify"},
		"empty proof":     {statement, &DecisionProof{}, "unknown key"},
		"garbage":         {statement, &DecisionProof{KeyID: "cloud", Signature: "!!"}, "signature does not verify"},
		"short signature": {statement, &DecisionProof{KeyID: "cloud", Signature: "AAAA"}, "signature does not verify"},
	} {
		before := snapshotProject(t, root)
		code, stdout, stderr := runDecide(t, root, writeEnvelope(t, test.statement, test.proof))
		if code != 2 || stdout != "" || !strings.Contains(stderr, test.want) {
			t.Fatalf("%s = %d, %q, %q", name, code, stdout, stderr)
		}
		after := snapshotProject(t, root)
		if len(after) != len(before) {
			t.Fatalf("%s wrote files", name)
		}
		for file, content := range before {
			if after[file] != content {
				t.Fatalf("%s changed %s", name, file)
			}
		}
	}
	if code, _, stderr := runDecide(t, root, writeEnvelope(t, statement, cloud.sign(statement))); code != 0 {
		t.Fatalf("valid proof = %d, %q", code, stderr)
	}
	decision := readChangeLog(t, root).Decisions[0]
	if decision.Via != viaUI || decision.Proof == nil || *decision.Proof != *cloud.sign(statement) {
		t.Fatalf("decision = %#v", decision)
	}
	// The proof verifies again from the decision's own fields.
	if audit := auditProof(decision, projectDecisionKeys(diskFiles{}, root)); audit.State != "valid" {
		t.Fatalf("audit = %#v", audit)
	}
}

// @verifies scn.revieweridentity.eb2033585e3f.unit
func TestAWrongProofIsRefusedInEveryProject(t *testing.T) {
	cloud, other := newDecideSigner("cloud", 1), newDecideSigner("cloud", 2)
	root := threeEntryPlan(t)
	pinKeys(t, root, false, cloud.pin(false))
	statement := serviceStatement(t, root)
	before := snapshotProject(t, root)
	code, _, stderr := runDecide(t, root, writeEnvelope(t, statement, other.sign(statement)))
	if code != 2 || !strings.Contains(stderr, "the proof is not valid: signature does not verify") ||
		len(snapshotProject(t, root)) != len(before) {
		t.Fatalf("wrong proof = %d, %q", code, stderr)
	}
	if code, _, stderr := runDecide(t, root, writeEnvelope(t, statement, nil)); code != 0 {
		t.Fatalf("no proof = %d, %q", code, stderr)
	}
	if decision := readChangeLog(t, root).Decisions[0]; decision.Via != viaUI || decision.Proof != nil {
		t.Fatalf("decision = %#v", decision)
	}
}

// @verifies scn.revieweridentity.07a49b322a7a.unit
func TestDecisionKeysAreChecked(t *testing.T) {
	good := base64.StdEncoding.EncodeToString(make([]byte, 32))
	key := func(fields string) string { return `[{` + fields + `}]` }
	cloud := func(publicKey string) string { return key(`"id":"cloud","publicKey":"` + publicKey + `"`) }
	short := base64.StdEncoding.EncodeToString(make([]byte, 31))
	urlSafe := strings.ReplaceAll(base64.URLEncoding.EncodeToString(bytes.Repeat([]byte{0xfb}, 32)), "=", "")
	longID := strings.Repeat("k", 64)
	for name, test := range map[string]struct{ raw, want string }{
		"not a list":    {`{}`, "it must be a list"},
		"not an object": {`["cloud"]`, "key #1"},
		"unknown field": {key(`"id":"cloud","publicKey":"` + good + `","x":1`), `key "cloud": json: unknown field`},
		"no id":         {key(`"publicKey":"` + good + `"`), "key #1: id must be 1 to 63"},
		"bad id":        {key(`"id":"has space","publicKey":"` + good + `"`), `key "has space": id must be 1 to 63`},
		"long id":       {key(`"id":"` + longID + `","publicKey":"` + good + `"`), "id must be 1 to 63"},
		"short key":     {cloud(short), `key "cloud": publicKey must be`},
		"not base64":    {cloud("%%%"), `key "cloud": publicKey must be`},
		"url base64":    {cloud(urlSafe), "publicKey must be"},
		"retired text":  {key(`"id":"cloud","publicKey":"` + good + `","retired":"yes"`), `key "cloud"`},
		"duplicate": {
			`[{"id":"a","publicKey":"` + good + `"},{"id":"a","publicKey":"` + good + `"}]`,
			`key "a": the id is used by another key`,
		},
	} {
		_, err := parseDecisionKeys(json.RawMessage(test.raw))
		if err == nil || !strings.Contains(err.Error(), test.want) ||
			!strings.Contains(err.Error(), "decisionKeys in stele.config.json") {
			t.Fatalf("%s: %v", name, err)
		}
	}
	keys, err := parseDecisionKeys(json.RawMessage(`[{"id":"a.b-1","publicKey":"` + good + `"},` +
		`{"id":"c","publicKey":"` + good + `","retired":true}]`))
	if err != nil || len(keys) != 2 || keys[0].Retired || !keys[1].Retired || keys[0].ID != "a.b-1" {
		t.Fatalf("keys = %#v, %v", keys, err)
	}
	if keys, err := parseDecisionKeys(nil); keys != nil || err != nil {
		t.Fatalf("no keys = %#v, %v", keys, err)
	}
	// Any command that reads the configuration refuses an invalid list.
	root := threeEntryPlan(t)
	writeFixture(t, root, "stele.config.json", `{"schemaVersion":1,"adapter":"openspec","decisionKeys":`+
		key(`"id":"cloud","publicKey":"short"`)+`}`)
	for _, command := range [][]string{
		{"approvals", "--change", "example"}, {"verify", "--stage", "proposal", "--change", "example"},
	} {
		if code, _, stderr := runCommand(t, append(command, "--root", root)...); code != 2 ||
			!strings.Contains(stderr, `key "cloud"`) {
			t.Fatalf("%v = %d, %q", command, code, stderr)
		}
	}
	if keys := projectDecisionKeys(diskFiles{}, root); keys != nil {
		t.Fatalf("an invalid configuration pinned %#v", keys)
	}
}

// @verifies scn.revieweridentity.0e01ef4b7d82.unit
func TestAProjectWithoutKeysKeepsItsCommandsAndRefusesDecideWhenHumanOnly(t *testing.T) {
	root := threeEntryPlan(t)
	writeFixture(t, root, "stele.config.json", humanOnlyConfig)
	statement := serviceStatement(t, root)
	before := snapshotProject(t, root)
	code, stdout, stderr := runDecide(t, root, writeEnvelope(t, statement, nil))
	if code != 2 || stdout != "" || !strings.Contains(stderr, "needs a proof") ||
		len(snapshotProject(t, root)) != len(before) {
		t.Fatalf("decide = %d, %q, %q", code, stdout, stderr)
	}
	// A proof refers to a key the project does not pin.
	signer := newDecideSigner("cloud", 1)
	code, _, stderr = runDecide(t, root, writeEnvelope(t, statement, signer.sign(statement)))
	if code != 2 || !strings.Contains(stderr, "unknown key") {
		t.Fatalf("decide with a proof = %d, %q", code, stderr)
	}
	// Every other command prints what it printed before the key existed.
	plain := threeEntryPlan(t)
	writeFixture(t, plain, "stele.config.json", humanOnlyConfig)
	withTerminal(t, true, "")
	gitUserName = func(string) string { return "Jens" }
	_, show, _ := runCommand(t, "approve", "--change", "example", "--show", "--root", root)
	_, shown, _ := runCommand(t, "approve", "--change", "example", "--show", "--root", plain)
	if show != shown || !strings.Contains(show, "Review digest:") {
		t.Fatalf("approve --show differs:\n%s\n%s", show, shown)
	}
}

func TestADecisionWithoutAProofIsAnAgentPathWhileARequestIsClaimed(t *testing.T) {
	cloud := newDecideSigner("cloud", 1)
	root := threeEntryPlan(t)
	pinKeys(t, root, false, cloud.pin(false))
	request := createScenarioRequest(t, root)
	if _, err := claimAs(root, request.ID, "claude-code"); err != nil {
		t.Fatal(err)
	}
	statement := serviceStatement(t, root)
	before := snapshotProject(t, root)
	if code, _, stderr := runDecide(t, root, writeEnvelope(t, statement, nil)); code != 2 ||
		!strings.Contains(stderr, request.ID) || len(snapshotProject(t, root)) != len(before) {
		t.Fatalf("decide without a proof = %d, %q", code, stderr)
	}
	if code, _, stderr := runDecide(t, root, writeEnvelope(t, statement, cloud.sign(statement))); code != 0 {
		t.Fatalf("decide with a proof = %d, %q", code, stderr)
	}
}

func TestCanonicalFormFollowsRFC8785(t *testing.T) {
	var out bytes.Buffer
	writeCanonical(&out, map[string]any{
		"b": []string{"x", "y"}, "a": 1, "": "private use", "\U0001F600": "grin",
		"c": "quote \" backslash \\ tab \t newline \n bell \x07 slash / é \u007f  ",
		"d": map[string]any{"z": "last", "a": "first"},
	})
	want := `{"a":1,"b":["x","y"],"c":"quote \" backslash \\ tab \t newline \n bell \u0007 slash / é ` + "\u007f  " +
		`","d":{"a":"first","z":"last"},"` + "\U0001F600" + `":"grin","` + "" + `":"private use"}`
	if out.String() != want {
		t.Fatalf("canonical form\n got %q\nwant %q", out.String(), want)
	}
	out.Reset()
	writeCanonicalString(&out, "\b\f\r\x1f")
	if out.String() != `"\b\f\r\u001f"` {
		t.Fatalf("escapes = %s", out.String())
	}
}

// @verifies scn.revieweridentity.5d2815823b8c.unit
func TestTheSigningVectorMatchesTheCommittedFile(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "..", "fixtures", "decide", "vector.json"))
	if err != nil {
		t.Fatal(err)
	}
	var vector struct {
		Seed, KeyID, PublicKey, Canonical, Signature string
		Statement                                    decideStatement
	}
	if err := json.Unmarshal(content, &vector); err != nil {
		t.Fatal(err)
	}
	seed, err := hex.DecodeString(vector.Seed)
	if err != nil {
		t.Fatal(err)
	}
	private := ed25519.NewKeyFromSeed(seed)
	public := ed25519.PublicKey(private[ed25519.SeedSize:])
	if got := base64.StdEncoding.EncodeToString(public); got != vector.PublicKey {
		t.Fatalf("public key = %s", got)
	}
	canonical := canonicalStatement(vector.Statement)
	if string(canonical) != vector.Canonical {
		t.Fatalf("canonical bytes\n got %s\nwant %s", canonical, vector.Canonical)
	}
	if got := base64.StdEncoding.EncodeToString(ed25519.Sign(private, canonical)); got != vector.Signature {
		t.Fatalf("signature = %s", got)
	}
	if reason := checkProof([]decisionKey{{ID: vector.KeyID, Key: public}},
		DecisionProof{KeyID: vector.KeyID, Signature: vector.Signature}, canonical); reason != "" {
		t.Fatalf("proof = %s", reason)
	}
}

func TestDecideRecordsAPersonWithoutAnEmailOrANote(t *testing.T) {
	cloud := newDecideSigner("cloud", 1)
	root := threeEntryPlan(t)
	pinKeys(t, root, true, cloud.pin(false))
	statement := serviceStatement(t, root)
	statement.Reviewer.Email, statement.Note = nil, nil
	if code, _, stderr := runDecide(t, root, writeEnvelope(t, statement, cloud.sign(statement))); code != 0 {
		t.Fatalf("decide = %d, %q", code, stderr)
	}
	log := readChangeLog(t, root)
	decision := log.Decisions[0]
	if decision.Email != "" || decision.Note != "" || decision.Proof == nil ||
		log.SchemaVersion != approvalLogIdentityVersion {
		t.Fatalf("decision = %#v", decision)
	}
	if strings.Contains(readTestFile(t, root, changeLogPath), `"email"`) {
		t.Fatal("an email that was not given was recorded")
	}
	// The proof verifies again from a decision that has neither.
	if audit := auditProof(decision, projectDecisionKeys(diskFiles{}, root)); audit.State != "valid" {
		t.Fatalf("audit = %#v", audit)
	}
}
