package stele

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// countOpens records every contained read.
func countOpens(t *testing.T) *[]string {
	t.Helper()
	opened := make([]string, 0)
	original := openContained
	t.Cleanup(func() { openContained = original })
	openContained = func(name string) (io.ReadCloser, error) {
		opened = append(opened, name)
		return original(name)
	}
	return &opened
}

// @verifies scn.uiverification.a472be88529e.unit
func TestUIReferencesStayInsideTheProject(t *testing.T) {
	outside := t.TempDir()
	writeFixture(t, outside, "secret.png", "outside bytes")
	for _, test := range []struct{ name, reference, want string }{
		{"absolute", filepath.Join(outside, "secret.png"), "not a workspace-relative path"},
		{"climbing", "../" + filepath.Base(outside) + "/secret.png", "climbs out of the project"},
		{"link", "design/escape.png", "resolves outside the project"},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := uiFixture(t)
			link := filepath.Join(root, "design", "escape.png")
			if err := os.Symlink(filepath.Join(outside, "secret.png"), link); err != nil {
				t.Fatal(err)
			}
			scope := flowScope(root)
			scope.Design.Locator = test.reference
			writeUIPlan(t, root, UiPlan{SchemaVersion: 1, ChangeID: "checkout", Scopes: []UiScope{scope}})
			opened := countOpens(t)
			report := verifyUI(t, root, "proposal", nil)
			unsafe := diagnosticsWithCode(report.Diagnostics, "UI_REFERENCE_UNSAFE")
			if len(unsafe) != 1 || !strings.Contains(unsafe[0].Message, test.want) ||
				identityOf(unsafe[0]) != uiFlowScope {
				t.Fatalf("UI_REFERENCE_UNSAFE = %#v", unsafe)
			}
			for _, name := range *opened {
				if strings.Contains(name, "secret.png") {
					t.Fatalf("the outside file was read: %s", name)
				}
			}
		})
	}
	root := uiFixture(t)
	for _, test := range []struct{ reference, want string }{
		{"", "the reference is empty"},
		{"https://example.com/a.png", "not a workspace-relative path"},
		{`design\checkout.png`, "not a workspace-relative path"},
		{"..", "climbs out of the project"},
		{"design/../../x", "climbs out of the project"},
	} {
		if _, problem := containedPath(root, test.reference); !strings.HasSuffix(problem, test.want) {
			t.Fatalf("%q: problem %q, want %q", test.reference, problem, test.want)
		}
	}
	if path, problem := containedPath(root, "design/./not-yet.png"); problem != "" ||
		!strings.HasSuffix(path, filepath.Join("design", "not-yet.png")) {
		t.Fatalf("a missing contained path = %q %q", path, problem)
	}
	_, problem := containedPath(filepath.Join(root, "missing-root"), "a.png")
	if problem != "the project root cannot be resolved" {
		t.Fatalf("missing root = %q", problem)
	}
	if err := os.Symlink("loop", filepath.Join(root, "loop")); err != nil {
		t.Fatal(err)
	}
	if _, problem := containedPath(root, "loop"); problem != "the reference cannot be resolved" {
		t.Fatalf("link loop = %q", problem)
	}
	writeFixture(t, root, "large.bin", "0123456789")
	if _, _, err := readContained(root, "large.bin", 4); !errors.Is(err, errUIReferenceTooLarge) {
		t.Fatalf("large read = %v", err)
	}
	if _, _, err := readContained(root, "absent.bin", 4); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing read = %v", err)
	}
	original := openContained
	t.Cleanup(func() { openContained = original })
	openContained = func(string) (io.ReadCloser, error) { return failingReader{}, nil }
	if _, _, err := readContained(root, "large.bin", 4); err == nil || err.Error() != "read failed" {
		t.Fatalf("failed read = %v", err)
	}
}

// failingReader fails every read.
type failingReader struct{}

func (failingReader) Read([]byte) (int, error) { return 0, errors.New("read failed") }
func (failingReader) Close() error             { return nil }

