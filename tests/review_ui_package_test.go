//go:build integration

package tests

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type installedRunAction struct {
	Kind        string   `json:"kind"`
	EvidenceIDs []string `json:"evidenceIds"`
	Targets     []struct {
		Path     string  `json:"path"`
		Selector *string `json:"selector"`
	} `json:"targets"`
}

type rendererFileDigest struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
}

// @verifies scn.mcpreview.56220f85d117.e2e
func TestEmbeddedRendererCanonicalFixtures(t *testing.T) {
	if os.Getenv("STELE_VERIFY_RENDERER_FIXTURES") != "1" {
		t.Skip("release-only browser compatibility suite")
	}
	if os.Getenv("STELE_UI_SOURCE_CHECKOUT") == "" || os.Getenv("STELE_REVIEW_ASSET_ROOT") == "" {
		t.Fatal("release fixture suite needs the pinned UI checkout and verified renderer assets")
	}
	root := testRepositoryRoot(t)
	result := runCommand(root, testEnvironment(), "node", "tests/review-ui/fixtures.mjs")
	requireCommandSuccess(t, "render every canonical Stele fixture in compact and full surfaces", result)
	if count := strings.Count(result.stdout, "verified "); count != 16 {
		t.Fatalf("fixture suite covered %d views, want 16:\n%s", count, result.stdout)
	}
}

