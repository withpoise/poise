package stele

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
)

const plantedGitHubToken = "ghs_PLANTEDexampleTOKEN000"

// fakeGitHub is a stateful stand-in for the GitHub REST API subset that
// publishing uses. It records every request.
type fakeGitHub struct {
	mu          sync.Mutex
	requests    []string
	runs        map[string]int64
	annotations map[int64]int
	conclusions map[int64]string
	summaries   map[int64]string
	labels      []string
	defined     map[string]bool
	comments    []map[string]any
	dispatches  []map[string]any
	fail        string
	nextID      int64
}

var fakeCheckRunPath = regexp.MustCompile(`^/repos/library/shelf/check-runs/(\d+)$`)

func newFakeGitHub(t *testing.T) (*fakeGitHub, *httptest.Server) {
	t.Helper()
	fake := &fakeGitHub{
		runs: map[string]int64{}, annotations: map[int64]int{}, conclusions: map[int64]string{},
		summaries: map[int64]string{}, defined: map[string]bool{}, nextID: 100,
	}
	server := httptest.NewServer(http.HandlerFunc(fake.serve))
	t.Cleanup(server.Close)
	return fake, server
}

func (fake *fakeGitHub) serve(response http.ResponseWriter, request *http.Request) {
	fake.mu.Lock()
	defer fake.mu.Unlock()
	route := request.Method + " " + request.URL.Path
	fake.requests = append(fake.requests, route)
	if fake.fail != "" && strings.HasPrefix(route, fake.fail) {
		http.Error(response, "denied for "+request.Header.Get("Authorization"), http.StatusInternalServerError)
		return
	}
	var body map[string]any
	_ = json.NewDecoder(request.Body).Decode(&body)
	// GitHub refuses a check run whose output carries "annotations": null.
	if output, ok := body["output"].(map[string]any); ok {
		if annotations, present := output["annotations"]; present && annotations == nil {
			http.Error(response, "For 'properties/annotations', nil is not an array.", http.StatusUnprocessableEntity)
			return
		}
	}
	path := request.URL.Path
	switch {
	case request.Method == http.MethodGet && strings.HasSuffix(path, "/check-runs"):
		runs := []map[string]any{}
		if id, found := fake.runs[request.URL.Query().Get("check_name")]; found {
			runs = append(runs, map[string]any{"id": id})
		}
		writeFakeJSON(response, map[string]any{"check_runs": runs})
	case request.Method == http.MethodPost && path == "/repos/library/shelf/check-runs":
		fake.nextID++
		name, _ := body["name"].(string)
		fake.runs[name] = fake.nextID
		fake.record(fake.nextID, body)
		writeFakeJSON(response, map[string]any{"id": fake.nextID})
	case request.Method == http.MethodPatch && fakeCheckRunPath.MatchString(path):
		id, _ := strconv.ParseInt(fakeCheckRunPath.FindStringSubmatch(path)[1], 10, 64)
		fake.record(id, body)
		writeFakeJSON(response, map[string]any{"id": id})
	case strings.HasSuffix(path, "/comments"):
		page, _ := strconv.Atoi(request.URL.Query().Get("page"))
		start, end := (page-1)*100, min(page*100, len(fake.comments))
		if end < len(fake.comments) {
			response.Header().Set("Link", `<next>; rel="next"`)
		}
		writeFakeJSON(response, fake.comments[min(start, end):end])
	case request.Method == http.MethodGet && strings.HasSuffix(path, "/issues/12/labels"):
		named := []map[string]string{}
		for _, label := range fake.labels {
			named = append(named, map[string]string{"name": label})
		}
		writeFakeJSON(response, named)
	case request.Method == http.MethodPost && strings.HasSuffix(path, "/issues/12/labels"):
		labels, _ := body["labels"].([]any)
		for _, label := range labels {
			name, _ := label.(string)
			fake.labels = append(fake.labels, name)
		}
		writeFakeJSON(response, []any{})
	case request.Method == http.MethodDelete && strings.Contains(path, "/issues/12/labels/"):
		name, _ := url.PathUnescape(path[strings.LastIndex(path, "/")+1:])
		fake.labels = slices.DeleteFunc(fake.labels, func(label string) bool { return label == name })
		writeFakeJSON(response, []any{})
	case request.Method == http.MethodGet && strings.HasPrefix(path, "/repos/library/shelf/labels/"):
		name, _ := url.PathUnescape(path[strings.LastIndex(path, "/")+1:])
		if !fake.defined[name] {
			http.Error(response, `{"message":"Not Found"}`, http.StatusNotFound)
			return
		}
		writeFakeJSON(response, map[string]string{"name": name})
	case request.Method == http.MethodPost && path == "/repos/library/shelf/labels":
		name, _ := body["name"].(string)
		fake.defined[name] = true
		writeFakeJSON(response, body)
	case request.Method == http.MethodPost && path == "/repos/library/shelf/dispatches":
		fake.dispatches = append(fake.dispatches, body)
		response.WriteHeader(http.StatusNoContent)
	default:
		http.Error(response, "unexpected "+route, http.StatusTeapot)
	}
}

