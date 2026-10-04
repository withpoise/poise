package stele

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const testRemoteOrigin = "https://mac-mini.example.ts.net:7443"

// remoteWorkspaceHandler is a workspace handler behind Tailscale Serve that
// maps jens@example.com to jensvansteen.
func remoteWorkspaceHandler(backend mcpReviewBackend, root string) http.Handler {
	return newReviewHostHandler(reviewHostConfig{
		backend: backend, workspace: true, root: root, remote: &reviewHostRemote{
			origin: testRemoteOrigin, people: map[string]reviewPerson{"jens@example.com": {Name: "jensvansteen"}},
		},
	}, testRemoteOrigin, "secret")
}

// remoteRequest sends a request as Tailscale Serve proxies it for
// jens@example.com, after change adjusts it.
func remoteRequest(
	handler http.Handler, method, path string, payload any, change func(*http.Request),
) *httptest.ResponseRecorder {
	body, _ := json.Marshal(payload) // Test payloads always encode.
	request := httptest.NewRequest(method, "/secret/"+path, bytes.NewReader(body))
	request.Host, request.RemoteAddr = "mac-mini.example.ts.net:7443", "127.0.0.1:53000"
	request.Header.Set(tailscaleLoginHeader, "jens@example.com")
	if method == http.MethodPost {
		request.Header.Set("Origin", testRemoteOrigin)
		request.Header.Set("Content-Type", "application/json")
	}
	if change != nil {
		change(request)
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}

// recorderSnapshot decodes a snapshot response.
func recorderSnapshot(t *testing.T, response *httptest.ResponseRecorder) ReviewSnapshotV1 {
	t.Helper()
	var snapshot ReviewSnapshotV1
	if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &snapshot) != nil {
		t.Fatalf("snapshot %d %s", response.Code, response.Body.String())
	}
	return snapshot
}

// @verifies scn.workspacehost.142259186c8a.unit
func TestRemoteReviewerDecisionsRecordTheMappedApprover(t *testing.T) {
	root := pendingPlanFixture(t)
	backend, err := newDiskMCPReviewBackend(root)
	if err != nil {
		t.Fatal(err)
	}
	handler := remoteWorkspaceHandler(backend, backend.root)
	shown := recorderSnapshot(t, remoteRequest(handler, http.MethodGet, "api/snapshot?change=example&phase=plan",
		nil, nil))
	selected := evidenceScenarioID + ".unit"
	if response := remoteRequest(handler, http.MethodPost, "api/approve", hostAction(shown, map[string]any{
		"evidenceIds": []string{selected},
	}), nil); response.Code != http.StatusOK {
		t.Fatalf("approve %d %s", response.Code, response.Body.String())
	}
	for _, value := range planEntries(t, root, evidenceScenarioID) {
		if value.ID == selected && (value.Approval == nil || value.Approval.Via != viaUI ||
			value.Approval.Approver != "jensvansteen") {
			t.Fatalf("approval = %#v", value.Approval)
		}
	}
	log, err := readApprovalLog(diskFiles{}, filepath.Join(root, "openspec/changes/example/approval-log.json"))
	if err != nil || len(log.Decisions) != 1 || log.Decisions[0].Login != "" ||
		log.Decisions[0].Via != viaUI || log.Decisions[0].Reviewer != "jensvansteen" {
		t.Fatalf("approval log = %#v %v", log, err)
	}
	report := verifyFixture(t, root, "proposal")
	if invalid := diagnosticsWithCode(report.Diagnostics, "PLAN_EVIDENCE_INVALID"); len(invalid) != 0 {
		t.Fatalf("PLAN_EVIDENCE_INVALID = %#v", invalid)
	}
	implementation := recorderSnapshot(t, remoteRequest(handler, http.MethodGet,
		"api/snapshot?change=example&phase=implementation", nil, nil))
	if response := remoteRequest(handler, http.MethodPost, "api/record", hostAction(implementation, map[string]any{
		"reviewer": "jensvansteen", "decision": "approved",
	}), nil); response.Code != http.StatusOK {
		t.Fatalf("record %d %s", response.Code, response.Body.String())
	}
	var record ReviewRecord
	if !readJSON(filepath.Join(root, defaultReviewRecordPath), &record) || len(record.Decisions) != 1 ||
		record.Decisions[0].Reviewer != "jensvansteen" || record.Decisions[0].Via != viaUI ||
		record.Decisions[0].Login != "" {
		t.Fatalf("review record = %#v", record)
	}
	response := remoteRequest(handler, http.MethodGet, "api/session", nil, nil)
	var session workspaceSession
	if json.Unmarshal(response.Body.Bytes(), &session) != nil || !session.Remote || session.Viewer == nil ||
		*session.Viewer != (workspaceViewer{Reviewer: "jensvansteen"}) ||
		strings.Contains(response.Body.String(), "example.com") {
		t.Fatalf("session = %s", response.Body.String())
	}
}

