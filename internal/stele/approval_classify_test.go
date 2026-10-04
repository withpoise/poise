package stele

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

const classificationPathOfExample = "openspec/changes/example/classification.json"

// storedClassification reads the classification file of the fixture's change.
func storedClassification(t *testing.T, root string) ClassificationV1 {
	t.Helper()
	classification, problem := readClassification(diskFiles{}, root, "example")
	if classification == nil {
		t.Fatalf("no classification: %q", problem)
	}
	return *classification
}

// @verifies scn.approvalpolicy.fa63123a7320.unit
func TestClassifyStoresTheRatingTheCommandPrints(t *testing.T) {
	root := policyProject(t, policyJSON)
	// The command's own values for what core stamps are replaced.
	stamped := `{"schemaVersion":1,"rating":"routine","reason":"A small addition.",` +
		`"generator":{"name":"classifier","model":"stub-1","version":"2"},"change":"other","planDigest":"stale",` +
		`"generatedAt":"1999-01-01T00:00:00Z","requestedBy":{"via":"mcp"},"commandDigest":"x","digest":"y"}`
	run := stubClassifier(t, stamped, nil)
	code, stdout, stderr := runClassify(t, root, "--change", "example")
	if code != 0 || !strings.Contains(stdout, "✓ stored the classification of example: routine, A small addition.") ||
		!strings.Contains(stdout, "openspec/changes/example/classification.json") {
		t.Fatalf("classify = %d, %q, %q", code, stdout, stderr)
	}
	stored := storedClassification(t, root)
	scope := changeScope("example")
	plan, _ := loadScopePlan(root, scope)
	config := projectPolicy(scope.files(), root)
	if stored.Change != "example" || stored.PlanDigest != planContentDigest(root, scope, plan.Evidence) ||
		stored.Rating != ratingRoutine || stored.Reason != "A small addition." || stored.Generator.Version != "2" ||
		stored.GeneratedAt != "2026-10-04T12:00:00Z" || stored.RequestedBy != (ClassificationRequester{Via: viaCLI}) ||
		stored.CommandDigest != classifierDigest(scope.files(), root, config) ||
		stored.Digest != classificationDigest(stored) {
		t.Fatalf("classification = %#v", stored)
	}
	var input AdvisoryInput
	if err := json.Unmarshal(run.input, &input); err != nil || input.Phase != reviewPhasePlan ||
		input.Change != "example" ||
		input.Snapshot.Plan == nil || run.runs != 1 || run.command[0] != "node" {
		t.Fatalf("input = %v, %#v", err, input)
	}
	// Editing the classifier script changes the command digest.
	before := stored.CommandDigest
	writeFixture(t, root, "classify.mjs", "// another classifier\n")
	if classifierDigest(scope.files(), root, config) == before {
		t.Fatal("editing the classifier script kept its digest")
	}
	// --json and --print-input.
	code, stdout, _ = runClassify(t, root, "--change", "example", "--json")
	var printed ClassificationV1
	if err := json.Unmarshal([]byte(stdout), &printed); err != nil || code != 0 || printed.Rating != ratingRoutine ||
		run.runs != 2 {
		t.Fatalf("--json = %d, %q, %v", code, stdout, err)
	}
	code, stdout, _ = runClassify(t, root, "--change", "example", "--print-input")
	if code != 0 || run.runs != 2 || !strings.Contains(stdout, `"phase": "plan"`) {
		t.Fatalf("--print-input = %d, %q, runs %d", code, stdout, run.runs)
	}
}

// @verifies scn.approvalpolicy.afb87c87eaa6.unit
func TestOneHighRequirementMakesTheChangeHigh(t *testing.T) {
	root := policyProject(t, policyJSON)
	stubClassifier(t, `{"schemaVersion":1,"rating":"routine","reason":"Mostly small.",`+
		`"generator":{"name":"classifier","model":"stub-1"},"requirements":[`+
		`{"id":"req.demo.aaaaaaaaaaaa","rating":"high","reason":"It changes a rule others rely on."}]}`, nil)
	classification := classifyProject(t, root)
	if classification.Rating != ratingRoutine || classification.effectiveRating() != ratingHigh {
		t.Fatalf("classification = %#v", classification)
	}
	if rating := effectiveRatingNow(t, root); rating.Rating != ratingHigh || rating.Source != ratingSourceClassifier {
		t.Fatalf("effective rating = %#v", rating)
	}
}

