//go:build integration

package tests

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type commandResult struct {
	stdout string
	stderr string
	err    error
}

// @verifies scn.init.cbf5781012fa.e2e
// @verifies scn.distribution.2fd74e858b60.e2e @verifies scn.distribution.b51579c78185.e2e
// @verifies scn.validate.10388560c2dc.e2e
// @verifies scn.terminalreport.cd40642c50e6.e2e
// @verifies scn.validate.ddff25a243df.e2e
// @verifies scn.languageadapters.553cf7dbd533.e2e @verifies scn.languageadapters.561dae8a096b.e2e
// @verifies scn.workspacefreshness.1a59c5ba8197.e2e
func TestPackedPackageInitializesAndValidatesSeparateConsumer(t *testing.T) {
	repositoryRoot := testRepositoryRoot(t)
	consumerRoot, packagedPaths := installPackedPackage(t)
	for _, path := range []string{
		"bin/stele",
		"scripts/select-binary.mjs",
		"scripts/platform-binary.mjs",
		"scripts/advisory/claude-advisor.mjs",
		"scripts/advisory/advisory-prompt.md",
		"fixtures/review-snapshot/v1/plan-change.json",
		"fixtures/review-snapshot/v1/implementation-change.json",
		"fixtures/language-adapter/v1/request.schema.json",
		"fixtures/language-adapter/v1/response.schema.json",
		"fixtures/language-adapter/v1/cases/protocol/unsupported-file/case.json",
		"fixtures/language-adapter/v1/cases/go/declarations/expected.json",
		"fixtures/language-adapter/v1/cases/typescript/tests/project/tests/cart.test.ts",
	} {
		if !packagedPaths[path] {
			t.Errorf("packed package is missing %s", path)
		}
	}

	// Only this machine's platform package came from the registry, and its
	// binary replaced the launcher.
	installed := installedPlatformPackages(t, consumerRoot)
	if !slices.Equal(installed, []string{hostPlatformPackage()}) {
		t.Fatalf("installed platform packages %v, want only %s", installed, hostPlatformPackage())
	}
	if !isNativeBinary(installedBinary(t, consumerRoot)) {
		t.Fatal("postinstall did not place the native binary")
	}

	// The consumer has no OpenSpec setup: stele init runs the bundled OpenSpec.
	steleExecutable := packageExecutable(consumerRoot, "stele")
	initResult := runCommand(consumerRoot, testEnvironment(), steleExecutable, "init")
	requireCommandSuccess(t, "initialize consumer project", initResult)
	requireInstalledMCPReview(t, consumerRoot, steleExecutable)
	requireInstalledLanguageConformance(t, repositoryRoot, consumerRoot, steleExecutable)
	requireInstalledBuiltInLanguages(t, repositoryRoot, steleExecutable)

	var config map[string]any
	readJSONFile(t, filepath.Join(consumerRoot, "stele.config.json"), &config)
	if _, named := config["change"]; named {
		t.Fatalf("expected no change field without --change, got %v", config)
	}
	requireConsumerManifest(t, consumerRoot)
	for _, skill := range []string{
		"stele-propose",
		"stele-apply",
		"stele-archive",
		"stele-plan",
		"stele-verify",
		"openspec-propose",
	} {
		requireFile(t, filepath.Join(consumerRoot, ".agents", "skills", skill, "SKILL.md"))
	}
	requireFile(t, filepath.Join(consumerRoot, ".claude", "skills", "stele-propose", "SKILL.md"))
	requireFile(t, filepath.Join(consumerRoot, "openspec", "schemas", "stele", "schema.yaml"))

	openspecExecutable := packageExecutable(consumerRoot, "openspec")
	requireFile(t, openspecExecutable)
	requireCommandSuccess(t, "create OpenSpec change", runCommand(
		consumerRoot,
		testEnvironment(),
		openspecExecutable,
		"new",
		"change",
		"example",
	))
	status := runCommand(consumerRoot, testEnvironment(), openspecExecutable, "status", "--change", "example")
	requireCommandSuccess(t, "show OpenSpec status", status)
	if !strings.Contains(status.stdout, "Schema: stele") || !strings.Contains(status.stdout, "verification") {
		t.Fatalf("new change does not use the stele schema:\n%s", status.stdout)
	}

	writeConsumerFixture(t, consumerRoot)

	validateEnvironment := removeEnvironmentVariable(testEnvironment(), "NODE_TEST_CONTEXT")
	validation := runCommand(
		consumerRoot,
		validateEnvironment,
		steleExecutable,
		"validate",
		"--change",
		"example",
		"--json",
	)
	evidencePath := filepath.Join(consumerRoot, "artifacts", "test-results.json")
	evidence, evidenceErr := os.ReadFile(evidencePath)
	if evidenceErr != nil {
		evidence = []byte("no evidence file")
	}
	if validation.err != nil {
		t.Fatalf(
			"validate installed package: %v\nstderr:\n%s\nstdout:\n%s\nevidence:\n%s",
			validation.err,
			validation.stderr,
			validation.stdout,
			evidence,
		)
	}

	var report struct {
		Verdict string `json:"verdict"`
	}
	if err := json.Unmarshal([]byte(validation.stdout), &report); err != nil {
		t.Fatalf("decode validation report %q: %v", validation.stdout, err)
	}
	if report.Verdict != "pass" {
		t.Fatalf("expected validation verdict %q, got %q", "pass", report.Verdict)
	}

	requirePackageVersion(t, repositoryRoot, runCommand(consumerRoot, testEnvironment(), steleExecutable, "--version"))
	requireInstalledWorkspaceFreshness(t, consumerRoot, steleExecutable)
	requireCheckGate(t, consumerRoot, validateEnvironment, steleExecutable)
}