// @verifies scn.workspacehost.81ee67bec431.unit
func TestRemoteHostRefusesUnidentifiedOrMisdirectedRequests(t *testing.T) {
	root := pendingPlanFixture(t)
	disk, err := newDiskMCPReviewBackend(root)
	if err != nil {
		t.Fatal(err)
	}
	shown, err := disk.GetReview(t.Context(), mcpReviewInput{
		Phase: reviewPhasePlan, Scope: ReviewScope{Kind: "change", ID: "example"},
	})
	if err != nil {
		t.Fatal(err)
	}
	spy := &spyBackend{mcpReviewBackend: disk}
	handler := remoteWorkspaceHandler(spy, disk.root)
	before, err := os.ReadFile(filepath.Join(root, changePlanPath))
	if err != nil {
		t.Fatal(err)
	}
	refusals := map[string]func(*http.Request){
		"no login": func(request *http.Request) { request.Header.Del(tailscaleLoginHeader) },
		"unknown login": func(request *http.Request) {
			request.Header.Set(tailscaleLoginHeader, "eve@example.com")
		},
		"two logins":    func(request *http.Request) { request.Header.Add(tailscaleLoginHeader, "jens@example.com") },
		"loopback host": func(request *http.Request) { request.Host = "127.0.0.1:7420" },
		"other host":    func(request *http.Request) { request.Host = "other.example.ts.net:7443" },
		"other origin": func(request *http.Request) {
			request.Header.Set("Origin", "https://other.example.ts.net:7443")
		},
		"remote peer": func(request *http.Request) { request.RemoteAddr = "100.64.0.2:53000" },
		"http origin": func(request *http.Request) {
			request.Header.Set("Origin", "http://mac-mini.example.ts.net:7443")
		},
	}
	for name, change := range refusals {
		for _, send := range []struct {
			method, path string
			payload      any
		}{
			{http.MethodGet, "api/snapshot?change=example&phase=plan", nil},
			{http.MethodPost, "api/approve", hostAction(shown, map[string]any{
				"evidenceIds": []string{evidenceScenarioID + ".unit"},
			})},
		} {
			response := remoteRequest(handler, send.method, send.path, send.payload, change)
			if response.Code != http.StatusForbidden || workspaceErrorCode(t, response.Body.Bytes()) != "forbidden" {
				t.Fatalf("%s %s: %d %s", name, send.path, response.Code, response.Body.String())
			}
		}
	}
	response := remoteRequest(handler, http.MethodPost, "api/approve", hostAction(shown, map[string]any{
		"evidenceIds": []string{evidenceScenarioID + ".unit"}, "reviewer": "someone else",
	}), nil)
	if response.Code != http.StatusForbidden || workspaceErrorCode(t, response.Body.Bytes()) != "forbidden" {
		t.Fatalf("other reviewer: %d %s", response.Code, response.Body.String())
	}
	after, err := os.ReadFile(filepath.Join(root, changePlanPath))
	if err != nil || !bytes.Equal(before, after) || spy.calls != 0 {
		t.Fatalf("a refused request reached the backend %d times or changed the plan (%v)", spy.calls, err)
	}
}

// @verifies scn.workspacehost.c58ae540d1f3.unit
func TestLocalWorkspaceHostIgnoresIdentityHeaders(t *testing.T) {
	root := reviewFixture(t)
	backend, err := newDiskMCPReviewBackend(root)
	if err != nil {
		t.Fatal(err)
	}
	handler := newReviewHostHandler(reviewHostConfig{backend: backend, workspace: true, root: backend.root},
		"http://127.0.0.1:43210", "secret")
	identify := func(request *http.Request) {
		request.Host = "127.0.0.1:43210"
		if request.Method == http.MethodPost {
			request.Header.Set("Origin", "http://127.0.0.1:43210")
		}
	}
	response := remoteRequest(handler, http.MethodGet, "api/session", nil, identify)
	var session workspaceSession
	if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &session) != nil || session.Remote ||
		session.Viewer != nil {
		t.Fatalf("session = %d %s", response.Code, response.Body.String())
	}
	shown := recorderSnapshot(t, remoteRequest(handler, http.MethodGet,
		"api/snapshot?change=example&phase=implementation", nil, identify))
	if response := remoteRequest(handler, http.MethodPost, "api/record", hostAction(shown, map[string]any{
		"reviewer": "Jens", "decision": "approved",
	}), identify); response.Code != http.StatusOK {
		t.Fatalf("record %d %s", response.Code, response.Body.String())
	}
	var record ReviewRecord
	if !readJSON(filepath.Join(root, defaultReviewRecordPath), &record) || len(record.Decisions) != 1 ||
		record.Decisions[0].Reviewer != "Jens" || record.Decisions[0].Via != viaUI ||
		record.Decisions[0].Login != "" {
		t.Fatalf("review record = %#v", record)
	}
}