func (fake *fakeGitHub) record(id int64, body map[string]any) {
	if conclusion, ok := body["conclusion"].(string); ok {
		fake.conclusions[id] = conclusion
	}
	output, _ := body["output"].(map[string]any)
	if summary, ok := output["summary"].(string); ok {
		fake.summaries[id] = summary
	}
	annotations, _ := output["annotations"].([]any)
	fake.annotations[id] += len(annotations)
}

func writeFakeJSON(response http.ResponseWriter, value any) {
	response.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(response).Encode(value)
}

func (fake *fakeGitHub) requestsMatching(prefix string) []string {
	fake.mu.Lock()
	defer fake.mu.Unlock()
	return slices.DeleteFunc(slices.Clone(fake.requests), func(request string) bool {
		return !strings.HasPrefix(request, prefix)
	})
}

// githubActions makes publishing see GitHub Actions with the planted token,
// the fake's URL, and an event payload.
func githubActions(t *testing.T, server *httptest.Server, payload map[string]any) githubEnvironment {
	t.Helper()
	path := filepath.Join(t.TempDir(), "event.json")
	content, _ := json.Marshal(payload)
	if err := os.WriteFile(path, content, 0o644); err != nil {
		t.Fatal(err)
	}
	environment := githubEnvironment{
		actions: true, token: plantedGitHubToken, repository: "library/shelf", eventPath: path,
		apiURL: server.URL, baseRef: "main",
	}
	useGitHubEnvironment(t, environment)
	return environment
}

func useGitHubEnvironment(t *testing.T, environment githubEnvironment) {
	t.Helper()
	original := readGitHubEnvironment
	t.Cleanup(func() { readGitHubEnvironment = original })
	readGitHubEnvironment = func() githubEnvironment { return environment }
}

// pullRequestPayload is the event payload of pull request 12 at a head.
func pullRequestPayload(head string) map[string]any {
	return map[string]any{"pull_request": map[string]any{
		"number": 12, "draft": false, "head": map[string]any{
			"sha":  head,
			"repo": map[string]any{"full_name": "library/shelf"},
		},
	}}
}

// writeGateOutput writes a report and summary as `stele check` writes them.
func writeGateOutput(t *testing.T, directory, scope, verdict string, diagnostics []Diagnostic, summary string) {
	t.Helper()
	report, _ := json.Marshal(Report{Verdict: verdict, Diagnostics: diagnostics})
	writeFixture(t, directory, scope+".json", string(report))
	writeFixture(t, directory, scope+".md", summary)
}

func sourcedDiagnostic(code, severity, path string, line int) Diagnostic {
	return Diagnostic{Code: code, Severity: severity, Message: code + " at " + path, Source: &Source{
		Path: path,
		Line: line,
	}}
}

func runPublish(t *testing.T, root string, arguments ...string) (int, string, string) {
	t.Helper()
	return runCommand(t, append([]string{"github", "publish", "--root", root}, arguments...)...)
}

// @verifies scn.githubintegration.93597a4cdabf.unit
func TestGitHubPublishingIsSkippedWithoutAToken(t *testing.T) {
	fake, server := newFakeGitHub(t)
	root := t.TempDir()
	writeGateOutput(t, filepath.Join(root, "artifacts/stele"), "reserve-books", "pass", nil, "### reserve-books\n")
	for _, environment := range []githubEnvironment{
		{apiURL: server.URL},
		{actions: true, apiURL: server.URL},
		{actions: true, token: plantedGitHubToken, apiURL: server.URL},
	} {
		useGitHubEnvironment(t, environment)
		code, _, stderr := runPublish(t, root, "--from", "artifacts/stele")
		if code != 0 || !strings.Contains(stderr, "GitHub publishing skipped") {
			t.Fatalf("%#v: %d %s", environment, code, stderr)
		}
	}
	fork := map[string]any{"pull_request": map[string]any{
		"number": 12, "head": map[string]any{"sha": "abc", "repo": map[string]any{"full_name": "someone/shelf"}},
	}}
	githubActions(t, server, fork)
	if code, _, stderr := runPublish(t, root, "--from", "artifacts/stele"); code != 0 || !strings.Contains(stderr,
		"another repository") {
		t.Fatalf("fork: %d %s", code, stderr)
	}
	if len(fake.requestsMatching("")) != 0 {
		t.Fatalf("requests = %v", fake.requests)
	}
}