// uiAdapterNames are names of concrete design-tool, browser, editor, and
// native-app integrations that the Stele distribution must not contain.
var uiAdapterNames = []string{
	"figma", "storybook", "playwright", "puppeteer", "selenium", "webdriver", "appium", "detox", "xcuitest", "elyx",
	"pixelmatch", "chromedp",
}

// namesUIAdapter reports the concrete adapter a name refers to, or "".
func namesUIAdapter(name string) string {
	lowered := strings.ToLower(name)
	for _, adapter := range uiAdapterNames {
		if strings.Contains(lowered, adapter) {
			return adapter
		}
	}
	return ""
}

// @verifies scn.adaptercontracts.8eaba3426a66.e2e
func TestPackedPackageShipsTheAdapterContracts(t *testing.T) {
	shipped := map[string]bool{}
	for _, path := range packedFiles(t, testRepositoryRoot(t)) {
		shipped[path] = true
	}
	for _, path := range []string{
		"fixtures/test-runner/v1/report.schema.json",
		"fixtures/test-runner/v1/outcomes.json",
		"fixtures/test-runner/v1/project/e2e/journeys/checkout.spec.ts",
		"fixtures/ui-adapter/v1/request.schema.json",
		"fixtures/ui-adapter/v1/inventory.schema.json",
		"fixtures/ui-adapter/v1/result.schema.json",
		"fixtures/ui-adapter/v1/capture-request.json",
		"fixtures/ui-adapter/v1/project/design/checkout.png",
	} {
		if !shipped[path] {
			t.Errorf("packed package is missing %s", path)
		}
	}
}

// packedFiles lists the files npm would pack, without building the package.
func packedFiles(t *testing.T, repositoryRoot string) []string {
	t.Helper()
	environment := setEnvironmentVariable(testEnvironment(), "NPM_CONFIG_CACHE", filepath.Join(t.TempDir(), "cache"))
	pack := runCommand(repositoryRoot, environment, "npm", "pack", "--dry-run", "--json", "--ignore-scripts")
	requireCommandSuccess(t, "list the packed files", pack)
	var packed []struct {
		Files []struct {
			Path string `json:"path"`
		} `json:"files"`
	}
	if err := json.Unmarshal([]byte(pack.stdout), &packed); err != nil || len(packed) != 1 {
		t.Fatalf("decode npm pack output: %v\n%s", err, pack.stdout)
	}
	paths := make([]string, 0, len(packed[0].Files))
	for _, file := range packed[0].Files {
		paths = append(paths, file.Path)
	}
	return paths
}

// @verifies scn.uiverification.1f0737d45671.unit
func TestPackedPackageShipsTheUIContractWithoutAConcreteAdapter(t *testing.T) {
	repositoryRoot := testRepositoryRoot(t)
	temporaryRoot := t.TempDir()
	for _, path := range packedFiles(t, repositoryRoot) {
		if adapter := namesUIAdapter(path); adapter != "" || strings.HasPrefix(path, "tests/") {
			t.Errorf("the package ships %s", path)
		}
	}

	// The shipped npm dependency graph has no concrete adapter.
	var lock struct {
		Packages map[string]struct {
			Dev bool `json:"dev"`
		} `json:"packages"`
	}
	readJSONFile(t, filepath.Join(repositoryRoot, "package-lock.json"), &lock)
	for path, dependency := range lock.Packages {
		if adapter := namesUIAdapter(path); !dependency.Dev && adapter != "" {
			t.Errorf("the shipped dependency %s is a %s adapter", path, adapter)
		}
	}

	// The Go binary links no concrete adapter. Its only third-party modules
	// are the pinned official MCP SDK and that SDK's own dependencies, which
	// the local MCP server and its loopback-only full review need.
	list := runCommand(repositoryRoot, testEnvironment(), "go", "list", "-deps",
		"-f", "{{.ImportPath}} {{with .Module}}{{.Path}}{{end}}", "./cmd/stele")
	requireCommandSuccess(t, "list the binary's packages", list)
	required := requiredModules(t, repositoryRoot)
	for line := range strings.Lines(list.stdout) {
		importPath, module, _ := strings.Cut(strings.TrimSpace(line), " ")
		if adapter := namesUIAdapter(importPath); adapter != "" {
			t.Errorf("the stele binary links the %s adapter %s", adapter, importPath)
		}
		if module != "" && module != "github.com/jensvansteen/stele" && !required[module] {
			t.Errorf("the stele binary links %s from the unpinned module %s", importPath, module)
		}
	}

	// The provider-neutral contract still lets an external command complete
	// discovery and capture.
	steleExecutable := filepath.Join(temporaryRoot, "stele")
	requireCommandSuccess(t, "build stele", runCommand(repositoryRoot, testEnvironment(), "go", "build", "-o",
		steleExecutable, "./cmd/stele"))
	projectRoot := filepath.Join(temporaryRoot, "project")
	writeUIAdapterProject(t, projectRoot, filepath.Join(repositoryRoot, "tests", "fixtures", "ui-adapter.mjs"))
	for _, arguments := range [][]string{
		{"ui", "discover"}, {"ui", "approve", "--all", "--yes", "--by", "Tester"}, {"ui", "capture"},
	} {
		result := runCommand(projectRoot, testEnvironment(), steleExecutable, arguments...)
		requireCommandSuccess(t, strings.Join(arguments, " "), result)
	}
	var results struct {
		Captures []struct {
			Status string `json:"status"`
		} `json:"captures"`
	}
	readJSONFile(t, filepath.Join(projectRoot, "artifacts", "ui", "results.json"), &results)
	if len(results.Captures) != 2 || results.Captures[0].Status != "matched" {
		t.Fatalf("stored results = %#v", results)
	}
}