// @verifies scn.uiverification.05d0ad6ffaa3.unit
func TestUIRemoteLocatorsMustBeAllowlistedAndSecretFree(t *testing.T) {
	config := `, "providers": {"figma": {"allowedPrefixes": ["https://www.figma.com/design/AbCdEf/"]}}`
	for _, test := range []struct{ name, provider, locator, want, secret string }{
		{"undeclared provider", "sketch", "https://www.sketch.com/s/abc", `provider "sketch" is not declared`, ""},
		{
			"unlisted prefix", "figma", "https://www.figma.com/design/Other/Shop",
			"does not start with an allowed prefix", "",
		},
		{
			"user information", "figma", "https://jens:hunter2@www.figma.com/design/AbCdEf/Shop",
			"contains user information", "hunter2",
		},
		{
			"token query", "figma", "https://www.figma.com/design/AbCdEf/Shop?node-id=1-2&access_token=s3cr3t",
			`carries "access_token"`, "s3cr3t",
		},
		{
			"signed fragment", "figma", "https://www.figma.com/design/AbCdEf/Shop#X-Amz-Signature=abc123;v=1",
			`carries "X-Amz-Signature"`, "abc123",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := uiFixture(t)
			writeFixture(t, root, "stele.config.json", `{"schemaVersion": 1, "ui": {"adapter": {"command": ["x"]}`+
				config+`}}`)
			scope := flowScope(root)
			scope.Design.Provider, scope.Design.Locator = test.provider, test.locator
			writeUIPlan(t, root, UiPlan{SchemaVersion: 1, ChangeID: "checkout", Scopes: []UiScope{scope}})
			var human, machine bytes.Buffer
			Run([]string{
				"verify", "--root", root, "--change", "checkout", "--stage", "proposal", "--color", "never",
				"--details",
			}, &human, io.Discard)
			Run([]string{"verify", "--root", root, "--change", "checkout", "--stage", "proposal", "--json"}, &machine,
				io.Discard)
			var report Report
			mustJSONUnmarshal(t, machine.String(), &report)
			unsafe := diagnosticsWithCode(report.Diagnostics, "UI_REFERENCE_UNSAFE")
			if len(unsafe) != 1 || !strings.Contains(unsafe[0].Message, test.want) {
				t.Fatalf("UI_REFERENCE_UNSAFE = %#v", unsafe)
			}
			if !strings.Contains(human.String(), "UI_REFERENCE_UNSAFE") {
				t.Fatalf("the human report does not name the finding:\n%s", human.String())
			}
			_, show, _ := runUI(t, root, "show", "--change", "checkout", "--json")
			for _, output := range []string{human.String(), machine.String(), show} {
				if test.secret != "" && strings.Contains(output, test.secret) {
					t.Fatalf("an output contains the secret %q:\n%s", test.secret, output)
				}
			}
			if test.secret != "" && !strings.Contains(machine.String(), "REDACTED") {
				t.Fatalf("the locator is not redacted:\n%s", machine.String())
			}
			// An unsafe locator never reaches an adapter.
			writeCurrentInventory(t, root, inventoryOf(uiFlowScope, test.provider, flowMembers()))
			if code, _, stderr := runUI(t, root, "discover", "--change", "checkout"); code != 2 ||
				!strings.Contains(stderr, "unsafe design locator") {
				t.Fatalf("discover = %d %s", code, stderr)
			}
		})
	}
	problem, redacted := remoteLocatorProblem(nil, "figma", "https://x/%zz")
	if problem != "the locator is not a valid URL" ||
		redacted != "[invalid locator]" {
		t.Fatalf("invalid URL = %q %q", problem, redacted)
	}
	if keys, redacted := redactSecretKeys("%zz=1&page=2"); keys != nil || redacted != "%zz=1&page=2" {
		t.Fatalf("undecodable key = %v %q", keys, redacted)
	}
}