// @verifies scn.githubintegration.096f7e8490db.unit
func TestGitHubPublishingNeverRevealsTheToken(t *testing.T) {
	fake, server := newFakeGitHub(t)
	root := t.TempDir()
	directory := filepath.Join(root, "artifacts/stele")
	writeGateOutput(t, directory, "a-change", "pass", nil, "### a-change\n")
	writeGateOutput(t, directory, "b-change", "fail", nil, "### b-change\n")
	githubActions(t, server, map[string]any{"after": strings.Repeat("c", 40)})
	fake.fail = "GET /repos/library/shelf/commits/" + strings.Repeat("c", 40) + "/check-runs"
	fake.runs["Stele / b-change"] = 7
	code, stdout, stderr := runPublish(t, root, "--from", "artifacts/stele", "--json", "--output-file",
		"out/github.json")
	written := readTestFile(t, root, "out/github.json")
	for name, text := range map[string]string{"stdout": stdout, "stderr": stderr, "document": written} {
		if strings.Contains(text, plantedGitHubToken) {
			t.Fatalf("%s reveals the token:\n%s", name, text)
		}
	}
	if code != 2 || !strings.Contains(stderr, "Bearer ***") {
		t.Fatalf("failing publish: %d %s", code, stderr)
	}
	fake.fail = ""
	fake.requests = nil
	if code, _, stderr := runPublish(t, root, "--from", "artifacts/stele"); code != 0 {
		t.Fatalf("publish: %d %s", code, stderr)
	}
	if got := fake.requestsMatching("PATCH"); len(got) != 1 {
		t.Fatalf("the other publication was not made: %v", fake.requests)
	}
}

// githubRepository is a Git repository whose origin/main has no change, with
// the threeEntryPlan change committed on HEAD.
func githubRepository(t *testing.T, prepare func(root string)) (string, string) {
	t.Helper()
	root := threeEntryPlan(t)
	writeFixture(t, root, ".gitignore", "artifacts/\nnode_modules/\n")
	fixtureGit(t, root, "init", "--quiet")
	fixtureGit(t, root, "commit", "--quiet", "--allow-empty", "--message", "base")
	fixtureGit(t, root, "branch", "-M", "main")
	fixtureGit(t, root, "update-ref", "refs/remotes/origin/main", "refs/heads/main")
	prepare(root)
	fixtureGit(t, root, "add", ".")
	fixtureGit(t, root, "commit", "--quiet", "--message", "change")
	return root, strings.TrimSpace(fixtureGit(t, root, "rev-parse", "HEAD"))
}

// @verifies scn.githubintegration.17b1ad3977e5.unit
func TestGitHubPublicationsArePlannedOffline(t *testing.T) {
	fake, server := newFakeGitHub(t)
	start := true
	root, head := githubRepository(t, func(root string) {
		approveExample(t, root, &start)
		writeGateOutput(t, filepath.Join(root, "gate"), "example", "pass",
			[]Diagnostic{sourcedDiagnostic("PLAN_UNAPPROVED", "warning", "openspec/changes/example/linkage-plan.json",
				3)},
			"### example\n")
	})
	environment := githubActions(t, server, pullRequestPayload(head))
	environment.token = ""
	useGitHubEnvironment(t, environment)
	_, first, _ := runPublish(t, root, "--from", "gate", "--dry-run", "--json")
	code, second, stderr := runPublish(t, root, "--from", "gate", "--dry-run", "--json")
	var publication GitHubPublication
	if code != 0 || first != second || !decodeJSONString(first, &publication) || len(publication.CheckRuns) != 1 ||
		!slices.Equal(publication.Labels.Derived, []string{labelPlanApproved, labelStartImplementation}) ||
		publication.PullRequest.Number != 12 {
		t.Fatalf("dry run: %d %s %s", code, first, stderr)
	}
	if len(fake.requestsMatching("")) != 0 {
		t.Fatalf("a dry run sent %v", fake.requests)
	}
}

// @verifies scn.githubintegration.ccf04e052934.unit
func TestAFailingChangeIsPublishedAsAFailedCheckWithAnnotations(t *testing.T) {
	fake, server := newFakeGitHub(t)
	root := t.TempDir()
	summary := "### reserve-books — FAILED\n\nThe hold rule failed.\n"
	writeGateOutput(t, filepath.Join(root, "gate"), "reserve-books", "fail", []Diagnostic{
		sourcedDiagnostic("EVIDENCE_FAILED", "error", "openspec/changes/reserve-books/specs/loans/spec.md", 12),
		sourcedDiagnostic("ANCHOR_UNUSED", "warning", "internal/loans/holds.go", 40),
		{Code: "PLAN_NOTE", Severity: "info", Message: "unsourced"},
	}, summary)
	githubActions(t, server, map[string]any{"after": "abc"})
	code, stdout, stderr := runPublish(t, root, "--from", "gate", "--json")
	var publication GitHubPublication
	if code != 0 || !decodeJSONString(stdout, &publication) || len(publication.CheckRuns) != 1 {
		t.Fatalf("publish: %d %s %s", code, stdout, stderr)
	}
	run := publication.CheckRuns[0]
	if run.Name != "Stele / reserve-books" || run.Conclusion != "failure" || run.Annotations != 2 ||
		fake.summaries[run.ID] != summary || fake.conclusions[run.ID] != "failure" || fake.annotations[run.ID] != 2 ||
		run.Title != "reserve-books — FAILED" {
		t.Fatalf("check run = %#v, fake = %#v", run, fake)
	}
	runs, err := planCheckRuns(filepath.Join(root, "gate"))
	if err != nil || runs[0].annotations[0].Level != "failure" || runs[0].annotations[1].Level != "warning" ||
		runs[0].annotations[0].Path != "openspec/changes/reserve-books/specs/loans/spec.md" ||
		runs[0].annotations[0].StartLine != 12 {
		t.Fatalf("annotations = %#v, %v", runs, err)
	}
}