// @verifies scn.workspacehost.a4edc8f429fc.unit
func TestOpenRefusesAnInvalidRemoteConfiguration(t *testing.T) {
	root := reviewFixture(t)
	dir := workspaceRendererDir(t, "", nil)
	launched, _ := stubOpen(t, fakeRendererFiles(), nil)
	people := `{"schemaVersion":1,"adapter":"openspec",` +
		`"review":{"remote":{"people":{"jens@example.com":"jensvansteen"}}}}`
	withConfigText := func(text string) {
		t.Helper()
		if text == "" {
			err := os.Remove(filepath.Join(root, "stele.config.json"))
			if err != nil && !errors.Is(err, os.ErrNotExist) {
				t.Fatal(err)
			}
			return
		}
		writeFixture(t, root, "stele.config.json", text)
	}
	listens := countListens(t)
	for _, test := range []struct {
		config    string
		arguments []string
		want      string
	}{
		{people, []string{"--workspace", "--origin", "http://mac-mini.example.ts.net:7443"}, "https origin"},
		{people, []string{"--workspace", "--origin", testRemoteOrigin + "/review"}, "https origin"},
		{people, []string{"--workspace", "--origin", "https://jens@mac-mini.example.ts.net"}, "https origin"},
		{people, []string{"--workspace", "--origin", testRemoteOrigin + "?x=1"}, "https origin"},
		{people, []string{"--workspace", "--origin", testRemoteOrigin + "?"}, "https origin"},
		{people, []string{"--workspace", "--origin", testRemoteOrigin + "#top"}, "https origin"},
		{people, []string{"--workspace", "--origin", "https://mac-mini.example.ts.net:"}, "https origin"},
		{people, []string{"--workspace", "--origin", "https://"}, "https origin"},
		{people, []string{"--workspace", "--origin", "::"}, "https origin"},
		{people, []string{"--change", "example", "--origin", testRemoteOrigin}, "--origin needs --workspace"},
		{"", []string{"--workspace", "--origin", testRemoteOrigin}, "review.remote.people"},
		{`{"review":{"remote":{}}}`, []string{"--workspace", "--origin", testRemoteOrigin}, "review.remote.people"},
		{`{"review":{"remote":{"people":{"a b":"x"}}}}`, []string{"--workspace"}, "invalid review.remote.people"},
		{`{"review":{"remote":{"people":{"a@b":""}}}}`, []string{"--workspace"}, "invalid review.remote.people"},
		{`{"review":{"remote":{"people":{"a@b":" x"}}}}`, []string{"--workspace"}, "invalid review.remote.people"},
		{`{"review":{"other":true}}`, []string{"--workspace"}, "invalid review in stele.config.json"},
	} {
		withConfigText(test.config)
		var stdout, stderr bytes.Buffer
		code := Run(append([]string{"open", "--root", root, "--renderer", dir}, test.arguments...), &stdout, &stderr)
		if code != 2 || stdout.Len() != 0 || !strings.Contains(stderr.String(), test.want) {
			t.Fatalf("%s %v: exit %d stderr %q", test.config, test.arguments, code, stderr.String())
		}
	}
	if *listens != 0 || len(*launched) != 0 {
		t.Fatalf("listened %d times and opened %#v", *listens, *launched)
	}
	if people, _, err := parseReviewConfig(json.RawMessage(`{"remote":null}`)); err != nil || people != nil {
		t.Fatalf("review without remote people: %#v %v", people, err)
	}
	if canonical, err := parseRemoteOrigin("https://Mac-Mini.Example.ts.net:7443/"); err != nil ||
		canonical != testRemoteOrigin {
		t.Fatalf("canonical origin %q %v", canonical, err)
	}
}