// @verifies scn.approvalpolicy.71d15b54dcf6.unit
func TestAFailingClassifierWritesNothingAndKeepsTheEarlierRating(t *testing.T) {
	root := ratedProject(t, policyJSON, classifierRoutine)
	earlier := readTestFile(t, root, classificationPathOfExample)
	generator := `"generator":{"name":"a","model":"b"}`
	document := func(rating, reason, rest string) string {
		return `{"schemaVersion":1,"rating":"` + rating + `","reason":"` + reason + `",` + generator + rest + "}"
	}
	requirement := func(id, rating, reason string) string {
		return `{"id":"` + id + `","rating":"` + rating + `","reason":"` + reason + `"}`
	}
	known := "req.demo.aaaaaaaaaaaa"
	invalid := map[string]string{
		"a rating that is neither": document("low", "x", ""),
		"a requirement the change lacks": document("routine", "x",
			`,"requirements":[`+requirement("req.demo.ffffffffffff", "high", "x")+"]"),
		"not JSON":              `rating: high`,
		"an unknown field":      document("routine", "x", `,"extra":1`),
		"a long reason":         document("routine", strings.Repeat("x", 501), ""),
		"a reason of two lines": document("routine", `a\nb`, ""),
		"no generator": strings.Replace(document("routine", "x", ""), `"name":"a","model":"b"`,
			`"name":"","model":""`, 1),
		"another version": strings.Replace(document("routine", "x", ""), `"schemaVersion":1`,
			`"schemaVersion":2`, 1),
		"a requirement twice": document("routine", "x", `,"requirements":[`+
			requirement(known, "high", "x")+","+requirement(known, "high", "x")+"]"),
		"a requirement rating": document("routine", "x", `,"requirements":[`+requirement(known, "low", "x")+"]"),
		"a requirement reason": document("routine", "x", `,"requirements":[`+requirement(known, "high", "")+"]"),
	}
	for name, output := range invalid {
		stubClassifier(t, output, nil)
		code, stdout, stderr := runClassify(t, root, "--change", "example")
		if code != 1 || stdout != "" || !strings.Contains(stderr, "invalid classification") ||
			!strings.Contains(stderr, "nothing was written") {
			t.Fatalf("%s = %d, %q, %q", name, code, stdout, stderr)
		}
	}
	failures := map[string]error{
		"a non-zero exit": &AdvisoryFailedError{Reason: "it exited with status 3", Stderr: "boom"},
		"a timeout":       &AdvisoryFailedError{Reason: "it did not finish within 5m0s"},
		"a start failure": &AdvisoryFailedError{Reason: "it could not start: no such file"},
		"too much output": &AdvisoryFailedError{Reason: "it printed more than 1 MiB"},
		"a cancellation":  context.Canceled,
	}
	for name, failure := range failures {
		stubClassifier(t, "", failure)
		code, stdout, stderr := runClassify(t, root, "--change", "example")
		if code != 1 || stdout != "" || !strings.Contains(stderr, "nothing was written") {
			t.Fatalf("%s = %d, %q, %q", name, code, stdout, stderr)
		}
		if name == "a non-zero exit" && (!strings.Contains(stderr,
			"the classifier command failed: it exited with status 3") ||
			!strings.Contains(stderr, "boom")) {
			t.Fatalf("message = %q", stderr)
		}
	}
	other := errors.New("the signal context failed")
	stubClassifier(t, "", other)
	if code, _, stderr := runClassify(t, root, "--change", "example"); code != 2 || !strings.Contains(stderr,
		other.Error()) {
		t.Fatalf("another failure = %d, %q", code, stderr)
	}
	if readTestFile(t, root, classificationPathOfExample) != earlier {
		t.Fatal("a failed run changed the stored classification")
	}
	// Another command holds the project's advisory lock.
	unlock, err := lockProject(root, "advisory", syscall.LOCK_EX|syscall.LOCK_NB)
	if err != nil {
		t.Fatal(err)
	}
	stubClassifier(t, classifierRoutine, nil)
	code, _, stderr := runClassify(t, root, "--change", "example")
	unlock()
	if code != 1 || !strings.Contains(stderr, "another advisory or classification command is running") {
		t.Fatalf("busy = %d, %q", code, stderr)
	}
	// A change that is not active, and a stage that is missing its flags.
	if code, _, _ := runClassify(t, root, "--change", "missing"); code != 2 {
		t.Fatalf("unknown change = %d", code)
	}
	for _, arguments := range [][]string{
		{},
		{"--change", "example", "extra"},
		{"--change", "example", "--reason", "x"},
		{"--change", "example", "--override", "high", "--print-input"},
		{"--nonsense"},
	} {
		if code, _, _ := runClassify(t, root, arguments...); code != 2 {
			t.Fatalf("%v = %d", arguments, code)
		}
	}
}