// @verifies scn.githubintegration.c4bdc5afe255.unit
func TestARerunUpdatesTheCheckRun(t *testing.T) {
	fake, server := newFakeGitHub(t)
	root := t.TempDir()
	writeGateOutput(t, filepath.Join(root, "gate"), "reserve-books", "pass", nil, "### reserve-books\n")
	githubActions(t, server, map[string]any{"after": "abc"})
	for range 2 {
		if code, _, stderr := runPublish(t, root, "--from", "gate"); code != 0 {
			t.Fatalf("publish: %d %s", code, stderr)
		}
	}
	if len(fake.runs) != 1 || len(fake.requestsMatching("POST /repos/library/shelf/check-runs")) != 1 ||
		len(fake.requestsMatching("PATCH")) != 1 {
		t.Fatalf("requests = %v", fake.requests)
	}
}

// @verifies scn.githubintegration.61c9f62241b3.unit
func TestManyAnnotationsAreSentInBatches(t *testing.T) {
	fake, server := newFakeGitHub(t)
	root := t.TempDir()
	diagnostics := make([]Diagnostic, 0, 520)
	for line := 1; line <= 520; line++ {
		diagnostics = append(diagnostics, sourcedDiagnostic("EVIDENCE_FAILED", "error", "src/shelf.go", line))
	}
	writeGateOutput(t, filepath.Join(root, "gate"), "many", "fail", diagnostics[:120], "")
	writeGateOutput(t, filepath.Join(root, "more"), "most", "fail", diagnostics, "")
	githubActions(t, server, map[string]any{"after": "abc"})
	code, stdout, stderr := runPublish(t, root, "--from", "gate", "--json")
	var publication GitHubPublication
	if code != 0 || !decodeJSONString(stdout, &publication) || fake.annotations[publication.CheckRuns[0].ID] != 120 ||
		len(fake.requestsMatching("POST")) != 1 || len(fake.requestsMatching("PATCH")) != 2 ||
		publication.CheckRuns[0].Title != "Stele fail" {
		t.Fatalf("publish: %d %s %s %v", code, stdout, stderr, fake.requests)
	}
	runs, _ := planCheckRuns(filepath.Join(root, "more"))
	if runs[0].Annotations != 500 || runs[0].AnnotationsLeftOut != 20 {
		t.Fatalf("bounded run = %#v", runs[0])
	}
}

func TestCheckRunsReportUnreadableReports(t *testing.T) {
	root := t.TempDir()
	writeFixture(t, root, "gate/broken.json", "{")
	if _, err := planCheckRuns(filepath.Join(root, "gate")); err == nil || !strings.Contains(err.Error(),
		"broken.json") {
		t.Fatalf("unreadable report = %v", err)
	}
	useGitHubEnvironment(t, githubEnvironment{})
	if code, _, stderr := runPublish(t, root, "--from", "gate", "--dry-run"); code != 2 || !strings.Contains(stderr,
		"broken.json") {
		t.Fatalf("command: %d %s", code, stderr)
	}
}

// specComment is a review comment on a line of the example delta
// specification at a commit.
func specComment(id int64, line any, commit string, reply int64) map[string]any {
	return map[string]any{
		"id": id, "html_url": fmt.Sprintf("https://github.example/library/shelf/pull/12#discussion_r%d", id),
		"path": "openspec/changes/example/specs/demo/spec.md", "line": line, "side": "RIGHT", "commit_id": commit,
		"in_reply_to_id": reply, "user": map[string]any{"login": "ada"}, "body": "Should holds expire? SECRET-BODY",
	}
}

// exampleSpecLines finds the lines of the example specification.
func exampleSpecLines(t *testing.T, root string) (requirementText, scenarioThen, purpose int) {
	t.Helper()
	for index, line := range strings.Split(readTestFile(t, root, "openspec/changes/example/specs/demo/spec.md"), "\n") {
		switch {
		case strings.Contains(line, "SHALL") && requirementText == 0:
			requirementText = index + 1
		case strings.Contains(line, "**THEN**") && scenarioThen == 0:
			scenarioThen = index + 1
		case strings.HasPrefix(line, "## ") && purpose == 0:
			purpose = index + 1
		}
	}
	return requirementText, scenarioThen, purpose
}