// @verifies scn.mcpreview.4c97750e21ee.e2e
// @verifies scn.mcpreview.0f542a974775.integration
// @verifies scn.mcpreview.b7f336f20b8c.integration
func TestInstalledEmbeddedReviewWorksWithoutNPMOrNetwork(t *testing.T) {
	if os.Getenv("STELE_EMBED_REVIEW_UI") != "1" {
		t.Skip("release-only embedded renderer test")
	}
	repositoryRoot := testRepositoryRoot(t)
	working := t.TempDir()
	npmEnvironment := setEnvironmentVariable(testEnvironment(), "NPM_CONFIG_CACHE", filepath.Join(working, "npm-cache"))
	pack := runCommand(repositoryRoot, npmEnvironment, "npm", "pack", "--ignore-scripts", "--json",
		"--pack-destination", working)
	requireCommandSuccess(t, "pack release-built Stele without rebuilding", pack)
	var inventory []struct {
		Filename string `json:"filename"`
		Files    []struct {
			Path string `json:"path"`
		} `json:"files"`
	}
	if err := json.Unmarshal([]byte(pack.stdout), &inventory); err != nil || len(inventory) != 1 {
		t.Fatalf("decode package inventory: %v\n%s", err, pack.stdout)
	}
	for _, file := range inventory[0].Files {
		if strings.HasPrefix(file.Path, "internal/stele/reviewui/") ||
			strings.HasPrefix(file.Path, "scripts/review-ui-release") ||
			strings.HasPrefix(file.Path, "tests/") || strings.HasPrefix(file.Path, "node_modules/@stele/") {
			t.Errorf("release package leaks renderer build material: %s", file.Path)
		}
	}
	consumer := filepath.Join(working, "consumer")
	mustCreateDirectory(t, consumer)
	mustWriteFile(t, filepath.Join(consumer, "package.json"), "{\"name\":\"consumer\",\"private\":true}\n")
	installWithHostPlatform(t, consumer, npmEnvironment, working, filepath.Join(working, inventory[0].Filename))
	stele := packageExecutable(consumer, "stele")
	requireCommandSuccess(t, "initialize installed Stele", runCommand(consumer, npmEnvironment, stele, "init"))
	writeInstalledReviewProject(t, consumer)

	// The review server's process environment has no npm and no network: its
	// PATH holds only the Node.js binary itself, which the built-in
	// TypeScript language adapter runs on, and no npm or package manager.
	noTools := realNodeDirectory(t)
	if entries, err := os.ReadDir(noTools); err != nil || len(entries) != 1 || entries[0].Name() != "node" {
		t.Fatalf("the offline PATH holds more than Node.js: %v, %v", entries, err)
	}
	offline := setEnvironmentVariable(npmEnvironment, "PATH", noTools)
	offline = setEnvironmentVariable(offline, "HTTP_PROXY", "http://127.0.0.1:1")
	offline = setEnvironmentVariable(offline, "HTTPS_PROXY", "http://127.0.0.1:1")
	offline = setEnvironmentVariable(offline, "NO_PROXY", "127.0.0.1,localhost")
	session := connectInstalledMCP(t, consumer, stele, offline)
	ctx := context.Background()
	resources, err := session.ListResources(ctx, nil)
	if err != nil || len(resources.Resources) != 1 || resources.Resources[0].URI != "ui://stele/review/v1" {
		t.Fatalf("installed UI resources = %#v, %v", resources, err)
	}
	resource, err := session.ReadResource(ctx, &mcp.ReadResourceParams{URI: resources.Resources[0].URI})
	if err != nil || len(resource.Contents) != 1 ||
		resource.Contents[0].MIMEType != "text/html;profile=mcp-app" ||
		!strings.Contains(resource.Contents[0].Text, "data-stele-ready") {
		t.Fatalf("installed embedded compact review = %#v, %v", resource, err)
	}
	var pin struct {
		Manifest struct {
			Entries map[string]struct {
				Files []rendererFileDigest `json:"files"`
			} `json:"entries"`
		} `json:"manifest"`
	}
	readJSONFile(t, filepath.Join(repositoryRoot, "internal/stele/review-ui.pin.json"), &pin)
	assertEmbeddedDigest(t, pin.Manifest.Entries["mcp"].Files, "dist/mcp/index.html",
		[]byte(resource.Contents[0].Text))
	tools := map[string]*mcp.Tool{}
	for tool, err := range session.Tools(ctx, nil) {
		if err != nil {
			t.Fatal(err)
		}
		tools[tool.Name] = tool
	}
	if len(tools) != 13 || tools["stele_open_review"] == nil || tools["stele_get_project"] == nil ||
		tools["stele_open_review"].Meta == nil || tools["stele_open_full_review"] == nil {
		t.Fatalf("installed renderer tool set = %#v", tools)
	}
	request := map[string]any{"phase": "plan", "scope": map[string]string{"kind": "change", "id": "example"}}
	opened := installedCall(t, session, "stele_open_review", request)
	if opened.IsError || opened.Meta == nil {
		t.Fatalf("installed compact review = %#v", opened)
	}
	var snapshot struct {
		Snapshot struct {
			Digest string `json:"digest"`
			Phase  string `json:"phase"`
			Plan   struct {
				Entries []struct {
					EvidenceID string `json:"evidenceId"`
					Approval   string `json:"approval"`
				} `json:"entries"`
			} `json:"plan"`
		} `json:"snapshot"`
	}
	decodeInstalledResult(t, opened, &snapshot)
	if snapshot.Snapshot.Digest == "" || snapshot.Snapshot.Phase != "plan" {
		t.Fatalf("installed snapshot = %#v", snapshot)
	}
	full := installedCall(t, session, "stele_open_full_review", map[string]any{
		"phase": "plan", "scope": request["scope"], "digest": snapshot.Snapshot.Digest,
	})
	if full.IsError {
		t.Fatalf("installed full handoff = %#v", full)
	}
	var target struct{ URL, Digest, Phase string }
	decodeInstalledResult(t, full, &target)
	if !strings.HasPrefix(target.URL, "http://127.0.0.1:") || target.Digest != snapshot.Snapshot.Digest ||
		target.Phase != "plan" {
		t.Fatalf("installed full target = %#v", target)
	}
	client := &http.Client{Timeout: 5 * time.Second}
	response, err := client.Get(target.URL)
	if err != nil {
		t.Fatal(err)
	}
	page, readErr := io.ReadAll(response.Body)
	_ = response.Body.Close()
	if readErr != nil || response.StatusCode != http.StatusOK || !strings.Contains(string(page), "Stele") {
		t.Fatalf("installed full page: %d, %v, %s", response.StatusCode, readErr, page)
	}
	base, err := url.Parse(target.URL)
	if err != nil {
		t.Fatal(err)
	}
	for _, asset := range []struct{ name, suffix string }{
		{name: "dist/full/index.js", suffix: "full/index.js"},
		{name: "dist/full/stylex.css", suffix: "full/stylex.css"},
	} {
		assetURL := base.ResolveReference(&url.URL{Path: asset.suffix})
		assetResponse, assetErr := client.Get(assetURL.String())
		if assetErr != nil {
			t.Fatal(assetErr)
		}
		body, bodyErr := io.ReadAll(assetResponse.Body)
		_ = assetResponse.Body.Close()
		if bodyErr != nil || assetResponse.StatusCode != http.StatusOK {
			t.Fatalf("embedded asset %s: %d, %v", asset.name, assetResponse.StatusCode, bodyErr)
		}
		assertEmbeddedDigest(t, pin.Manifest.Entries["full"].Files, asset.name, body)
	}
	stale := installedCall(t, session, "stele_open_full_review", map[string]any{
		"phase": "plan", "scope": request["scope"], "digest": "sha256:" + strings.Repeat("0", 64),
	})
	if !stale.IsError {
		t.Fatalf("stale installed handoff unexpectedly succeeded: %#v", stale)
	}
	if len(snapshot.Snapshot.Plan.Entries) != 1 ||
		snapshot.Snapshot.Plan.Entries[0].Approval != "unapproved" {
		t.Fatalf("installed verification plan entries = %#v", snapshot.Snapshot.Plan.Entries)
	}
	approved := installedCall(t, session, "stele_approve_plan", map[string]any{
		"phase": "plan", "scope": request["scope"], "reviewer": "Package test",
		"evidenceIds":    []string{snapshot.Snapshot.Plan.Entries[0].EvidenceID},
		"expectedDigest": snapshot.Snapshot.Digest,
	})
	if approved.IsError {
		t.Fatalf("installed plan approval = %#v", approved)
	}
	decodeInstalledResult(t, approved, &snapshot)
	if snapshot.Snapshot.Plan.Entries[0].Approval != "approved" {
		t.Fatalf("installed refreshed plan = %#v", snapshot)
	}
	feedback := installedCall(t, session, "stele_record_review", map[string]any{
		"phase": "plan", "scope": request["scope"], "reviewer": "Package test",
		"decision": "changes-requested", "note": "Clarify the example before implementation.",
		"expectedDigest": snapshot.Snapshot.Digest,
	})
	if feedback.IsError {
		t.Fatalf("installed plan feedback = %#v", feedback)
	}
	requireFile(t, filepath.Join(consumer, "artifacts/review.json"))
	// A second installed server has Node available so the exact scenario runner
	// can execute; the earlier server proved rendering needs neither Node nor npm.
	runner := connectInstalledMCP(t, consumer, stele, npmEnvironment)
	implementation := installedCall(t, runner, "stele_open_review", map[string]any{
		"phase": "implementation", "scope": request["scope"],
	})
	if implementation.IsError {
		t.Fatalf("installed implementation review = %#v", implementation)
	}
	var execution struct {
		Snapshot struct {
			Digest  string               `json:"digest"`
			Actions []installedRunAction `json:"actions"`
		} `json:"snapshot"`
	}
	decodeInstalledResult(t, implementation, &execution)
	var action installedRunAction
	for _, offered := range execution.Snapshot.Actions {
		if offered.Kind == "run" {
			action = offered
			break
		}
	}
	if action.Kind != "run" {
		check := runCommand(consumer, npmEnvironment, stele, "check", "--change", "example", "--json")
		t.Fatalf("installed implementation has no run action: %#v\ncheck: %s\n%s", implementation.StructuredContent,
			check.stdout, check.stderr)
	}
	run := installedCall(t, runner, "stele_run_evidence", map[string]any{
		"phase": "implementation", "scope": request["scope"],
		"evidenceIds": action.EvidenceIDs, "targets": action.Targets,
		"expectedDigest": execution.Snapshot.Digest,
	})
	if run.IsError {
		t.Fatalf("installed exact evidence run = %#v", run)
	}
	var refreshed struct {
		Snapshot struct {
			Digest string `json:"digest"`
		} `json:"snapshot"`
	}
	decodeInstalledResult(t, run, &refreshed)
	if refreshed.Snapshot.Digest == "" || refreshed.Snapshot.Digest == execution.Snapshot.Digest {
		t.Fatalf("installed exact run did not refresh snapshot: %#v", refreshed)
	}
}