// writeUIAdapterProject writes a project with one UI flow scope over a file
// design and the synthetic adapter as its configured command.
func writeUIAdapterProject(t *testing.T, root, adapter string) {
	t.Helper()
	change := filepath.Join(root, "openspec", "changes", "demo")
	mustCreateDirectory(t, filepath.Join(change, "specs", "demo"))
	mustCreateDirectory(t, filepath.Join(root, "design"))
	mustWriteFile(t, filepath.Join(change, "specs", "demo", "spec.md"), "## ADDED Requirements\n\n"+
		"### Requirement: Sign in\nVerification-ID: req.demo.0123456789ab\n\nThe app SHALL sign users in.\n\n"+
		"#### Scenario: Sign in\nVerification-ID: scn.demo.abcdef012345\n\n- **WHEN** a user signs in\n"+
		"- **THEN** the home screen is shown\n")
	mustWriteFile(t, filepath.Join(root, "design", "sign-in.png"), "design")
	mustWriteFile(t, filepath.Join(root, "stele.config.json"), `{"schemaVersion": 1, "change": "demo", `+
		`"ui": {"adapter": {"command": ["node", "`+adapter+`"]}}}`)
	mustWriteFile(t, filepath.Join(change, "ui-verification-plan.json"), `{"schemaVersion": 1, "changeId": "demo", `+
		`"scopes": [{"id": "ui.demo.0a1b2c3d4e5f", "kind": "flow", "links": {"scenarios": ["scn.demo.abcdef012345"]}, `+
		`"design": {"provider": "file", "locator": "design/sign-in.png", "digest": `+
		`"sha256:a77de8a6daa1129516b14c8ca1e233a51a8414b202eac7c8acfbb9b485046ad4"}, `+
		`"entrypoint": {"kind": "web-flow", "ref": "sign-in"}, "variants": [{"key": "light"}, {"key": "dark", `+
		`"theme": "dark"}]}]}`)
	mustWriteFile(t, filepath.Join(root, "adapter-inventory.json"), `{"ui.demo.0a1b2c3d4e5f": [{"key": "form", `+
		`"kind": "checkpoint", "order": 1, "title": "Form", "sourceDigest": `+
		`"sha256:0000000000000000000000000000000000000000000000000000000000000000", `+
		`"variants": {"light": ["render"], "dark": ["render"]}}]}`)
}

// requireInstalledMCPReview starts the installed structured MCP server.
// requireInstalledLanguageConformance runs the installed conformance command
// without --fixtures against an adapter that handles no language, so only the
// shipped protocol cases run.
func requireInstalledLanguageConformance(t *testing.T, repositoryRoot, consumerRoot, steleExecutable string) {
	t.Helper()
	adapter := filepath.Join(repositoryRoot, "tests", "fixtures", "language-adapter.mjs")
	result := runCommand(consumerRoot, testEnvironment(), steleExecutable, "language", "conformance", "--", "node",
		adapter)
	requireCommandSuccess(t, "run the installed language conformance", result)
	for _, want := range []string{
		"stele-none 0.0.1", "✓ protocol/unsupported-file", "✓ protocol/unsupported-version",
		"no canonical cases for none",
	} {
		if !strings.Contains(result.stdout, want) {
			t.Fatalf("installed conformance lacks %q:\n%s", want, result.stdout)
		}
	}
}