func TestOpenServesARemoteWorkspaceOnItsOrigin(t *testing.T) {
	root := reviewFixture(t)
	writeFixture(t, root, "stele.config.json",
		`{"schemaVersion":1,"adapter":"openspec","review":{"remote":{"people":{"jens@example.com":"jensvansteen"}}}}`)
	dir := workspaceRendererDir(t, "", nil)
	stubOpen(t, nil, nil)
	run := startOpen(t, "--root", root, "--workspace", "--no-browser", "--renderer", dir, "--origin", testRemoteOrigin)
	page := run.url(t)
	if !strings.HasPrefix(page, testRemoteOrigin+"/") ||
		!strings.Contains(run.stderr.String(), "for "+testRemoteOrigin+" through Tailscale Serve") {
		t.Fatalf("URL %q stderr %q", page, run.stderr.String())
	}
	if code := run.stop(t); code != 0 {
		t.Fatalf("exit %d", code)
	}
}

// personRemoteHandler is a workspace handler behind Tailscale Serve that maps
// jens@example.com to a person with an email.
func personRemoteHandler(backend mcpReviewBackend, root string) http.Handler {
	return newReviewHostHandler(reviewHostConfig{
		backend: backend, workspace: true, root: root, remote: &reviewHostRemote{
			origin: testRemoteOrigin, people: map[string]reviewPerson{
				"jens@example.com": {Name: "Maya Lee", Email: "maya@example.com"},
			},
		},
	}, testRemoteOrigin, "secret")
}

// @verifies scn.revieweridentity.85657a6f1d26.unit
func TestEveryReviewUIRecordsUIAndThePerson(t *testing.T) {
	root := pendingPlanFixture(t)
	backend, err := newDiskMCPReviewBackend(root)
	if err != nil {
		t.Fatal(err)
	}
	approve := func(id string) map[string]any {
		return map[string]any{"evidenceIds": []string{id}}
	}
	review := func() ReviewSnapshotV1 {
		snapshot, err := backend.GetReview(t.Context(), mcpReviewInput{
			Phase: reviewPhasePlan, Scope: ReviewScope{Kind: "change", ID: "example"},
		})
		if err != nil {
			t.Fatal(err)
		}
		return snapshot
	}
	// The local browser review: the Git identity of the machine.
	originalName, originalEmail := gitUserName, gitUserEmail
	t.Cleanup(func() { gitUserName, gitUserEmail = originalName, originalEmail })
	gitUserName = func(string) string { return "Ada" }
	gitUserEmail = func(string) string { return "ada@example.com" }
	local := newReviewHostHandler(reviewHostConfig{backend: backend, workspace: true, root: backend.root},
		"http://127.0.0.1:43210", "secret")
	localBody, _ := json.Marshal(hostAction(review(), map[string]any{
		"evidenceIds": []string{evidenceScenarioID + ".unit"}, "reviewer": "Ada",
	}))
	response := hostRecorderRequest(local, http.MethodPost, "api/approve", string(localBody))
	if response.Code != http.StatusOK {
		t.Fatalf("local approve %d %s", response.Code, response.Body.String())
	}
	// The remote browser review: the person the mapping names, never the login.
	remote := personRemoteHandler(backend, backend.root)
	if response := remoteRequest(remote, http.MethodPost, "api/approve",
		hostAction(review(), approve(evidenceScenarioID+".e2e")), nil); response.Code != http.StatusOK {
		t.Fatalf("remote approve %d %s", response.Code, response.Body.String())
	}
	// The MCP review UI: a tool call records ui for the reviewer it names.
	if _, err := backend.ApprovePlan(t.Context(), mcpApprovePlanInput{
		Phase: reviewPhasePlan, Scope: ReviewScope{Kind: "change", ID: "example"},
		EvidenceIDs: []string{otherScenarioID + ".unit"}, Reviewer: "Ben", ExpectedDigest: review().Digest,
	}); err != nil {
		t.Fatal(err)
	}
	log := readChangeLog(t, root)
	if len(log.Decisions) != 3 || log.SchemaVersion != approvalLogIdentityVersion {
		t.Fatalf("log = %#v", log)
	}
	for index, want := range []struct{ name, email string }{
		{"Ada", "ada@example.com"}, {"Maya Lee", "maya@example.com"}, {"Ben", ""},
	} {
		decision := log.Decisions[index]
		if decision.Via != viaUI || decision.Reviewer != want.name || decision.Email != want.email ||
			decision.Login != "" {
			t.Fatalf("decision %d = %#v", index, decision)
		}
	}
	content := readTestFile(t, root, changeLogPath) + readTestFile(t, root, changePlanPath)
	for _, forbidden := range []string{"local-review", "remote-review", "mcp-ui", "jens@example.com", `"login"`} {
		if strings.Contains(content, forbidden) {
			t.Fatalf("a decision recorded %s:\n%s", forbidden, content)
		}
	}
	feed := mustEvents(t, root, EventQuery{})
	for _, event := range feed.Events {
		if event.Actor.Via != viaUI || event.Actor.Login != "" {
			t.Fatalf("event = %#v", event)
		}
	}
	// Review decisions record ui and the person too.
	implementation := recorderSnapshot(t, remoteRequest(remote, http.MethodGet,
		"api/snapshot?change=example&phase=implementation", nil, nil))
	if response := remoteRequest(remote, http.MethodPost, "api/record", hostAction(implementation, map[string]any{
		"decision": "approved",
	}), nil); response.Code != http.StatusOK {
		t.Fatalf("remote record %d %s", response.Code, response.Body.String())
	}
	var record ReviewRecord
	if !readJSON(filepath.Join(root, defaultReviewRecordPath), &record) || len(record.Decisions) != 1 ||
		record.Decisions[0].Via != viaUI || record.Decisions[0].Reviewer != "Maya Lee" ||
		record.Decisions[0].Email != "maya@example.com" || record.Decisions[0].Login != "" {
		t.Fatalf("review record = %#v", record)
	}
	session := remoteRequest(remote, http.MethodGet, "api/session", nil, nil)
	if !strings.Contains(session.Body.String(), `"email":"maya@example.com"`) ||
		strings.Contains(session.Body.String(), "jens@example.com") {
		t.Fatalf("session = %s", session.Body.String())
	}
}