// @verifies scn.mcpreview.b848e5375a77.e2e
// @verifies scn.mcpreview.345c7a257004.e2e
func TestInstalledMCPAppsJourney(t *testing.T) {
	if os.Getenv("STELE_VERIFY_RENDERER_FIXTURES") != "1" {
		t.Skip("release-only MCP Apps browser journey")
	}
	if os.Getenv("STELE_UI_SOURCE_CHECKOUT") == "" {
		t.Fatal("release MCP Apps journey needs pinned browser tooling")
	}
	root := testRepositoryRoot(t)
	working := t.TempDir()
	environment := setEnvironmentVariable(testEnvironment(), "NPM_CONFIG_CACHE", filepath.Join(working, "npm-cache"))
	pack := runCommand(root, environment, "npm", "pack", "--ignore-scripts", "--json", "--pack-destination", working)
	requireCommandSuccess(t, "pack embedded Stele for browser journey", pack)
	var inventory []struct {
		Filename string `json:"filename"`
	}
	if err := json.Unmarshal([]byte(pack.stdout), &inventory); err != nil || len(inventory) != 1 {
		t.Fatalf("decode browser journey package: %v\n%s", err, pack.stdout)
	}
	consumer := filepath.Join(working, "consumer")
	mustCreateDirectory(t, consumer)
	mustWriteFile(t, filepath.Join(consumer, "package.json"), "{\"name\":\"consumer\",\"private\":true}\n")
	installWithHostPlatform(t, consumer, environment, working, filepath.Join(working, inventory[0].Filename))
	stele := packageExecutable(consumer, "stele")
	requireCommandSuccess(t, "initialize browser journey project", runCommand(consumer, environment, stele, "init"))
	writeInstalledReviewProject(t, consumer)
	environment = setEnvironmentVariable(environment, "STELE_INSTALLED_BINARY", stele)
	environment = setEnvironmentVariable(environment, "STELE_PROJECT_ROOT", consumer)
	journey := runCommand(root, environment, "node", "tests/review-ui/mcp-apps.mjs")
	requireCommandSuccess(t, "run installed MCP Apps browser journey", journey)
	for _, expected := range []string{
		"verified the MCP Apps document carries Inter without a font request",
		"verified installed Plan Review approval and feedback",
		"verified installed Implementation Review exact run and refresh",
		"verified server-owned full review from MCP Apps",
	} {
		if !strings.Contains(journey.stdout, expected) {
			t.Errorf("browser journey missed %q:\n%s", expected, journey.stdout)
		}
	}
	requireFile(t, filepath.Join(consumer, "artifacts/review.json"))
	requireFile(t, filepath.Join(consumer, "artifacts/test-results.json"))
}