// @verifies scn.githubintegration.d0dea53fc6ed.unit
func TestReviewCommentsMapToTheirVerificationIDs(t *testing.T) {
	fake, server := newFakeGitHub(t)
	root, head := githubRepository(t, func(string) {})
	text, then, heading := exampleSpecLines(t, root)
	fake.comments = []map[string]any{
		specComment(1, then, head, 0), specComment(2, text, head, 0), specComment(3, heading, head, 0),
		specComment(4, nil, head, 1),
		{"id": 5, "path": "src/demo.mts", "line": 1, "commit_id": head, "user": map[string]any{"login": "ada"}},
	}
	for id := int64(10); id < 260; id++ {
		fake.comments = append(fake.comments, specComment(id, then, head, 0))
	}
	githubActions(t, server, pullRequestPayload(head))
	code, stdout, stderr := runPublish(t, root, "--from", "none", "--json")
	var publication GitHubPublication
	if code != 0 || !decodeJSONString(stdout, &publication) || len(publication.Comments.Items) != 254 {
		t.Fatalf("publish: %d %.400s %s", code, stdout, stderr)
	}
	items := publication.Comments.Items
	if items[0].VerificationID != evidenceScenarioID || items[0].State != "mapped" ||
		items[1].VerificationID != "req.demo.aaaaaaaaaaaa" || items[2].State != "file" ||
		items[2].VerificationID != "" ||
		items[3].VerificationID != evidenceScenarioID || items[3].Author != "ada" || publication.Comments.Partial {
		t.Fatalf("mapping = %#v", items[:4])
	}
	if strings.Contains(stdout, "SECRET-BODY") {
		t.Fatal("a comment body was copied")
	}
}

// @verifies scn.githubintegration.8bf93b2caec7.unit
func TestCommentsOnOlderCommitsAreOutdated(t *testing.T) {
	fake, server := newFakeGitHub(t)
	root, head := githubRepository(t, func(string) {})
	_, then, _ := exampleSpecLines(t, root)
	fake.comments = []map[string]any{specComment(1, then, "0000000", 0), specComment(2, nil, head, 0)}
	githubActions(t, server, pullRequestPayload(head))
	code, stdout, _ := runPublish(t, root, "--from", "none", "--json")
	var publication GitHubPublication
	if code != 0 || !decodeJSONString(stdout, &publication) || len(publication.Comments.Items) != 2 ||
		publication.Comments.Items[0].State != "outdated" || publication.Comments.Items[0].VerificationID != "" ||
		publication.Comments.Items[1].State != "outdated" || strings.Contains(stdout, "SECRET-BODY") {
		t.Fatalf("publish: %d %s", code, stdout)
	}
	client := githubClient{base: server.URL, token: plantedGitHubToken, repository: "library/shelf"}
	fake.comments = make([]map[string]any, 3100)
	for index := range fake.comments {
		fake.comments[index] = map[string]any{"id": index, "path": "README.md"}
	}
	mapping, err := client.mapReviewComments(12, head, root)
	if err != nil || !mapping.Partial {
		t.Fatalf("bounded mapping = %#v, %v", mapping.Partial, err)
	}
	fake.fail = "GET"
	if _, err := client.mapReviewComments(12, head, root); err == nil {
		t.Fatal("a failed read was not reported")
	}
}

// @verifies scn.githubintegration.4c4d3c79516d.unit
func TestAnApprovalThatAsksToStartIsLabelled(t *testing.T) {
	fake, server := newFakeGitHub(t)
	start := true
	root, head := githubRepository(t, func(root string) { approveExample(t, root, &start) })
	fake.labels = []string{"needs-design"}
	githubActions(t, server, pullRequestPayload(head))
	if code, stdout, stderr := runPublish(t, root, "--from", "none"); code != 0 {
		t.Fatalf("publish: %d %s %s", code, stdout, stderr)
	}
	if !reflect.DeepEqual(fake.labels, []string{"needs-design", labelPlanApproved, labelStartImplementation}) ||
		!fake.defined[labelPlanApproved] {
		t.Fatalf("labels = %v, defined = %v", fake.labels, fake.defined)
	}
}

// @verifies scn.githubintegration.15fbd8a6e887.unit
func TestAManagedLabelThatNoLongerHoldsIsRemoved(t *testing.T) {
	fake, server := newFakeGitHub(t)
	root, head := githubRepository(t, func(string) {})
	fake.labels = []string{labelPlanApproved, "needs-design"}
	githubActions(t, server, pullRequestPayload(head))
	code, stdout, stderr := runPublish(t, root, "--from", "none", "--json")
	var publication GitHubPublication
	if code != 0 || !decodeJSONString(stdout, &publication) ||
		!reflect.DeepEqual(fake.labels, []string{"needs-design"}) ||
		!slices.Equal(publication.Labels.Remove, []string{labelPlanApproved}) {
		t.Fatalf("publish: %d %s %s, labels = %v", code, stdout, stderr, fake.labels)
	}
}