// requireInstalledBuiltInLanguages indexes a Go and TypeScript project with
// the installed package from an empty user cache, without a languages
// configuration, and requires the anchors of both languages and the adapters
// extracted into directories named by their SHA-256.
func requireInstalledBuiltInLanguages(t *testing.T, repositoryRoot, steleExecutable string) {
	t.Helper()
	project := t.TempDir()
	for name, content := range map[string]string{
		"openspec/specs/demo/spec.md": "# demo\n\n## Purpose\nDemo.\n\n## Requirements\n\n### Requirement: Demo\n" +
			"Verification-ID: req.demo.aaaaaaaaaaaa\n\n#### Scenario: Works\n" +
			"Verification-ID: scn.demo.bbbbbbbbbbbb\n\n" +
			"- **WHEN** it runs\n- **THEN** it works\n",
		"internal/demo/demo.go": "package demo\n\n// @implements req.demo.aaaaaaaaaaaa\nfunc Demo() {}\n",
		"src/demo.ts":           "// @implements req.demo.aaaaaaaaaaaa\nexport function demo() {}\n",
	} {
		mustCreateDirectory(t, filepath.Dir(filepath.Join(project, name)))
		if err := os.WriteFile(filepath.Join(project, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	home := t.TempDir()
	environment := setEnvironmentVariable(setEnvironmentVariable(setEnvironmentVariable(testEnvironment(),
		"HOME", home), "XDG_CACHE_HOME", filepath.Join(home, "cache")),
		"PATH", realNodeDirectory(t)+string(os.PathListSeparator)+os.Getenv("PATH"))
	result := runCommand(project, environment, steleExecutable, "index", "--specs", "--json")
	requireCommandSuccess(t, "index a Go and TypeScript project with the installed package", result)
	var index struct {
		Requirements []struct {
			Implementations []struct {
				Path     string  `json:"path"`
				Selector *string `json:"selector"`
			} `json:"implementations"`
		} `json:"requirements"`
	}
	if err := json.Unmarshal([]byte(result.stdout), &index); err != nil || len(index.Requirements) != 1 {
		t.Fatalf("decode the installed index: %v\n%s", err, result.stdout)
	}
	found := map[string]string{}
	for _, implementation := range index.Requirements[0].Implementations {
		if implementation.Selector != nil {
			found[implementation.Path] = *implementation.Selector
		}
	}
	if found["internal/demo/demo.go"] != "Demo" || found["src/demo.ts"] != "demo" {
		t.Fatalf("installed anchors = %v", found)
	}
	for _, adapter := range readLanguagePin(t, repositoryRoot).Manifest.Adapters {
		for _, file := range adapter.Files {
			if file.Executable && (file.Platform == "any" || file.Platform == hostPlatform()) {
				extractedLanguageFile(t, home, file.Sha256, filepath.Base(file.Path))
			}
		}
	}
}

func requireInstalledMCPReview(t *testing.T, consumerRoot, steleExecutable string) {
	t.Helper()
	session := connectInstalledMCP(t, consumerRoot, steleExecutable, testEnvironment())
	ctx := context.Background()
	tools := 0
	for _, err := range session.Tools(ctx, nil) {
		if err != nil {
			t.Fatalf("list installed MCP tools: %v", err)
		}
		tools++
	}
	wantTools := 12
	if os.Getenv("STELE_EMBED_REVIEW_UI") == "1" {
		wantTools = 13 // stele_open_full_review accompanies the verified renderer.
	}
	if tools != wantTools {
		t.Fatalf("installed MCP server has %d tools, want %d", tools, wantTools)
	}
}

func connectInstalledMCP(t *testing.T, root, steleExecutable string, environment []string) *mcp.ClientSession {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	command := exec.CommandContext(ctx, steleExecutable, "mcp", "--root", root)
	command.Dir, command.Env = root, environment
	client := mcp.NewClient(&mcp.Implementation{Name: "stele-package-test", Version: "1"}, nil)
	session, err := client.Connect(ctx, &mcp.CommandTransport{Command: command, TerminateDuration: time.Second}, nil)
	if err != nil {
		t.Fatalf("start installed MCP server: %v", err)
	}
	t.Cleanup(func() {
		if err := session.Close(); err != nil {
			t.Errorf("close installed MCP server: %v", err)
		}
	})
	return session
}

// requireConsumerManifest checks that the installed package.json keeps only
// the postinstall script, which selected the binary.
func requireConsumerManifest(t *testing.T, consumerRoot string) {
	t.Helper()
	var manifest struct {
		Scripts map[string]string `json:"scripts"`
	}
	readJSONFile(t, filepath.Join(consumerRoot, "node_modules", "@jensvansteen", "stele-spec", "package.json"),
		&manifest)
	if len(manifest.Scripts) != 1 || manifest.Scripts["postinstall"] == "" {
		t.Fatalf("the installed package.json has the scripts %v, want only postinstall", manifest.Scripts)
	}
}

// installPackedPackage packs this repository and its platform packages and
// installs the main package into a separate consumer project whose platform
// packages come from a stand-in registry, returning the consumer and the
// main package's packed paths.
func installPackedPackage(t *testing.T) (string, map[string]bool) {
	t.Helper()
	release := packRelease(t)
	consumerRoot, _, install := installFromStandInRegistry(t, release)
	requireCommandSuccess(t, "install packed Stele package", install)
	return consumerRoot, release.mainFiles
}

// requiredModules lists the modules go.mod pins, the only third-party code
// the binary may link.
func requiredModules(t *testing.T, repositoryRoot string) map[string]bool {
	t.Helper()
	list := runCommand(repositoryRoot, testEnvironment(), "go", "list", "-m", "-f", "{{.Path}}", "all")
	requireCommandSuccess(t, "list the pinned modules", list)
	modules := make(map[string]bool)
	for module := range strings.FieldsSeq(list.stdout) {
		modules[module] = true
	}
	if !modules["github.com/modelcontextprotocol/go-sdk"] {
		t.Fatalf("go.mod does not pin the MCP SDK:\n%s", list.stdout)
	}
	return modules
}

// presentationDependencies are packages that only a review renderer, its
// browser build, or its presentation tests would need.
var presentationDependencies = []string{
	"@modelcontextprotocol/ext-apps", "@playwright/test", "playwright", "esbuild", "vite", "react", "react-dom",
	"preact", "vue", "svelte", "lit", "tailwindcss", "postcss", "@stele/review-ui",
}

// presentationFile reports why a public source or package path is product
// presentation: renderer source, styling, markup, or a browser build.
func presentationFile(path string) string {
	switch {
	case strings.HasPrefix(path, "ui/"):
		return "renderer source"
	case strings.Contains(path, "mcp-review") && strings.HasPrefix(path, "scripts/"):
		return "a browser build or development script"
	case strings.HasPrefix(path, "docs/"), strings.HasPrefix(path, "node_modules/"):
		return ""
	}
	switch strings.ToLower(filepath.Ext(path)) {
	case ".css", ".scss", ".less", ".html", ".htm", ".tsx", ".jsx", ".vue", ".svelte":
		return "presentation markup or styling"
	}
	return ""
}

// @verifies scn.mcpreview.b7f336f20b8c.integration
// @verifies scn.projectsnapshot.a54b6676bb57.integration
// @verifies scn.specsources.9b78d4f67c10.integration
// @verifies scn.appmap.e61d7ba1a7d6.integration
// @verifies scn.appmap.0558f44ecd1b.integration
func TestPublicSourceAndPackageContainNoProductPresentation(t *testing.T) {
	repositoryRoot := testRepositoryRoot(t)
	source := runCommand(repositoryRoot, testEnvironment(), "git", "ls-files", "--cached", "--others",
		"--exclude-standard")
	requireCommandSuccess(t, "list the public source tree", source)
	sourcePaths := make(map[string]bool)
	for path := range strings.FieldsSeq(source.stdout) {
		if _, err := os.Stat(filepath.Join(repositoryRoot, filepath.FromSlash(path))); err != nil {
			continue // deleted in the working tree
		}
		sourcePaths[path] = true
		if reason := presentationFile(path); reason != "" {
			t.Errorf("the public source tree contains %s: %s", reason, path)
		}
		if strings.HasPrefix(path, "tests/") && strings.Contains(path, "review-ui/") &&
			!strings.HasSuffix(path, ".mts") && !strings.HasSuffix(path, ".mjs") {
			t.Errorf("the compatibility harness contains a non-harness file: %s", path)
		}
	}
	for _, path := range []string{
		"internal/stele/review.go", "tools/reviewfixtures/main.go",
		"fixtures/review-snapshot/v1/plan-change.json", "fixtures/review-snapshot/v1/implementation-change.json",
		"fixtures/review-snapshot/v1/plan-targets.json", "fixtures/review-snapshot/v1/plan-statements.json",
		"internal/stele/project.go", "tools/reviewfixtures/project.go",
		"fixtures/project-snapshot/v1/project.json", "fixtures/app-map/v1/app-map.json",
		"fixtures/app-map/v1/app-map-targets.json", "tools/reviewfixtures/appmap.go",
	} {
		if !sourcePaths[path] {
			t.Errorf("the public source tree lacks the contract or boundary file %s", path)
		}
	}

	environment := setEnvironmentVariable(testEnvironment(), "NPM_CONFIG_CACHE", filepath.Join(t.TempDir(), "cache"))
	pack := runCommand(repositoryRoot, environment, "npm", "pack", "--dry-run", "--json", "--ignore-scripts")
	requireCommandSuccess(t, "list the packed files", pack)
	var packed []struct {
		Files []struct {
			Path string `json:"path"`
		} `json:"files"`
	}
	if err := json.Unmarshal([]byte(pack.stdout), &packed); err != nil || len(packed) != 1 {
		t.Fatalf("decode npm pack output: %v\n%s", err, pack.stdout)
	}
	fixtures := 0
	packedPaths := make(map[string]bool, len(packed[0].Files))
	for _, file := range packed[0].Files {
		packedPaths[file.Path] = true
		if reason := presentationFile(file.Path); reason != "" || strings.HasPrefix(file.Path, "tests/") {
			t.Errorf("the packed package contains %s: %s", reason, file.Path)
		}
		if strings.HasPrefix(file.Path, "fixtures/review-snapshot/v1/") {
			fixtures++
		}
	}
	if fixtures < 5 {
		t.Errorf("the packed package has %d canonical fixture files", fixtures)
	}
	for _, name := range []string{"project.json", "project-outline.json", "project-capability.json", "fixture.json"} {
		if !packedPaths["fixtures/project-snapshot/v1/"+name] {
			t.Errorf("the packed package lacks the project snapshot fixture %s", name)
		}
	}
	for _, name := range []string{
		"app-map.json", "fixture.json", "projects/ride-hail/stele.config.json",
		"projects/ride-hail/scripts/ui-adapter.mjs", "projects/ride-hail/design/rider-home-light.png",
		"projects/ride-hail/openspec/app-map/record.jsonl",
		"projects/ride-hail/openspec/changes/accessible-rides/ui-verification-plan.json",
		"app-map-targets.json", "projects/ride-hail-targets/stele.config.json",
		"projects/ride-hail-targets/scripts/ui-adapter.mjs", "projects/ride-hail-targets/design/web/rider-home.png",
		"projects/ride-hail-targets/openspec/app-map/record.web.jsonl",
		"projects/ride-hail-targets/openspec/app-map/record.mobile.jsonl",
		"projects/ride-hail-targets/openspec/changes/pin-pickup/app-map/record.mobile.jsonl",
	} {
		if !packedPaths["fixtures/app-map/v1/"+name] {
			t.Errorf("the packed package lacks the app map fixture %s", name)
		}
	}
	sourceCases, err := filepath.Glob(filepath.Join(repositoryRoot, "fixtures", "source-adapter", "v1", "cases", "*",
		"*",
		"case.json"))
	if err != nil || len(sourceCases) == 0 {
		t.Fatalf("no source adapter cases: %v", err)
	}
	sourceFiles := []string{
		"fixtures/source-adapter/v1/request.schema.json",
		"fixtures/source-adapter/v1/response.schema.json", "fixtures/source-adapter/v1/mcp-options.schema.json",
	}
	for _, path := range sourceCases {
		relative, _ := filepath.Rel(repositoryRoot, path)
		sourceFiles = append(sourceFiles, filepath.ToSlash(relative))
	}
	for _, path := range sourceFiles {
		if !packedPaths[path] {
			t.Errorf("the packed package lacks the source adapter fixture %s", path)
		}
	}

	var manifest struct {
		Dependencies    map[string]string `json:"dependencies"`
		DevDependencies map[string]string `json:"devDependencies"`
		Scripts         map[string]string `json:"scripts"`
	}
	readJSONFile(t, filepath.Join(repositoryRoot, "package.json"), &manifest)
	for _, dependency := range presentationDependencies {
		if manifest.Dependencies[dependency] != "" || manifest.DevDependencies[dependency] != "" {
			t.Errorf("package.json depends on the presentation package %s", dependency)
		}
	}
	for name, script := range manifest.Scripts {
		if strings.Contains(script, "mcp-review") || strings.Contains(script, "playwright") {
			t.Errorf("package.json script %s builds or tests presentation: %s", name, script)
		}
	}
}

// requirePackageVersion checks that the installed binary names the version of
// the package it was packed from.
func requirePackageVersion(t *testing.T, repositoryRoot string, result commandResult) {
	t.Helper()
	requireCommandSuccess(t, "print the installed version", result)
	var manifest struct {
		Version string `json:"version"`
	}
	readJSONFile(t, filepath.Join(repositoryRoot, "package.json"), &manifest)
	if strings.TrimSpace(result.stdout) != manifest.Version || manifest.Version == "" {
		t.Fatalf("installed stele --version = %q, package version %q", result.stdout, manifest.Version)
	}
}

// requireCheckGate runs `stele check --all` as GitHub Actions does, without a
// terminal and with GITHUB_ACTIONS=true, after the change gets a plan that
// nobody approved.
func requireCheckGate(t *testing.T, consumerRoot string, environment []string, steleExecutable string) {
	t.Helper()
	// The unapproved plan is the project's only problem: the specification is
	// annotated and the test anchors the planned evidence ID.
	requireCommandSuccess(t, "annotate the consumer specifications",
		runCommand(consumerRoot, environment, steleExecutable, "annotate", "--all"))
	testPath := filepath.Join(consumerRoot, "tests", "example.test.mts")
	testSource, err := os.ReadFile(testPath)
	if err != nil {
		t.Fatalf("read the consumer test: %v", err)
	}
	mustWriteFile(t, testPath, strings.Replace(string(testSource), "@verifies scn.example.abcdef012345\n",
		"@verifies scn.example.abcdef012345.unit\n", 1))
	mustWriteFile(t, filepath.Join(consumerRoot, "openspec", "changes", "example", "linkage-plan.json"),
		`{"schemaVersion":2,"changeId":"example","scenarios":{"scn.example.abcdef012345":{"evidence":[`+
			`{"id":"scn.example.abcdef012345.unit","level":"unit","rationale":"Pure function."}]}}}`)
	check := runCommand(consumerRoot, setEnvironmentVariable(environment, "GITHUB_ACTIONS", "true"), steleExecutable,
		"check", "--all")
	var exitError *exec.ExitError
	if !errors.As(check.err, &exitError) || exitError.ExitCode() != 1 {
		t.Fatalf("stele check --all: %v\nstderr:\n%s\nstdout:\n%s", check.err, check.stderr, check.stdout)
	}
	if !strings.Contains(check.stdout, "PLAN_UNAPPROVED") ||
		!strings.HasSuffix(check.stdout, "\n") ||
		!strings.HasPrefix(lastLine(check.stdout), "✗ FAILED  check · all scopes — ") {
		t.Fatalf("stele check --all summary:\n%s", check.stdout)
	}
	if strings.Contains(check.stdout+check.stderr, "\x1b") || !strings.Contains(check.stderr, "test execution:") {
		t.Fatalf("stele check --all progress without a terminal:\n%q", check.stderr)
	}
	requireOnlyPlanAnnotations(t, check.stderr)
}

// testEnvironment is the environment of every command this test starts,
// without GitHub Actions and its step summary unless a step sets them, so the output is the same
// locally and in CI, and without any GIT_ variable, which Git exports to its
// hooks pointing at the repository being committed to, so Git in a consumer
// project never reaches this repository.
func testEnvironment() []string {
	environment := os.Environ()
	for _, name := range []string{"GITHUB_ACTIONS", "GITHUB_WORKSPACE", "GITHUB_STEP_SUMMARY"} {
		environment = removeEnvironmentVariable(environment, name)
	}
	filtered := make([]string, 0, len(environment))
	for _, variable := range environment {
		if !strings.HasPrefix(variable, "GIT_") {
			filtered = append(filtered, variable)
		}
	}
	return filtered
}

// requireOnlyPlanAnnotations checks that the GitHub Actions annotations on
// standard error are errors titled PLAN_UNAPPROVED, and that there is one.
func requireOnlyPlanAnnotations(t *testing.T, stderr string) {
	t.Helper()
	annotations := 0
	for line := range strings.SplitSeq(stderr, "\n") {
		if !strings.HasPrefix(line, "::") {
			continue
		}
		annotations++
		if !strings.HasPrefix(line, "::error ") || !strings.Contains(line, ",title=PLAN_UNAPPROVED::") {
			t.Fatalf("stele check --all annotation %q is not a PLAN_UNAPPROVED error:\n%s", line, stderr)
		}
	}
	if annotations == 0 {
		t.Fatalf("stele check --all wrote no annotations in GitHub Actions:\n%s", stderr)
	}
}

func lastLine(text string) string {
	lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	return lines[len(lines)-1]
}

func packageExecutable(consumerRoot, name string) string {
	executable := filepath.Join(consumerRoot, "node_modules", ".bin", name)
	if runtime.GOOS == "windows" {
		executable += ".cmd"
	}
	return executable
}

func testRepositoryRoot(t *testing.T) string {
	t.Helper()
	_, filename, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("determine integration test source path")
	}
	return filepath.Dir(filepath.Dir(filename))
}

func writeConsumerFixture(t *testing.T, consumerRoot string) {
	t.Helper()
	changeRoot := filepath.Join(consumerRoot, "openspec", "changes", "example")
	mustCreateDirectory(t, filepath.Join(changeRoot, "specs", "example"))
	mustCreateDirectory(t, filepath.Join(consumerRoot, "src"))
	mustCreateDirectory(t, filepath.Join(consumerRoot, "tests"))

	files := map[string]string{
		filepath.Join(changeRoot, ".openspec.yaml"): "schema: stele\n",
		filepath.Join(changeRoot, "proposal.md"): "# Proposal: Package boundary\n\n" +
			"## Why\n\nProve the installed package.\n\n" +
			"## What Changes\n\n- Add a deterministic example.\n\n" +
			"## Capabilities\n\n- `example`: Return a value.\n\n" +
			"## Impact\n\nNo production impact.\n",
		filepath.Join(changeRoot, "design.md"): "# Design\n\nUse one pure function and one exact test.\n",
		filepath.Join(changeRoot, "tasks.md"):  "# Tasks\n\n- [x] Implement the example.\n",
		filepath.Join(changeRoot, "specs", "example", "spec.md"): strings.Join([]string{
			"## ADDED Requirements",
			"",
			"### Requirement: Return a value",
			"Verification-ID: req.example.0123456789ab",
			"",
			"The system SHALL return the supplied value.",
			"",
			"#### Scenario: Value supplied",
			"Verification-ID: scn.example.abcdef012345",
			"",
			"- **WHEN** a value is supplied",
			"- **THEN** the same value is returned",
			"",
		}, "\n"),
		filepath.Join(consumerRoot, "src", "example.mts"): "// @implements req.example.0123456789ab\n" +
			"export function value(input: string): string { return input; }\n",
		filepath.Join(consumerRoot, "tests", "example.test.mts"): strings.Join([]string{
			`import assert from "node:assert/strict";`,
			`import test from "node:test";`,
			`import { value } from "../src/example.mts";`,
			"// @verifies scn.example.abcdef012345",
			`test("returns the supplied value", () => assert.equal(value("proof"), "proof"));`,
			"",
		}, "\n"),
	}

	for filename, content := range files {
		mustWriteFile(t, filename, content)
	}
}

func runCommand(directory string, environment []string, name string, arguments ...string) commandResult {
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	command := exec.Command(name, arguments...)
	command.Dir = directory
	command.Env = environment
	command.Stdout = &stdout
	command.Stderr = &stderr
	err := command.Run()
	return commandResult{stdout: stdout.String(), stderr: stderr.String(), err: err}
}

func requireCommandSuccess(t *testing.T, description string, result commandResult) {
	t.Helper()
	if result.err == nil {
		return
	}
	t.Fatalf(
		"%s: %v\nstderr:\n%s\nstdout:\n%s",
		description,
		result.err,
		result.stderr,
		result.stdout,
	)
}

func mustCreateDirectory(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatalf("create directory %s: %v", path, err)
	}
}

func mustWriteFile(t *testing.T, path string, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write file %s: %v", path, err)
	}
}