func writeInstalledReviewProject(t *testing.T, consumer string) {
	t.Helper()
	writeConsumerFixture(t, consumer)
	mustWriteFile(t, filepath.Join(consumer, "tests/example.test.mts"), strings.Join([]string{
		`import assert from "node:assert/strict";`,
		`import test from "node:test";`,
		`import { value } from "../src/example.mts";`,
		"// @verifies scn.example.abcdef012345.unit",
		`test("returns the supplied value", () => assert.equal(value("proof"), "proof"));`,
		"",
	}, "\n"))
	mustWriteFile(t, filepath.Join(consumer, "openspec/changes/example/linkage-plan.json"), `{
  "schemaVersion": 2,
  "changeId": "example",
  "scenarios": {
    "scn.example.abcdef012345": {
      "evidence": [{
        "id": "scn.example.abcdef012345.unit",
        "level": "unit",
        "rationale": "The exact test proves the value is returned.",
        "placement": "tests/example.test.mts"
      }]
    }
  }
}`)
}

func assertEmbeddedDigest(t *testing.T, files []rendererFileDigest, name string, bytes []byte) {
	t.Helper()
	for _, file := range files {
		if file.Path == name {
			if got := fmt.Sprintf("%x", sha256.Sum256(bytes)); got != file.SHA256 {
				t.Fatalf("embedded %s digest = %s, want %s", name, got, file.SHA256)
			}
			return
		}
	}
	t.Fatalf("embedded %s is not declared in the renderer manifest", name)
}

func installedCall(t *testing.T, session *mcp.ClientSession, name string, args any) *mcp.CallToolResult {
	t.Helper()
	result, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("call installed %s: %v", name, err)
	}
	return result
}