// @verifies scn.githubintegration.5d7be893b57c.unit
func TestChangesRequestedAndArchiveAreLabelled(t *testing.T) {
	fake, server := newFakeGitHub(t)
	root, head := githubRepository(t, func(root string) {
		approveExample(t, root, nil)
		recordDecision(t, root, ReviewSelection{}, "changes-requested")
	})
	githubActions(t, server, pullRequestPayload(head))
	if code, _, stderr := runPublish(t, root, "--from", "none"); code != 0 {
		t.Fatalf("publish: %d %s", code, stderr)
	}
	if !slices.Contains(fake.labels, labelChangesRequested) {
		t.Fatalf("labels after changes requested = %v", fake.labels)
	}
	archive := filepath.Join(root, "openspec/changes/archive")
	if err := os.MkdirAll(archive, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(root, "openspec/changes/example"), filepath.Join(archive,
		"2026-10-03-example")); err != nil {
		t.Fatal(err)
	}
	if code, _, stderr := runPublish(t, root, "--from", "none"); code != 0 {
		t.Fatalf("publish: %d %s", code, stderr)
	}
	if !slices.Equal(fake.labels, []string{labelArchived}) {
		t.Fatalf("labels after the archive = %v", fake.labels)
	}
}

// @verifies scn.githubintegration.5811ac079828.unit
func TestThePushedEventsAreDispatched(t *testing.T) {
	fake, server := newFakeGitHub(t)
	start := true
	root, head := githubRepository(t, func(root string) {
		approveExample(t, root, &start)
		recordDecision(t, root, ReviewSelection{}, "changes-requested")
		writeFixture(t, root, "stele.config.json",
			`{"schemaVersion":1,"adapter":"openspec","github":{"dispatch":true}}`)
	})
	base := strings.TrimSpace(fixtureGit(t, root, "rev-parse", "main~0"))
	payload := pullRequestPayload(head)
	payload["before"] = strings.TrimSpace(fixtureGit(t, root, "rev-parse", "HEAD~1"))
	githubActions(t, server, payload)
	if code, _, stderr := runPublish(t, root, "--from", "none"); code != 0 {
		t.Fatalf("publish: %d %s", code, stderr)
	}
	kinds := make([]string, 0, len(fake.dispatches))
	for _, dispatch := range fake.dispatches {
		kind, _ := dispatch["event_type"].(string)
		kinds = append(kinds, kind)
	}
	payload0, _ := fake.dispatches[0]["client_payload"].(map[string]any)
	if !slices.Equal(kinds, []string{"stele.plan.approved", "stele.review.recorded"}) ||
		payload0["startImplementation"] != true {
		t.Fatalf("dispatches = %#v (base %s)", fake.dispatches, base)
	}
	writeFixture(t, root, "stele.config.json", `{"schemaVersion":1,"adapter":"openspec","github":{"dispatch":false}}`)
	fake.dispatches = nil
	if code, _, stderr := runPublish(t, root, "--from", "none"); code != 0 || len(fake.dispatches) != 0 {
		t.Fatalf("dispatch off: %d %s %v", code, stderr, fake.dispatches)
	}
}

// @verifies scn.githubintegration.2767fba16799.unit
func TestAGitHubApprovalIsNotAStelePlanApproval(t *testing.T) {
	fake, server := newFakeGitHub(t)
	root, head := githubRepository(t, func(root string) {
		writeGateOutput(t, filepath.Join(root, "gate"), "example", "fail",
			[]Diagnostic{sourcedDiagnostic("PLAN_UNAPPROVED", "error", "openspec/changes/example/linkage-plan.json",
				3)},
			"### example — FAILED\n")
	})
	fake.labels = []string{labelPlanApproved}
	before := projectFiles(t, root)
	githubActions(t, server, pullRequestPayload(head))
	if code, _, stderr := runPublish(t, root, "--from", "gate"); code != 0 {
		t.Fatalf("publish: %d %s", code, stderr)
	}
	if len(fake.labels) != 0 || slices.Contains(fake.requests, "GET /repos/library/shelf/pulls/12/reviews") ||
		!reflect.DeepEqual(projectFiles(t, root), before) || fake.conclusions[101] != "failure" {
		t.Fatalf("labels = %v, requests = %v", fake.labels, fake.requests)
	}
}