func TestRemotePeopleMapALoginToANameOrANameAndEmail(t *testing.T) {
	people, media, err := parseReviewConfig(json.RawMessage(`{"remote":{"people":{
		"jens@example.com":"jensvansteen","maya@example.com":{"name":"Maya Lee","email":"maya@example.com"},
		"ben@example.com":{"name":"Ben"}}},"media":"local"}`))
	if err != nil || media != "local" || people["jens@example.com"] != (reviewPerson{Name: "jensvansteen"}) ||
		people["maya@example.com"] != (reviewPerson{Name: "Maya Lee", Email: "maya@example.com"}) ||
		people["ben@example.com"] != (reviewPerson{Name: "Ben"}) {
		t.Fatalf("people = %#v, %q, %v", people, media, err)
	}
	for _, person := range []string{
		`7`, `null`, `{}`, `{"name":"Maya","login":"maya"}`, `{"name":"Maya","email":"maya"}`,
		`{"name":" Maya"}`, `{"email":"maya@example.com"}`,
	} {
		if _, _, err := parseReviewConfig(json.RawMessage(`{"remote":{"people":{"a@b":` + person + `}}}`)); err == nil {
			t.Fatalf("%s was accepted", person)
		}
	}
	for email, valid := range map[string]bool{
		"maya@example.com": true, "maya": false, "@example.com": false, "maya@": false, "a@b@c": false,
		"maya lee@example.com": false, "maya@example.com\n": false, strings.Repeat("a", 250) + "@b.cd": false,
	} {
		if err := validateEmail(email); (err == nil) != valid {
			t.Fatalf("validateEmail(%q) = %v", email, err)
		}
	}
}

func TestAHostActorNamesTheGitIdentityOnlyForGitsOwnName(t *testing.T) {
	original, originalEmail := gitUserName, gitUserEmail
	t.Cleanup(func() { gitUserName, gitUserEmail = original, originalEmail })
	gitUserName = func(string) string { return "Ada" }
	gitUserEmail = func(string) string { return "ada@example.com" }
	for name, test := range map[string]struct{ requested, wantName, wantEmail string }{
		"git name":        {"Ada", "Ada", "ada@example.com"},
		"no name":         {"", "Ada", "ada@example.com"},
		"padded git name": {" Ada ", "Ada", "ada@example.com"},
		"another name":    {"Ben", "Ben", ""},
	} {
		gotName, gotEmail := gitIdentity("root", test.requested)
		if gotName != test.wantName || gotEmail != test.wantEmail {
			t.Fatalf("%s = %q, %q", name, gotName, gotEmail)
		}
	}
	gitUserName = func(string) string { return "" }
	if name, email := gitIdentity("root", ""); name != "" || email != "" {
		t.Fatalf("no git identity = %q, %q", name, email)
	}
	if name, email := gitIdentity("root", "Ben"); name != "Ben" || email != "" {
		t.Fatalf("a named reviewer without git = %q, %q", name, email)
	}
}