func decodeInstalledResult(t *testing.T, result *mcp.CallToolResult, destination any) {
	t.Helper()
	bytes, err := json.Marshal(result.StructuredContent)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(bytes, destination); err != nil {
		t.Fatal(fmt.Errorf("decode installed result: %w", err))
	}
}

// @verifies scn.reviewhost.5118a9c3c1fb.e2e
// @verifies scn.reviewhost.ed442b41c924.e2e
// @verifies scn.reviewhost.d429b65141dd.e2e
// @verifies scn.reviewhost.b57e5a087589.e2e
func TestInstalledOpenJourney(t *testing.T) {
	if os.Getenv("STELE_VERIFY_RENDERER_FIXTURES") != "1" {
		t.Skip("release-only stele open browser journey")
	}
	if os.Getenv("STELE_UI_SOURCE_CHECKOUT") == "" {
		t.Fatal("release stele open journey needs pinned browser tooling")
	}
	root := testRepositoryRoot(t)
	working := t.TempDir()
	environment := setEnvironmentVariable(testEnvironment(), "NPM_CONFIG_CACHE", filepath.Join(working, "npm-cache"))
	pack := runCommand(root, environment, "npm", "pack", "--ignore-scripts", "--json", "--pack-destination", working)
	requireCommandSuccess(t, "pack embedded Stele for the stele open journey", pack)
	var inventory []struct {
		Filename string `json:"filename"`
	}
	if err := json.Unmarshal([]byte(pack.stdout), &inventory); err != nil || len(inventory) != 1 {
		t.Fatalf("decode stele open journey package: %v\n%s", err, pack.stdout)
	}
	consumer := filepath.Join(working, "consumer")
	mustCreateDirectory(t, consumer)
	mustWriteFile(t, filepath.Join(consumer, "package.json"), "{\"name\":\"consumer\",\"private\":true}\n")
	installWithHostPlatform(t, consumer, environment, working, filepath.Join(working, inventory[0].Filename))
	stele := packageExecutable(consumer, "stele")
	requireCommandSuccess(t, "initialize stele open journey project", runCommand(consumer, environment, stele, "init"))
	writeInstalledReviewProject(t, consumer)

	// The system browser is a stub on PATH that records the one argument it
	// was given; the journey then loads that URL in a real browser.
	opener := filepath.Join(working, "opener")
	mustCreateDirectory(t, opener)
	record := filepath.Join(working, "opened-url")
	for _, name := range []string{"open", "xdg-open"} {
		script := "#!/bin/sh\nprintf '%s' \"$1\" > \"$STELE_OPENER_RECORD\"\n"
		if err := os.WriteFile(filepath.Join(opener, name), []byte(script), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	path := os.Getenv("PATH")
	for _, entry := range environment {
		if value, found := strings.CutPrefix(entry, "PATH="); found {
			path = value
		}
	}
	environment = setEnvironmentVariable(environment, "PATH", opener+string(os.PathListSeparator)+path)
	environment = setEnvironmentVariable(environment, "STELE_OPENER_RECORD", record)
	environment = setEnvironmentVariable(environment, "STELE_INSTALLED_BINARY", stele)
	environment = setEnvironmentVariable(environment, "STELE_PROJECT_ROOT", consumer)
	journey := runCommand(root, environment, "node", "tests/review-ui/local-host.mjs")
	requireCommandSuccess(t, "run installed stele open browser journey", journey)
	for _, expected := range []string{
		"verified stele open handed the system browser its loopback URL",
		"verified stele open serves Inter to the single-review page",
		"verified plan approval from the browser full review",
		"verified scoped browser displays the real forbidden response without recording a decision",
		"verified stele open stops on interrupt",
	} {
		if !strings.Contains(journey.stdout, expected) {
			t.Errorf("stele open journey missed %q:\n%s", expected, journey.stdout)
		}
	}
	var plan struct {
		Scenarios map[string]struct {
			Evidence []struct {
				Approval *struct {
					Via      string `json:"via"`
					Approver string `json:"approver"`
				} `json:"approval"`
			} `json:"evidence"`
		} `json:"scenarios"`
	}
	readJSONFile(t, filepath.Join(consumer, "openspec/changes/example/linkage-plan.json"), &plan)
	approval := plan.Scenarios["scn.example.abcdef012345"].Evidence[0].Approval
	if approval == nil || approval.Via != "ui" || approval.Approver != "Browser journey" {
		t.Fatalf("browser approval = %#v", approval)
	}
	verify := runCommand(consumer, environment, stele, "verify", "--stage", "proposal", "--change", "example",
		"--json")
	for _, code := range []string{"PLAN_EVIDENCE_INVALID", "PLAN_UNAPPROVED"} {
		if strings.Contains(verify.stdout, code) {
			t.Fatalf("proposal verification after a browser approval reports %s:\n%s", code, verify.stdout)
		}
	}
}

// @verifies scn.reviewuiembedding.026de439a264.e2e
func TestInstalledEmbeddedWorkspaceWorksWithoutNPMOrNetwork(t *testing.T) {
	if os.Getenv("STELE_EMBED_REVIEW_UI") != "1" {
		t.Skip("release-only embedded renderer test")
	}
	repositoryRoot := testRepositoryRoot(t)
	working := t.TempDir()
	npmEnvironment := setEnvironmentVariable(testEnvironment(), "NPM_CONFIG_CACHE", filepath.Join(working, "npm-cache"))
	pack := runCommand(repositoryRoot, npmEnvironment, "npm", "pack", "--ignore-scripts", "--json",
		"--pack-destination", working)
	requireCommandSuccess(t, "pack release-built Stele for the workspace", pack)
	var inventory []struct {
		Filename string `json:"filename"`
	}
	if err := json.Unmarshal([]byte(pack.stdout), &inventory); err != nil || len(inventory) != 1 {
		t.Fatalf("decode package inventory: %v\n%s", err, pack.stdout)
	}
	consumer := filepath.Join(working, "consumer")
	mustCreateDirectory(t, consumer)
	mustWriteFile(t, filepath.Join(consumer, "package.json"), "{\"name\":\"consumer\",\"private\":true}\n")
	installWithHostPlatform(t, consumer, npmEnvironment, working, filepath.Join(working, inventory[0].Filename))
	stele := packageExecutable(consumer, "stele")
	requireCommandSuccess(t, "initialize installed Stele", runCommand(consumer, npmEnvironment, stele, "init"))
	writeInstalledReviewProject(t, consumer)

	// No npm, no package manager, and no reachable network for the host.
	offline := setEnvironmentVariable(npmEnvironment, "PATH", realNodeDirectory(t))
	offline = setEnvironmentVariable(offline, "HTTP_PROXY", "http://127.0.0.1:1")
	offline = setEnvironmentVariable(offline, "HTTPS_PROXY", "http://127.0.0.1:1")
	offline = setEnvironmentVariable(offline, "NO_PROXY", "127.0.0.1,localhost")
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	command := exec.CommandContext(ctx, stele, "open", "--workspace", "--no-browser")
	command.Dir, command.Env = consumer, offline
	var stderr strings.Builder
	command.Stderr = &stderr
	stdout, err := command.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = command.Process.Signal(os.Interrupt)
		_ = command.Wait()
	}()
	line, err := bufio.NewReader(stdout).ReadString('\n')
	page := strings.TrimSpace(line)
	if err != nil || !strings.HasPrefix(page, "http://127.0.0.1:") || !strings.HasSuffix(page, "/") {
		t.Fatalf("workspace URL = %q, %v; stderr %s", line, err, stderr.String())
	}
	var pin struct {
		Manifest struct {
			Entries map[string]struct {
				Files []rendererFileDigest `json:"files"`
			} `json:"entries"`
		} `json:"manifest"`
	}
	readJSONFile(t, filepath.Join(repositoryRoot, "internal/stele/review-ui.pin.json"), &pin)
	client := &http.Client{Timeout: 5 * time.Second}
	get := func(path string) []byte {
		t.Helper()
		response, err := client.Get(page + path)
		if err != nil {
			t.Fatal(err)
		}
		body, readErr := io.ReadAll(response.Body)
		_ = response.Body.Close()
		if readErr != nil || response.StatusCode != http.StatusOK {
			t.Fatalf("GET %q = %d %s, %v", path, response.StatusCode, body, readErr)
		}
		return body
	}
	if body := get(""); !strings.Contains(string(body), "./workspace/stylex.css") {
		t.Fatalf("workspace page = %s", body)
	}
	for _, name := range []string{"index.js", "stylex.css"} {
		assertEmbeddedDigest(t, pin.Manifest.Entries["workspace"].Files, "dist/workspace/"+name,
			get("workspace/"+name))
	}
	// The fonts the stylesheet names are served from the embedded renderer
	// with the bytes the pin lists.
	fonts := 0
	for _, file := range pin.Manifest.Entries["workspace"].Files {
		if name, found := strings.CutPrefix(file.Path, "dist/workspace/"); found && strings.HasSuffix(name, ".woff2") {
			assertEmbeddedDigest(t, pin.Manifest.Entries["workspace"].Files, file.Path, get("workspace/"+name))
			fonts++
		}
	}
	if fonts == 0 {
		t.Fatal("the pinned workspace entry lists no font")
	}
}

// @verifies scn.reviewhost.18d54a4bdb77.e2e
func TestInstalledLocalImplementationApprovalJourney(t *testing.T) {
	requireImplementationBrowserJourney(t)
	for _, mode := range []string{"scoped", "workspace"} {
		t.Run(mode, func(t *testing.T) { installedImplementationApprovalJourney(t, mode) })
	}
}

// @verifies scn.reviewhost.4e6ab637e41d.e2e
func TestInstalledRemoteImplementationApprovalJourney(t *testing.T) {
	requireImplementationBrowserJourney(t)
	installedImplementationApprovalJourney(t, "remote")
}

func requireImplementationBrowserJourney(t *testing.T) {
	t.Helper()
	if os.Getenv("STELE_VERIFY_RENDERER_FIXTURES") != "1" {
		t.Skip("release-only implementation approval journey")
	}
	if os.Getenv("STELE_UI_SOURCE_CHECKOUT") == "" {
		t.Fatal("implementation approval journey needs pinned browser tooling")
	}
}

func installedImplementationApprovalJourney(t *testing.T, mode string) {
	t.Helper()
	consumer := installedImplementationConsumer(t)
	binary := packageExecutable(consumer, "stele")
	environment := setEnvironmentVariable(testEnvironment(), "STELE_INSTALLED_BINARY", binary)
	environment = setEnvironmentVariable(environment, "STELE_PROJECT_ROOT", consumer)
	requireCommandSuccess(t, "initialize implementation approval fixture",
		runCommand(consumer, environment, binary, "init"))
	writeInstalledReviewProject(t, consumer)
	mustWriteFile(t, filepath.Join(consumer, ".gitignore"), "node_modules/\nartifacts/\n")
	mustWriteFile(t, filepath.Join(consumer, "stele.config.json"), `{
 "schemaVersion": 1, "adapter": "openspec", "review": {
 "remote": { "people": { "reviewer@example.com": "Remote reviewer" } }
 } }`)
	journey := runCommand(testRepositoryRoot(t), environment, "node",
		"tests/review-ui/implementation-approval.mjs", mode)
	requireCommandSuccess(t, "record implementation review and archive from "+mode, journey)
	expected := "verified " + mode + " implementation approval, reload, eligibility and archive provenance"
	if !strings.Contains(journey.stdout, expected) {
		t.Fatalf("implementation journey did not finish:\n%s", journey.stdout)
	}
}

// installedImplementationConsumer packs the already-built release, so a release
// build can run this journey without recursively starting another build.
func installedImplementationConsumer(t *testing.T) string {
	t.Helper()
	root := testRepositoryRoot(t)
	working := t.TempDir()
	environment := setEnvironmentVariable(testEnvironment(), "NPM_CONFIG_CACHE", filepath.Join(working, "npm-cache"))
	pack := runCommand(root, environment, "npm", "pack", "--ignore-scripts", "--json", "--pack-destination", working)
	requireCommandSuccess(t, "pack built implementation approval release", pack)
	var inventory []struct {
		Filename string `json:"filename"`
	}
	if err := json.Unmarshal([]byte(pack.stdout), &inventory); err != nil || len(inventory) != 1 {
		t.Fatalf("decode implementation approval package: %v\n%s", err, pack.stdout)
	}
	consumer := filepath.Join(working, "consumer")
	mustCreateDirectory(t, consumer)
	mustWriteFile(t, filepath.Join(consumer, "package.json"), "{\"name\":\"consumer\",\"private\":true}\n")
	installWithHostPlatform(t, consumer, environment, working, filepath.Join(working, inventory[0].Filename))
	return consumer
}