// @verifies scn.githubintegration.fbb71effe9e7.unit
func TestWhatIsPublishedIsConfigured(t *testing.T) {
	fake, server := newFakeGitHub(t)
	root, head := githubRepository(t, func(root string) {
		writeFixture(t, root, "stele.config.json", `{"schemaVersion":1,"adapter":"openspec","github":{"labels":false}}`)
		writeGateOutput(t, filepath.Join(root, "gate"), "example", "pass", nil, "### example\n")
	})
	githubActions(t, server, pullRequestPayload(head))
	if code, _, stderr := runPublish(t, root, "--from", "gate"); code != 0 {
		t.Fatalf("publish: %d %s", code, stderr)
	}
	if len(fake.requestsMatching("POST /repos/library/shelf/check-runs")) != 1 ||
		len(fake.requestsMatching("GET /repos/library/shelf/issues")) != 0 {
		t.Fatalf("requests = %v", fake.requests)
	}
	writeFixture(t, root, "stele.config.json", `{"schemaVersion":1,"adapter":"openspec","github":{"statuses":true}}`)
	fake.requests = nil
	if code, _, stderr := runPublish(t, root, "--from", "gate"); code != 2 || !strings.Contains(stderr, "statuses") ||
		len(fake.requests) != 0 {
		t.Fatalf("unknown key: %d %s %v", code, stderr, fake.requests)
	}
}

func TestGitHubClientAndCommandEdges(t *testing.T) {
	for value, ok := range map[string]bool{
		"": true, "https://ghe.example/api/v3": true, "http://127.0.0.1:9": true, "http://localhost:9": true,
		"http://ghe.example": false, "https://user:pass@ghe.example": false, "https://ghe.example?x=1": false,
		"::": false,
	} {
		if _, err := githubAPIBase(value); (err == nil) != ok {
			t.Errorf("githubAPIBase(%q) = %v", value, err)
		}
	}
	root := t.TempDir()
	for _, arguments := range [][]string{
		{"github"},
		{"github", "push"},
		{"github", "publish", "--root", root},
		{"github", "publish", "--root", root, "--from", "x", "extra"},
		{"github", "publish", "--bogus"},
	} {
		if code, _, _ := runCommand(t, arguments...); code != 2 {
			t.Errorf("%v exited %d", arguments, code)
		}
	}
	useGitHubEnvironment(t, githubEnvironment{eventPath: filepath.Join(root, "missing.json")})
	if code, _, stderr := runPublish(t, root, "--from", "x"); code != 2 || !strings.Contains(stderr, "event payload") {
		t.Fatalf("missing payload: %d %s", code, stderr)
	}
	useGitHubEnvironment(t, githubEnvironment{apiURL: "http://ghe.example"})
	if code, _, _ := runPublish(t, root, "--from", "x"); code != 2 {
		t.Fatal("an insecure API URL was accepted")
	}
	client := githubClient{base: "http://127.0.0.1:1", token: plantedGitHubToken, repository: "library/shelf"}
	if _, err := client.call("GET", "/x", nil, nil); err == nil || strings.Contains(err.Error(), plantedGitHubToken) {
		t.Fatalf("unreachable API = %v", err)
	}
	if _, err := client.call("GET", "/\x7f", nil, nil); err == nil {
		t.Fatal("a malformed request was sent")
	}
	_, server := newFakeGitHub(t)
	client.base = server.URL
	var decoded map[string]any
	if _, err := client.call("DELETE", "/repos/library/shelf/issues/12/labels/x", nil, &decoded); err == nil {
		t.Fatal("an unreadable answer was accepted")
	}
	if (&githubClient{}).redact("text") != "text" {
		t.Fatal("redacting without a token changed the text")
	}
	writeFixture(t, root, "blocked", "")
	useGitHubEnvironment(t, githubEnvironment{})
	if code, _, _ := runPublish(t, root, "--from", "x", "--dry-run", "--output-file", "blocked/out.json"); code != 2 {
		t.Fatal("an unwritable output file was accepted")
	}
}

