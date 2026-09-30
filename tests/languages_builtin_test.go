//go:build integration

package tests

import (
	"encoding/json"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// languagePin is the part of internal/stele/languages.pin.json these tests read.
type languagePin struct {
	Manifest struct {
		Adapters []struct {
			Name    string `json:"name"`
			Version string `json:"version"`
			Runtime *struct {
				Node string `json:"node"`
			} `json:"runtime"`
			Files []struct {
				Path       string `json:"path"`
				Platform   string `json:"platform"`
				Sha256     string `json:"sha256"`
				Executable bool   `json:"executable"`
			} `json:"files"`
		} `json:"adapters"`
	} `json:"manifest"`
}

func readLanguagePin(t *testing.T, repositoryRoot string) languagePin {
	t.Helper()
	content, err := os.ReadFile(filepath.Join(repositoryRoot, "internal", "stele", "languages.pin.json"))
	if err != nil {
		t.Fatal(err)
	}
	var pin languagePin
	if err := json.Unmarshal(content, &pin); err != nil {
		t.Fatal(err)
	}
	return pin
}

var languageTargets = []string{"darwin-amd64", "darwin-arm64", "linux-amd64", "linux-arm64"}

// @verifies scn.languageadapters.01c714e75a83.integration
func TestBuiltInLanguageAdaptersEmbedOnlyTheirPlatform(t *testing.T) {
	repositoryRoot := testRepositoryRoot(t)
	for _, target := range languageTargets {
		system, architecture, _ := strings.Cut(target, "-")
		command := exec.Command("go", "list", "-f", `{{join .EmbedFiles "\n"}}`, "./internal/stele")
		command.Dir = repositoryRoot
		command.Env = append(os.Environ(), "GOOS="+system, "GOARCH="+architecture, "CGO_ENABLED=0")
		output, err := command.Output()
		if err != nil {
			t.Fatalf("go list for %s: %v", target, err)
		}
		platforms := map[string]bool{}
		embeddedGz := 0
		for file := range strings.FieldsSeq(string(output)) {
			parts := strings.Split(file, "/")
			if len(parts) == 4 && parts[0] == "languages" && parts[1] == "dist" {
				platforms[parts[2]] = true
				if strings.HasSuffix(file, ".gz") {
					embeddedGz++
				}
			}
		}
		if !platforms["any"] || !platforms[target] || len(platforms) != 2 || embeddedGz == 0 {
			t.Fatalf("%s embeds %v", target, platforms)
		}
	}
}

// @verifies scn.languageadapters.7c853725fcb6.integration
func TestBuiltInLanguageAdaptersPassTheCases(t *testing.T) {
	repositoryRoot := testRepositoryRoot(t)
	stele := filepath.Join(repositoryRoot, "dist", "stele")
	home := t.TempDir()
	environment := append(os.Environ(), "HOME="+home, "XDG_CACHE_HOME="+filepath.Join(home, "cache"),
		"PATH="+realNodeDirectory(t)+string(os.PathListSeparator)+os.Getenv("PATH"))
	project := t.TempDir()
	for name, content := range map[string]string{
		"openspec/specs/demo/spec.md": "# demo\n\n## Purpose\nDemo.\n\n## Requirements\n\n### Requirement: Demo\n" +
			"Verification-ID: req.demo.aaaaaaaaaaaa\n\n#### Scenario: Works\n" +
			"Verification-ID: scn.demo.bbbbbbbbbbbb\n\n" +
			"- **WHEN** it runs\n- **THEN** it works\n",
		"internal/demo/demo.go": "package demo\n\n// @implements req.demo.aaaaaaaaaaaa\nfunc Demo() {}\n",
		"src/demo.ts":           "// @implements req.demo.aaaaaaaaaaaa\nexport function demo() {}\n",
	} {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(project, name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(project, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	index := exec.Command(stele, "index", "--specs", "--root", project)
	index.Env = environment
	if output, err := index.CombinedOutput(); err != nil {
		t.Fatalf("stele index: %v\n%s", err, output)
	}
	for _, adapter := range readLanguagePin(t, repositoryRoot).Manifest.Adapters {
		executable := ""
		for _, file := range adapter.Files {
			if file.Executable && (file.Platform == "any" || file.Platform == hostPlatform()) {
				executable = extractedLanguageFile(t, home, file.Sha256, path.Base(file.Path))
			}
		}
		command := []string{executable}
		if adapter.Runtime != nil {
			command = []string{"node", executable}
		}
		conformance := exec.Command(stele, append([]string{
			"language", "conformance", "--json", "--cases",
			filepath.Join(repositoryRoot, "fixtures", "language-adapter", "recorded"), "--",
		}, command...)...)
		conformance.Dir = repositoryRoot
		conformance.Env = environment
		output, err := conformance.Output()
		var result struct {
			Adapter struct{ Name, Version string } `json:"adapter"`
			Passed  bool                           `json:"passed"`
			Cases   []struct {
				ID     string `json:"id"`
				Passed bool   `json:"passed"`
			} `json:"cases"`
		}
		if decodeErr := json.Unmarshal(output, &result); err != nil || decodeErr != nil || !result.Passed ||
			result.Adapter.Name != adapter.Name || result.Adapter.Version != adapter.Version {
			t.Fatalf("%s conformance: %v %v\n%s", adapter.Name, err, decodeErr, output)
		}
		recorded := slices.ContainsFunc(result.Cases, func(item struct {
			ID     string `json:"id"`
			Passed bool   `json:"passed"`
		},
		) bool {
			return strings.HasPrefix(item.ID, "local/")
		})
		if !recorded {
			t.Fatalf("%s ran none of the recorded cases", adapter.Name)
		}
	}
}

// realNodeDirectory links the Node.js executable itself, not a version
// manager's shim that depends on HOME, into a directory for PATH.
func realNodeDirectory(t *testing.T) string {
	t.Helper()
	output, err := exec.Command("node", "-p", "process.execPath").Output()
	if err != nil {
		t.Fatal(err)
	}
	directory := t.TempDir()
	if err := os.Symlink(strings.TrimSpace(string(output)), filepath.Join(directory, "node")); err != nil {
		t.Fatal(err)
	}
	return directory
}

func hostPlatform() string {
	output, _ := exec.Command("go", "env", "GOOS", "GOARCH").Output()
	fields := strings.Fields(string(output))
	return fields[0] + "-" + fields[1]
}

// extractedLanguageFile finds a built-in adapter file the executable
// extracted below home, in the directory named by its SHA-256.
func extractedLanguageFile(t *testing.T, home, sha256, name string) string {
	t.Helper()
	found := ""
	_ = filepath.WalkDir(home, func(file string, entry fs.DirEntry, _ error) error {
		if entry != nil && !entry.IsDir() && entry.Name() == name && filepath.Base(filepath.Dir(file)) == sha256 {
			found = file
		}
		return nil
	})
	if found == "" {
		t.Fatalf("%s was not extracted below %s", name, home)
	}
	return found
}

// @verifies scn.execution.de4d375cb67a.integration
func TestBuiltInAdaptersBoundTheInputsOfARun(t *testing.T) {
	repositoryRoot := testRepositoryRoot(t)
	stele := filepath.Join(repositoryRoot, "dist", "stele")
	environment := append(os.Environ(), "PATH="+realNodeDirectory(t)+string(os.PathListSeparator)+os.Getenv("PATH"))
	project := t.TempDir()
	write := func(name, content string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(filepath.Join(project, name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(project, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for name, content := range map[string]string{
		"openspec/changes/demo/specs/demo/spec.md": "### Requirement: Demo\nVerification-ID: req.demo.aaaaaaaaaaaa\n" +
			"#### Scenario: Go\nVerification-ID: scn.demo.bbbbbbbbbbbb\n" +
			"#### Scenario: TypeScript\nVerification-ID: scn.demo.cccccccccccc\n",
		"go.mod": "module example.com/app\n\ngo 1.24\n",
		"internal/cart/cart.go": "package cart\n\nimport \"example.com/app/internal/money\"\n\n" +
			"func Total() int { return money.Cents() }\n",
		"internal/cart/cart_test.go": "package cart\n\nimport \"testing\"\n\n" +
			"// @verifies scn.demo.bbbbbbbbbbbb.unit\n" +
			"func TestTotal(t *testing.T) { _ = Total() }\n",
		"internal/money/money.go": "package money\n\nfunc Cents() int { return 1 }\n",
		"package.json":            "{\"type\":\"module\"}\n",
		"tsconfig.json":           "{\"compilerOptions\":{\"baseUrl\":\".\",\"paths\":{\"@lib/*\":[\"lib/*\"]}}}\n",
		"src/price.ts":            "import { rate } from \"@lib/rate\";\nexport const price = rate;\n",
		"src/other.ts":            "export const other = 1;\n",
		"lib/rate.ts":             "export const rate = 1;\n",
		"tests/price.test.mts": "import test from \"node:test\";\nimport { price } from \"../src/price.js\";\n" +
			"// @verifies scn.demo.cccccccccccc.unit\nvoid test(\"prices\", () => { void price; });\n",
	} {
		write(name, content)
	}
	run := func(arguments ...string) []byte {
		t.Helper()
		command := exec.Command(stele, append(arguments, "--root", project)...)
		command.Env = environment
		output, _ := command.Output()
		return output
	}
	run("test", "--change", "demo")
	var evidence struct {
		Executions []struct {
			Path        string `json:"path"`
			InputDigest string `json:"inputDigest"`
		} `json:"executions"`
		InputSets []struct {
			Digest string            `json:"digest"`
			Scope  string            `json:"scope"`
			Files  map[string]string `json:"files"`
		} `json:"inputSets"`
	}
	content, err := os.ReadFile(filepath.Join(project, "artifacts", "test-results.json"))
	if err != nil || json.Unmarshal(content, &evidence) != nil || len(evidence.Executions) != 2 {
		t.Fatalf("evidence = %s, %v", content, err)
	}
	want := map[string][]string{
		"internal/cart/cart_test.go": {"internal/cart/cart.go", "go.mod", "internal/money/money.go"},
		"tests/price.test.mts":       {"lib/rate.ts", "package.json", "src/price.ts", "tsconfig.json"},
	}
	for _, execution := range evidence.Executions {
		for _, set := range evidence.InputSets {
			if set.Digest != execution.InputDigest {
				continue
			}
			for _, file := range want[execution.Path] {
				if set.Scope != "scoped" || set.Files[file] == "" || set.Files["src/other.ts"] != "" {
					t.Fatalf("%s inputs = %s %v", execution.Path, set.Scope, set.Files)
				}
			}
		}
	}
	executionStates := func() map[string]string {
		var report struct {
			Requirements []struct {
				Scenarios []struct {
					ID        string `json:"id"`
					Execution struct {
						State string `json:"state"`
					} `json:"execution"`
				} `json:"scenarios"`
			} `json:"requirements"`
		}
		if err := json.Unmarshal(run("verify", "--change", "demo", "--json"), &report); err != nil {
			t.Fatal(err)
		}
		states := map[string]string{}
		for _, scenario := range report.Requirements[0].Scenarios {
			states[scenario.ID] = scenario.Execution.State
		}
		return states
	}
	write("src/other.ts", "export const other = 2;\n")
	if states := executionStates(); states["scn.demo.bbbbbbbbbbbb"] == "stale" ||
		states["scn.demo.cccccccccccc"] == "stale" {
		t.Fatalf("an unrelated change made evidence stale: %v", states)
	}
	write("lib/rate.ts", "export const rate = 2;\n")
	write("internal/money/money.go", "package money\n\nfunc Cents() int { return 2 }\n")
	if states := executionStates(); states["scn.demo.bbbbbbbbbbbb"] != "stale" ||
		states["scn.demo.cccccccccccc"] != "stale" {
		t.Fatalf("a transitive change left evidence current: %v", states)
	}
}