// @verifies scn.uiverification.dedddc918274.unit
func TestUIRemoteDesignsVerifyWithoutNetworkAccess(t *testing.T) {
	root := uiFixture(t)
	writeFixture(t, root, "stele.config.json", `{"schemaVersion": 1, "ui": {"providers": {"figma": `+
		`{"allowedPrefixes": ["https://www.figma.com/design/AbCdEf/"]}}}}`)
	scope := flowScope(root)
	scope.Design = UiDesign{
		Provider: "figma", Locator: "https://www.figma.com/design/AbCdEf/Shop?node-id=12-34",
		Selector: "checkout-flow", Digest: digestOf("figma node 12-34"),
	}
	writeUIPlan(t, root, UiPlan{SchemaVersion: 1, ChangeID: "checkout", Scopes: []UiScope{scope}})
	writeCurrentInventory(t, root, inventoryOf(uiFlowScope, "figma", flowMembers()))
	approveUIFixture(t, root)

	// Any network attempt in this process is recorded and fails.
	attempts := 0
	transport, resolver := http.DefaultTransport, net.DefaultResolver
	t.Cleanup(func() { http.DefaultTransport, net.DefaultResolver = transport, resolver })
	http.DefaultTransport = roundTripper(func(*http.Request) (*http.Response, error) {
		attempts++
		return nil, errors.New("network unavailable")
	})
	net.DefaultResolver = &net.Resolver{PreferGo: true, Dial: func(context.Context, string, string) (net.Conn, error) {
		attempts++
		return nil, errors.New("network unavailable")
	}}

	storeMatchedResults(t, root, nil)
	report := verifyUI(t, root, "implementation", passingEvidence(t, root))
	if report.Verdicts.UI != "passed" || len(uiDiagnostics(report, "UI_")) != 0 {
		t.Fatalf("remote design verification = %#v %#v", report.Verdicts, uiDiagnostics(report, "UI_"))
	}
	// The planned digest is judged only against what the manifest reports.
	storeMatchedResults(t, root, func(result *UiStoredCapture) { result.DesignDigest = digestOf("figma node 99") })
	report = verifyUI(t, root, "implementation", passingEvidence(t, root))
	if report.Verdicts.UI != "failed" ||
		report.UI.Scopes[0].Captures[0].Findings[0].Code != "UI_RESULT_DESIGN_MISMATCH" {
		t.Fatalf("design mismatch = %#v", report.UI.Scopes[0].Captures[0])
	}
	if code, _, _ := runUI(t, root, "show", "--change", "checkout"); code != 0 {
		t.Fatal("ui show failed")
	}
	if attempts != 0 {
		t.Fatalf("verification attempted %d network requests", attempts)
	}
}

type roundTripper func(*http.Request) (*http.Response, error)

func (function roundTripper) RoundTrip(request *http.Request) (*http.Response, error) {
	return function(request)
}

// @verifies scn.uiverification.83e126874807.unit
func TestUIDetectsAChangedLocalDesignFile(t *testing.T) {
	root := discoveredFixture(t)
	planned := flowScope(root).Design.Digest
	writeFixture(t, root, uiDesignPath, "redrawn design bytes")
	current := uiContentDigest([]byte("redrawn design bytes"))
	for _, stage := range []string{"proposal", "implementation"} {
		report := verifyUI(t, root, stage, nil)
		mismatch := diagnosticsWithCode(report.Diagnostics, "UI_DESIGN_DIGEST_MISMATCH")
		if len(mismatch) != 1 || report.Verdicts.Linkage != "fail" {
			t.Fatalf("%s: UI_DESIGN_DIGEST_MISMATCH = %#v", stage, mismatch)
		}
		for _, want := range []string{uiDesignPath, planned, current} {
			if !strings.Contains(mismatch[0].Message, want) {
				t.Fatalf("the finding does not name %s: %s", want, mismatch[0].Message)
			}
		}
	}
	removeFixture(t, root, uiDesignPath)
	report := verifyUI(t, root, "proposal", nil)
	if mismatch := diagnosticsWithCode(report.Diagnostics, "UI_DESIGN_DIGEST_MISMATCH"); len(mismatch) != 1 ||
		!strings.Contains(mismatch[0].Message, "cannot be read") {
		t.Fatalf("missing design = %#v", mismatch)
	}
	scope := flowScope(root)
	scope.Design.Locator = uiDesignPath
	scope.Design.Preview = "../preview.png"
	writeFixture(t, root, uiDesignPath, "design bytes")
	writeUIPlan(t, root, UiPlan{
		SchemaVersion: 1, ChangeID: "checkout", Baselines: "committed", BaselineDir: "/tmp",
		Scopes: []UiScope{scope},
	})
	report = verifyUI(t, root, "proposal", nil)
	var messages []string
	for _, item := range diagnosticsWithCode(report.Diagnostics, "UI_REFERENCE_UNSAFE") {
		messages = append(messages, item.Message)
	}
	if len(messages) != 2 || !strings.Contains(strings.Join(messages, "\n"), "design preview ../preview.png") ||
		!strings.Contains(strings.Join(messages, "\n"), "baselineDir /tmp") {
		t.Fatalf("unsafe preview and baselineDir = %v", messages)
	}
}