// @verifies scn.approvalpolicy.b2148bbe4bcf.unit
func TestClassifyRefusesAnUncommittedClassifier(t *testing.T) {
	root := policyProject(t, policyJSON)
	run := stubClassifier(t, classifierRoutine, nil)
	mutateFile(t, root, "stele.config.json", `"node","classify.mjs"`, `"node","classify.mjs","--lenient"`)
	code, stdout, stderr := runClassify(t, root, "--change", "example")
	if code != 2 || stdout != "" || !strings.Contains(stderr, "a human reviews the policy and commits it") ||
		run.runs != 0 || fileExists(filepath.Join(root, classificationPathOfExample)) {
		t.Fatalf("uncommitted classifier = %d, %q, %q, runs %d", code, stdout, stderr, run.runs)
	}
	// A policy that was not at HEAD at all, and a configuration HEAD cannot parse.
	fixtureGit(t, root, "checkout", "--", "stele.config.json")
	writeFixture(t, root, "stele.config.json", `{"schemaVersion":1,"adapter":"openspec"}`+"\n")
	fixtureGit(t, root, "commit", "-q", "-am", "no policy")
	writeFixture(t, root, "stele.config.json", policyConfigFile(policyJSON))
	if code, _, _ := runClassify(t, root, "--change", "example"); code != 2 || run.runs != 0 {
		t.Fatalf("a policy that was never committed = %d, runs %d", code, run.runs)
	}
	writeFixture(t, root, "stele.config.json", "not json")
	fixtureGit(t, root, "commit", "-q", "-am", "broken")
	writeFixture(t, root, "stele.config.json", policyConfigFile(policyJSON))
	if err := requireCommittedPolicy(root, projectPolicy(diskFiles{}, root)); !errors.Is(err, errUncommittedPolicy) {
		t.Fatalf("unparseable HEAD = %v", err)
	}
	// A project without a classifier cannot classify.
	writeFixture(t, root, "stele.config.json", policyConfigFile(`{"version":1}`))
	if code, _, stderr := runClassify(t, root, "--change", "example"); code != 2 || !strings.Contains(stderr,
		"no classifier") {
		t.Fatalf("no classifier = %d, %q", code, stderr)
	}
}