func readJSONFile(t *testing.T, path string, target any) {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read JSON file %s: %v", path, err)
	}
	if err := json.Unmarshal(content, target); err != nil {
		t.Fatalf("decode JSON file %s: %v", path, err)
	}
}

func requireFile(t *testing.T, path string) {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat expected file %s: %v", path, err)
	}
	if info.IsDir() {
		t.Fatalf("expected file at %s, found directory", path)
	}
}

func setEnvironmentVariable(environment []string, name string, value string) []string {
	return append(removeEnvironmentVariable(environment, name), fmt.Sprintf("%s=%s", name, value))
}

func removeEnvironmentVariable(environment []string, name string) []string {
	prefix := name + "="
	filtered := make([]string, 0, len(environment))
	for _, variable := range environment {
		if !strings.HasPrefix(variable, prefix) {
			filtered = append(filtered, variable)
		}
	}
	return filtered
}

// workspaceHost is a `stele open --workspace` process this test owns.
type workspaceHost struct {
	address string
}

// startInstalledWorkspaceHost starts the installed command over a project with
// a local renderer build and returns the page address it printed. It stops
// only the process it started.
func startInstalledWorkspaceHost(t *testing.T, root, steleExecutable string) workspaceHost {
	t.Helper()
	renderer := t.TempDir()
	for _, entry := range []string{"full", "workspace"} {
		mustCreateDirectory(t, filepath.Join(renderer, entry))
		mustWriteFile(t, filepath.Join(renderer, entry, "index.js"), "export function mount() {}\n")
		mustWriteFile(t, filepath.Join(renderer, entry, "stylex.css"), "body { margin: 0 }\n")
	}
	command := exec.Command(steleExecutable, "open", "--workspace", "--no-browser", "--root", root,
		"--renderer", renderer)
	command.Dir, command.Env = root, testEnvironment()
	var stderr bytes.Buffer
	command.Stderr = &stderr
	stdout, err := command.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := command.Start(); err != nil {
		t.Fatalf("start the workspace host: %v", err)
	}
	exited := make(chan struct{})
	go func() {
		_ = command.Wait()
		close(exited)
	}()
	t.Cleanup(func() {
		_ = command.Process.Signal(os.Interrupt)
		select {
		case <-exited:
		case <-time.After(10 * time.Second):
			_ = command.Process.Kill()
			<-exited
		}
	})
	lines := make(chan string, 1)
	go func() {
		line, _ := bufio.NewReader(stdout).ReadString('\n')
		lines <- strings.TrimSpace(line)
	}()
	select {
	case line := <-lines:
		if !strings.HasPrefix(line, "http://127.0.0.1:") {
			t.Fatalf("the workspace host printed %q, stderr: %s", line, stderr.String())
		}
		return workspaceHost{address: line}
	case <-time.After(30 * time.Second):
		t.Fatalf("the workspace host printed no address, stderr: %s", stderr.String())
	}
	return workspaceHost{}
}