func TestUIConfigurationIsStrict(t *testing.T) {
	for _, test := range []struct{ name, ui, want string }{
		{"unknown field", `{"adapters": {}}`, `unknown field "adapters"`},
		{"provider name", `{"providers": {"Figma": {"allowedPrefixes": ["https://a/"]}}}`, `provider "Figma"`},
		{"file provider", `{"providers": {"file": {"allowedPrefixes": ["https://a/"]}}}`, "built in"},
		{"no prefixes", `{"providers": {"figma": {"allowedPrefixes": []}}}`, "at least one URL prefix"},
		{"prefix scheme", `{"providers": {"figma": {"allowedPrefixes": ["ftp://a/"]}}}`, "http or https URL"},
		{"prefix query", `{"providers": {"figma": {"allowedPrefixes": ["https://a/?t=1"]}}}`, "http or https URL"},
		{"empty command", `{"adapter": {"command": []}}`, "adapter.command must list"},
		{"blank program", `{"adapter": {"command": [" "]}}`, "adapter.command must list"},
		{"image limit", `{"limits": {"imageBytes": 200000000}}`, "limits.imageBytes must be between 1 and 100000000"},
		{"negative", `{"limits": {"captures": -1}}`, "limits.captures"},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := uiFixture(t)
			writeFixture(t, root, "stele.config.json", `{"schemaVersion": 1, "ui": `+test.ui+`}`)
			for _, command := range [][]string{{"verify"}, {"ui", "show"}} {
				var stderr bytes.Buffer
				code := Run(append(command, "--root", root, "--change", "checkout"), io.Discard, &stderr)
				if code != 2 || !strings.Contains(stderr.String(), "invalid ui object in stele.config.json") ||
					!strings.Contains(stderr.String(), test.want) {
					t.Fatalf("%v = %d %s", command, code, stderr.String())
				}
			}
		})
	}
	config, err := parseUIConfig(json.RawMessage(`{"limits": {"imageBytes": 5, "recordingMs": 7}}`), nil)
	if err != nil {
		t.Fatal(err)
	}
	if limits := config.limits(); limits.ImageBytes != 5 || limits.RecordingMs != 7 ||
		limits.RecordingBytes != uiDefaultLimits.RecordingBytes || limits.Captures != uiDefaultLimits.Captures {
		t.Fatalf("limits = %#v", limits)
	}
	if limits := (&UiConfig{}).limits(); limits != uiDefaultLimits {
		t.Fatalf("default limits = %#v", limits)
	}
	if command := config.command(); command != nil {
		t.Fatalf("command without an adapter = %v", command)
	}
	if _, declared := (*UiConfig)(nil).provider("figma"); declared {
		t.Fatal("a nil configuration declares a provider")
	}
	if config, err := parseUIConfig(nil, nil); config != nil || err != nil {
		t.Fatalf("no ui object = %v %v", config, err)
	}
}