// @verifies scn.approvalpolicy.079d0e33f6ed.unit
func TestAPersonOverridesARatingInEitherDirection(t *testing.T) {
	root := ratedProject(t, policyJSON, classifierHigh)
	classification := readTestFile(t, root, classificationPathOfExample)
	stubApprovalEnvironment(t, true, "")
	gitUserEmail = func(string) string { return "jens@example.com" }
	t.Cleanup(func() { gitUserEmail = func(string) string { return "" } })
	code, stdout, stderr := runClassify(t, root, "--change", "example", "--override", "routine", "--reason",
		"Read it, it is routine")
	if code != 0 || !strings.Contains(stdout, "✓ Jens overrode the rating of example to routine") {
		t.Fatalf("override = %d, %q, %q", code, stdout, stderr)
	}
	if rating := effectiveRatingNow(t, root); rating.Rating != ratingRoutine || rating.Source != ratingSourceOverride ||
		rating.Person.Reviewer != "Jens" || rating.Person.Email != "jens@example.com" || rating.Person.Via != viaCLI ||
		!rating.Current || rating.Reason != "Read it, it is routine" {
		t.Fatalf("rating after the first override = %#v", rating)
	}
	code, stdout, stderr = runClassify(t, root, "--change", "example", "--override", "high", "--reason", "No, high",
		"--by", "Ada", "--json")
	var decision PlanDecision
	if code != 0 || json.Unmarshal([]byte(stdout), &decision) != nil || decision.Reviewer != "Ada" ||
		decision.Email != "" {
		t.Fatalf("second override = %d, %q, %q", code, stdout, stderr)
	}
	if rating := effectiveRatingNow(t, root); rating.Rating != ratingHigh || rating.Person.Reviewer != "Ada" {
		t.Fatalf("rating after the second override = %#v", rating)
	}
	log := readChangeLog(t, root)
	if log.SchemaVersion != approvalLogPolicyVersion || len(log.Decisions) != 2 {
		t.Fatalf("log = %#v", log)
	}
	first := log.Decisions[0]
	if first.Kind != decisionKindRating || first.Via != viaCLI || first.Reviewer != "Jens" ||
		first.Email != "jens@example.com" || first.Rating != ratingRoutine ||
		first.Reason != "Read it, it is routine" ||
		first.PlanDigest == "" || !decisionIntact(first) || first.Scope.ID != "example" || len(first.Entries) != 0 {
		t.Fatalf("decision = %#v", first)
	}
	if readTestFile(t, root, classificationPathOfExample) != classification {
		t.Fatal("an override changed the stored classification")
	}
	// A review UI records an override with via ui.
	if _, err := RecordRatingOverride(RatingOverrideRequest{
		Root: root, Change: "example", Rating: ratingRoutine, Reason: "From the browser", Reviewer: "Ada", Via: viaUI,
		Date: "2026-10-04",
	}); err != nil {
		t.Fatal(err)
	}
	if rating := effectiveRatingNow(t, root); rating.Person.Via != viaUI || rating.Rating != ratingRoutine {
		t.Fatalf("rating after the UI override = %#v", rating)
	}
}