func TestGitHubPublishingReportsEveryFailure(t *testing.T) {
	fake, server := newFakeGitHub(t)
	start := true
	root, head := githubRepository(t, func(root string) {
		approveExample(t, root, &start)
		writeGateOutput(t, filepath.Join(root, "gate"), "example", "fail", []Diagnostic{
			sourcedDiagnostic("PLAN_NOTE", "info", "openspec/changes/example/proposal.md", 1),
		}, "")
	})
	githubActions(t, server, pullRequestPayload(head))
	for _, route := range []string{
		"POST /repos/library/shelf/check-runs", "GET /repos/library/shelf/issues", "GET /repos/library/shelf/labels",
		"POST /repos/library/shelf/labels", "POST /repos/library/shelf/issues",
	} {
		fake.fail, fake.labels, fake.defined = route, nil, map[string]bool{}
		fake.runs = map[string]int64{}
		code, _, stderr := runPublish(t, root, "--from", "gate")
		if code != 2 || !strings.Contains(stderr, "failed") {
			t.Errorf("%s: %d %s", route, code, stderr)
		}
	}
	fake.fail, fake.labels = "DELETE", []string{labelArchived}
	if code, _, _ := runPublish(t, root, "--from", "gate"); code != 2 {
		t.Error("a failed label removal was not reported")
	}
	fake.fail, fake.runs = "PATCH", map[string]int64{"Stele / example": 5}
	if code, _, _ := runPublish(t, root, "--from", "gate"); code != 2 {
		t.Error("a failed check run update was not reported")
	}
	runs, _ := planCheckRuns(filepath.Join(root, "gate"))
	if runs[0].annotations[0].Level != "notice" {
		t.Fatalf("notice level = %#v", runs[0].annotations)
	}
	many := make([]Diagnostic, 60)
	for index := range many {
		many[index] = sourcedDiagnostic("EVIDENCE_FAILED", "error", "src/shelf.go", index+1)
	}
	writeGateOutput(t, filepath.Join(root, "batches"), "example", "fail", many, "")
	fake.fail, fake.runs = "PATCH", map[string]int64{}
	if code, _, _ := runPublish(t, root, "--from", "batches"); code != 2 {
		t.Error("a failed annotation batch was not reported")
	}
}

func TestGitHubLabelsAndDispatchesNeedTheirHistory(t *testing.T) {
	_, server := newFakeGitHub(t)
	plain := t.TempDir()
	githubActions(t, server, pullRequestPayload("abc"))
	if code, _, stderr := runPublish(t, plain, "--from", "none"); code != 2 || !strings.Contains(stderr,
		"cannot be listed") {
		t.Fatalf("no history: %d %s", code, stderr)
	}
	root, head := githubRepository(t, func(root string) {
		writeFixture(t, root, "openspec/changes/archive/notes/readme.md", "notes\n")
		writeFixture(t, root, "openspec/changes/archive/2026-10-01-old/proposal.md", "## Why\n\nOld.\n")
		writeFixture(t, root, "openspec/changes/second/proposal.md", "## Why\n\nSecond.\n")
		writeFixture(t, root, "openspec/changes/gone/proposal.md", "## Why\n\nGone.\n")
	})
	if err := os.RemoveAll(filepath.Join(root, "openspec/changes/gone")); err != nil {
		t.Fatal(err)
	}
	states, labels, err := deriveGitHubLabels(root, "origin/main")
	if err != nil || len(states) != 3 || states[0].Change != "example" || len(labels) != 0 {
		t.Fatalf("states = %#v, labels = %v, %v", states, labels, err)
	}
	fixtureGit(t, root, "update-ref", "refs/remotes/origin/main", "HEAD")
	if err := os.RemoveAll(filepath.Join(root, "openspec/changes/second")); err != nil {
		t.Fatal(err)
	}
	if states, _, err := deriveGitHubLabels(root, "origin/main"); err != nil || len(states) != 0 {
		t.Fatalf("a deleted change = %#v, %v", states, err)
	}
	for _, before := range []string{"", strings.Repeat("0", 40), "1234567"} {
		dispatches := planDispatches(root, githubEventPayload{Before: before}, GitHubPublication{HeadSHA: head})
		if len(dispatches) != 0 {
			t.Fatalf("before %q dispatches %v", before, dispatches)
		}
	}
	useGitHubEnvironment(t, githubEnvironment{sha: head})
	code, stdout, _ := runPublish(t, root, "--from", "none", "--dry-run")
	var publication GitHubPublication
	if code != 0 || !decodeJSONString(stdout, &publication) || publication.HeadSHA != head {
		t.Fatalf("head from GITHUB_SHA: %d %s", code, stdout)
	}
	t.Setenv("GITHUB_ACTIONS", "true")
	t.Setenv("GITHUB_SHA", head)
	if environment := originalGitHubEnvironment(); !environment.actions || environment.sha != head {
		t.Fatalf("environment = %#v", environment)
	}
}

func TestGitHubCommandOutputEdges(t *testing.T) {
	root := t.TempDir()
	writeFixture(t, root, "out/github.json/keep", "")
	useGitHubEnvironment(t, githubEnvironment{})
	if code, _, _ := runPublish(t, root, "--from", "x", "--dry-run", "--output-file", "out/github.json"); code != 2 {
		t.Fatal("an output file that is a directory was accepted")
	}
	original := currentWorkingDirectory
	t.Cleanup(func() { currentWorkingDirectory = original })
	currentWorkingDirectory = func() (string, error) { return "", errors.New("cwd failed") }
	if code, _, _ := runCommand(t, "github", "publish", "--from", "x"); code != 2 {
		t.Fatal("no working directory was accepted")
	}
	if got := mapComment(root, "abc", githubReviewComment{
		Path: "openspec/specs/gone/spec.md", Line: new(int),
		CommitID: "abc",
	}, map[string][]specSourceRange{}); got.State != "file" {
		t.Fatalf("comment on a missing specification = %#v", got)
	}
}