// get requests a route of the host and returns the status and body.
func (host workspaceHost) get(t *testing.T, route string) (int, string) {
	t.Helper()
	response, err := http.Get(host.address + route)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	return response.StatusCode, string(body)
}

// projectFiles lists every file of a project with its content, so a test can
// prove that requests wrote nothing.
func projectFiles(t *testing.T, root string) map[string]string {
	t.Helper()
	files := map[string]string{}
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil || !entry.Type().IsRegular() {
			return err
		}
		content, readErr := os.ReadFile(path)
		files[path] = string(content)
		return readErr
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

// requireInstalledWorkspaceFreshness starts the installed workspace host over
// the consumer project, discovers the freshness route through its session,
// checks the identities of the project it loaded before and after a saved
// edit, and proves the hints leave the ordinary contracts and the project
// files as they were.
func requireInstalledWorkspaceFreshness(t *testing.T, consumerRoot, steleExecutable string) {
	t.Helper()
	host := startInstalledWorkspaceHost(t, consumerRoot, steleExecutable)
	status, body := host.get(t, "api/session")
	var session struct {
		Routes []string `json:"routes"`
	}
	if status != http.StatusOK || json.Unmarshal([]byte(body), &session) != nil ||
		!slices.Contains(session.Routes, "api/freshness") {
		t.Fatalf("the installed session does not advertise api/freshness: %d %s", status, body)
	}
	status, project := host.get(t, "api/project")
	var snapshot struct {
		SchemaVersion int    `json:"schemaVersion"`
		Digest        string `json:"digest"`
		Repository    struct {
			InputDigest string `json:"inputDigest"`
		} `json:"repository"`
	}
	if status != http.StatusOK || json.Unmarshal([]byte(project), &snapshot) != nil || snapshot.Digest == "" ||
		snapshot.Repository.InputDigest == "" {
		t.Fatalf("project: %d %s", status, project)
	}
	cli := runCommand(consumerRoot, testEnvironment(), steleExecutable, "project", "--json", "--root", consumerRoot)
	requireCommandSuccess(t, "print the project", cli)
	if strings.TrimSpace(project) != strings.TrimSpace(cli.stdout) {
		t.Fatal("the host's project bytes differ from the command line's")
	}
	status, review := host.get(t, "api/snapshot?change=example&phase=plan")
	if status != http.StatusOK || !strings.Contains(review, `"schemaVersion":`) {
		t.Fatalf("review snapshot: %d %s", status, review)
	}
	route := "api/freshness?digest=" + snapshot.Digest + "&inputDigest=" + snapshot.Repository.InputDigest
	untouched := projectFiles(t, consumerRoot)
	want := `{"schemaVersion":1,"state":"unchanged"}`
	if status, body := host.get(t, route); status != http.StatusOK || strings.TrimSpace(body) != want {
		t.Fatalf("first hint: %d %s", status, body)
	}
	requireSameFiles(t, untouched, projectFiles(t, consumerRoot), "an unchanged hint")
	design := filepath.Join(consumerRoot, "openspec", "changes", "example", "specs", "example", "spec.md")
	original, err := os.ReadFile(design)
	if err != nil {
		t.Fatal(err)
	}
	mustWriteFile(t, design, string(original)+"\nA saved edit.\n")
	edited := projectFiles(t, consumerRoot)
	want = `{"schemaVersion":1,"state":"refresh"}`
	if status, body := host.get(t, route); status != http.StatusOK || strings.TrimSpace(body) != want {
		t.Fatalf("second hint: %d %s", status, body)
	}
	requireSameFiles(t, edited, projectFiles(t, consumerRoot), "a refresh hint")
	if status, body := host.get(t, "api/freshness?digest=bad"); status != http.StatusBadRequest ||
		!strings.Contains(body, `"error"`) {
		t.Fatalf("malformed hint request: %d %s", status, body)
	}
	for _, name := range []string{"approval-log.json", "events"} {
		if _, err := os.Stat(filepath.Join(consumerRoot, "openspec", "changes", "example", name)); err == nil {
			t.Fatalf("a freshness request recorded %s", name)
		}
	}
	mustWriteFile(t, design, string(original))
}

// requireSameFiles fails when a request created, removed or changed a file.
func requireSameFiles(t *testing.T, before, after map[string]string, request string) {
	t.Helper()
	if len(before) != len(after) {
		t.Fatalf("%s changed the number of project files from %d to %d", request, len(before), len(after))
	}
	for path, content := range before {
		if after[path] != content {
			t.Fatalf("%s wrote %s", request, path)
		}
	}
}