// @verifies scn.approvalpolicy.5dce25b7a24f.unit
func TestAnAgentCannotOverrideARatingAndAnOverrideExpiresWithThePlan(t *testing.T) {
	root := ratedProject(t, policyJSON, classifierHigh)
	for name, terminal := range map[string]bool{"confirmed in chat": true, "without a terminal": false} {
		stubApprovalEnvironment(t, terminal, "")
		arguments := []string{"--change", "example", "--override", "routine", "--reason", "x"}
		if name == "confirmed in chat" {
			arguments = append(arguments, "--confirmed-in-chat")
		}
		code, stdout, stderr := runClassify(t, root, arguments...)
		if code != 2 || stdout != "" || !strings.Contains(stderr, "a rating is overridden by a person") {
			t.Fatalf("%s = %d, %q, %q", name, code, stdout, stderr)
		}
	}
	if fileExists(filepath.Join(root, changeLogPath)) {
		t.Fatal("a refused override wrote the log")
	}
	stubApprovalEnvironment(t, true, "")
	gitUserName = func(string) string { return "" }
	if code, _, stderr := runClassify(t, root, "--change", "example", "--override", "routine", "--reason",
		"x"); code != 2 ||
		!strings.Contains(stderr, "no approver") {
		t.Fatalf("no approver = %d, %q", code, stderr)
	}
	for _, request := range []RatingOverrideRequest{
		{Rating: "low", Reason: "x"},
		{Rating: ratingHigh, Reason: ""},
		{Rating: ratingHigh, Reason: "a\nb"},
		{Rating: ratingHigh, Reason: "x", Reviewer: ""},
		{Rating: ratingHigh, Reason: "x", Reviewer: "Ada", Change: "missing"},
	} {
		request.Root, request.Via = root, viaCLI
		if request.Change == "" {
			request.Change = "example"
		}
		if _, err := RecordRatingOverride(request); err == nil {
			t.Fatalf("%#v was recorded", request)
		}
	}
	if _, err := RecordRatingOverride(RatingOverrideRequest{
		Root: root, Change: "example", Rating: ratingRoutine, Reason: "x", Reviewer: "Ada", Via: viaAgentConfirmed,
	}); err == nil {
		t.Fatal("an agent's override was recorded")
	}
	if _, err := RecordRatingOverride(RatingOverrideRequest{
		Root: root, Change: "example", Rating: ratingRoutine, Reason: "A person read it", Reviewer: "Ada", Via: viaCLI,
	}); err != nil {
		t.Fatal(err)
	}
	if rating := effectiveRatingNow(t, root); rating.Rating != ratingRoutine || rating.Source != ratingSourceOverride {
		t.Fatalf("rating = %#v", rating)
	}
	mutateFile(t, root, changeSpecPath, "an error is reported", "an error is raised")
	rating := effectiveRatingNow(t, root)
	if rating.Rating != ratingUnrated || rating.Current || !strings.Contains(rating.Note,
		"earlier version of the plan") {
		t.Fatalf("rating after the edit = %#v", rating)
	}
	// An override of an edited log is not used, and a broken log is ignored.
	log := readChangeLog(t, root)
	log.Decisions[0].Reason = "forged"
	if err := writeJSON(filepath.Join(root, changeLogPath), log); err != nil {
		t.Fatal(err)
	}
	if _, found := currentOverride(diskFiles{}, filepath.Join(root, changePlanPath), "x"); found {
		t.Fatal("an override for another plan content was found")
	}
	writeFixture(t, root, changeLogPath, "not json")
	if _, found := currentOverride(diskFiles{}, filepath.Join(root, changePlanPath), "x"); found {
		t.Fatal("an override was read from a broken log")
	}
	if _, err := RecordRatingOverride(RatingOverrideRequest{
		Root: root, Change: "example", Rating: ratingRoutine, Reason: "x", Reviewer: "Ada", Via: viaCLI,
	}); err == nil {
		t.Fatal("an override was recorded over a broken log")
	}
}

// @verifies scn.approvalpolicy.4c1c4cb0f007.unit
func TestOnlyClassifyRunsTheClassifier(t *testing.T) {
	root := threeEntryPlan(t)
	marker := filepath.Join(root, "ran.txt")
	command, _ := json.Marshal([]string{"sh", "-c", "echo ran >> ran.txt; echo '{}'"})
	policy := `{"version":1,"classifier":{"command":` + string(command) +
		`},"ratings":{"routine":["ui","cli","policy"]}}`
	writeFixture(t, root, "stele.config.json", policyConfigFile(policy))
	commitFixture(t, root)
	stubApprovalEnvironment(t, false, "")
	if code, _, stderr := runApprove(t, root, "--change", "example", "--show"); code != 0 {
		t.Fatalf("show = %d, %q", code, stderr)
	}
	if code, _, _ := runApprove(t, root, "--change", "example", "--policy"); code != 2 {
		t.Fatal("an unrated plan was approved by the policy")
	}
	if code, _, _ := runApprove(t, root, "--change", "example", "--confirmed-in-chat", "--expect-digest",
		planDigest(t, root)); code != 2 {
		t.Fatal("an unrated plan was approved in chat")
	}
	if _, err := ComposeReviewSnapshot(root, planReviewRequest); err != nil {
		t.Fatal(err)
	}
	verifyFixture(t, root, "proposal")
	if _, err := ListEvents(root, EventQuery{}); err != nil {
		t.Fatal(err)
	}
	if _, err := ComputeArchiveEligibility(root, "example"); err != nil {
		t.Fatal(err)
	}
	composeApprovalAudit(root, changeScope("example")) //nolint:errcheck // Only the absence of a run matters.
	if fileExists(marker) {
		t.Fatalf("a command other than stele classify ran the classifier: %s", readTestFile(t, root, "ran.txt"))
	}
	// stele classify does, and the empty object it printed is an invalid classification.
	if code, _, stderr := runClassify(t, root, "--change", "example"); code != 1 || !fileExists(marker) ||
		!strings.Contains(stderr, "invalid classification") {
		t.Fatalf("classify = %d, %q", code, stderr)
	}
}

func TestAnEditedClassificationCountsAsMissing(t *testing.T) {
	root := ratedProject(t, policyJSON, classifierHigh)
	stored := storedClassification(t, root)
	for name, mutate := range map[string]func(){
		"edited rating": func() {
			mutateFile(t, root, classificationPathOfExample, `"rating": "high"`, `"rating": "routine"`)
		},
		"not JSON": func() { writeFixture(t, root, classificationPathOfExample, "{") },
		"invalid":  func() { writeFixture(t, root, classificationPathOfExample, `{"schemaVersion":1}`) },
		"another change": func() {
			other := stored
			other.Change = "elsewhere"
			other.Digest = classificationDigest(other)
			content, _ := MarshalDeterministic(other)
			writeFixture(t, root, classificationPathOfExample, string(content))
		},
		"another command": func() {
			content, _ := MarshalDeterministic(stored)
			writeFixture(t, root, classificationPathOfExample, string(content))
			mutateFile(t, root, "classify.mjs", "classifier", "other classifier")
		},
		"a directory": func() {
			if err := os.RemoveAll(filepath.Join(root, classificationPathOfExample)); err != nil {
				t.Fatal(err)
			}
			if err := os.Mkdir(filepath.Join(root, classificationPathOfExample), 0o755); err != nil {
				t.Fatal(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			if err := os.RemoveAll(filepath.Join(root, classificationPathOfExample)); err != nil {
				t.Fatal(err)
			}
			content, _ := MarshalDeterministic(stored)
			writeFixture(t, root, classificationPathOfExample, string(content))
			writeFixture(t, root, "classify.mjs", "// the classifier\n")
			mutate()
			if rating := effectiveRatingNow(t, root); rating.Rating != ratingUnrated || rating.Current ||
				rating.Note == "" {
				t.Fatalf("rating = %#v", rating)
			}
		})
	}
	// A policy without a classifier ignores a stored classification, and one without ratings rates nothing.
	if err := os.RemoveAll(filepath.Join(root, classificationPathOfExample)); err != nil {
		t.Fatal(err)
	}
	content, _ := MarshalDeterministic(stored)
	writeFixture(t, root, classificationPathOfExample, string(content))
	writeFixture(t, root, "stele.config.json", policyConfigFile(`{"version":1,"ratings":{"routine":["ui","cli"]}}`))
	if rating := effectiveRatingNow(t, root); rating.Rating != ratingUnrated ||
		!strings.Contains(rating.Note, "no classifier") {
		t.Fatalf("rating = %#v", rating)
	}
	writeFixture(t, root, "stele.config.json", policyConfigFile(`{"version":1,"rules":[{"id":"a","maxScenarios":1}]}`))
	if rating := effectiveRatingNow(t, root); rating.Rating != ratingUnrated ||
		!strings.Contains(rating.Note, "no classifier and no ratings") {
		t.Fatalf("rating = %#v", rating)
	}
}

func TestClassifyAndOverrideReportWhatTheyCannotRead(t *testing.T) {
	root := policyProject(t, policyJSON)
	stubClassifier(t, classifierRoutine, nil)
	// A configuration that cannot be read stops every mode.
	good := readTestFile(t, root, "stele.config.json")
	writeFixture(t, root, "stele.config.json", "not json")
	for _, arguments := range [][]string{
		{"--change", "example"}, {"--change", "example", "--print-input"},
	} {
		if code, _, stderr := runClassify(t, root, arguments...); code != 2 || !strings.Contains(stderr,
			"invalid stele.config.json") {
			t.Fatalf("%v = %d, %q", arguments, code, stderr)
		}
	}
	if _, err := RecordRatingOverride(RatingOverrideRequest{
		Root: root, Change: "example", Rating: ratingHigh, Reason: "x", Reviewer: "Ada", Via: viaCLI,
	}); err == nil {
		t.Fatal("an override was recorded without a readable configuration")
	}
	writeFixture(t, root, "stele.config.json", good)
	// A review that cannot be composed stops the classifier before it runs.
	writeFixture(t, root, defaultReviewRecordPath, "not json")
	for _, arguments := range [][]string{{"--change", "example"}, {"--change", "example", "--print-input"}} {
		if code, _, stderr := runClassify(t, root, arguments...); code != 2 || !strings.Contains(stderr, "invalid") {
			t.Fatalf("%v = %d, %q", arguments, code, stderr)
		}
	}
	if err := os.Remove(filepath.Join(root, defaultReviewRecordPath)); err != nil {
		t.Fatal(err)
	}
	// The working directory is the default root.
	original := currentWorkingDirectory
	t.Cleanup(func() { currentWorkingDirectory = original })
	currentWorkingDirectory = func() (string, error) { return "", errors.New("cwd failed") }
	var stderr bytes.Buffer
	if code := classifyCommand([]string{"--change", "example"}, &bytes.Buffer{}, &stderr); code != 2 ||
		!strings.Contains(stderr.String(), "cwd failed") {
		t.Fatalf("no working directory = %d, %q", code, stderr.String())
	}
	currentWorkingDirectory = original
	// Neither the project mutation lock nor a cancelled run lets a classification or an override be written.
	lockDirectory := projectLockDirectory
	t.Cleanup(func() { projectLockDirectory = lockDirectory })
	blocked := filepath.Join(t.TempDir(), "file")
	writeFixture(t, filepath.Dir(blocked), "file", "")
	projectLockDirectory = func() string { return filepath.Join(blocked, "locks") }
	if err := storeClassification(t.Context(), root, ClassificationV1{Change: "example"}); err == nil ||
		!strings.Contains(err.Error(), "project lock") {
		t.Fatalf("store under a broken lock = %v", err)
	}
	if _, err := RecordRatingOverride(RatingOverrideRequest{
		Root: root, Change: "example", Rating: ratingHigh, Reason: "x", Reviewer: "Ada", Via: viaCLI,
	}); err == nil || !strings.Contains(err.Error(), "project lock") {
		t.Fatalf("override under a broken lock = %v", err)
	}
	if _, err := ClassifyChange(t.Context(), ClassifyRequest{Root: root, Change: "example"}); err == nil ||
		!strings.Contains(err.Error(), "project lock") {
		t.Fatalf("classify under a broken lock = %v", err)
	}
	projectLockDirectory = lockDirectory
	cancelled, cancel := context.WithCancel(t.Context())
	cancel()
	if err := storeClassification(cancelled, root, ClassificationV1{Change: "example"}); !errors.Is(err,
		context.Canceled) {
		t.Fatalf("store after cancellation = %v", err)
	}
	if fileExists(filepath.Join(root, classificationPathOfExample)) {
		t.Fatal("a failed store wrote the classification")
	}
}

func TestAStoredClassificationOfAnotherVersionIsInvalid(t *testing.T) {
	root := ratedProject(t, policyJSON, classifierRoutine)
	stored := storedClassification(t, root)
	stored.SchemaVersion = 2
	stored.Digest = classificationDigest(stored)
	content, _ := MarshalDeterministic(stored)
	writeFixture(t, root, classificationPathOfExample, string(content))
	if rating := effectiveRatingNow(t, root); rating.Rating != ratingUnrated ||
		!strings.Contains(rating.Note, "schemaVersion must be 1") {
		t.Fatalf("rating = %#v", rating)
	}
	stored.SchemaVersion, stored.CommandDigest = 1, ""
	stored.Digest = classificationDigest(stored)
	content, _ = MarshalDeterministic(stored)
	writeFixture(t, root, classificationPathOfExample, string(content))
	if rating := effectiveRatingNow(t, root); !strings.Contains(rating.Note,
		"planDigest, commandDigest, and generatedAt are required") {
		t.Fatalf("rating = %#v", rating)
	}
}
