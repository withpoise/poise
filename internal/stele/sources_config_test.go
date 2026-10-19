package stele

import (
	"bytes"
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const sourceTestRevision = "4f2a0c1d2e3f4a5b6c7d8e9f0a1b2c3d4e5f6a7b"

// @verifies scn.specsources.33106a624df4.unit
func TestReferenceToAnUndeclaredSourceIsAWarning(t *testing.T) {
	root := fixtureRoot(t)
	writeFixture(t, root, "openspec/changes/hold/specs/holds/spec.md",
		sourceSpecV2(nil, []string{"<!-- source: jira PROJ-12 -->"}))
	parsed, err := parseScopeSpecs(root, verificationScope{changeID: "hold", sources: recordedSources("notion",
		"legacy")})
	if err != nil {
		t.Fatal(err)
	}
	var found *Diagnostic
	for index := range parsed.Diagnostics {
		if parsed.Diagnostics[index].Code == "SOURCE_UNKNOWN" {
			found = &parsed.Diagnostics[index]
		}
	}
	if found == nil || found.Severity != "warning" || found.Source.Line != 10 ||
		!strings.Contains(found.Message, "jira") || !strings.Contains(found.Message, "legacy, notion") ||
		found.detail != "source jira is not declared; declared sources: legacy, notion" ||
		len(codes(parsed.Diagnostics, "SOURCE_")) != 1 {
		t.Fatalf("finding = %#v, codes = %v", found, codes(parsed.Diagnostics, "SOURCE_"))
	}
	parsed, _ = parseScopeSpecs(root, changeScope("hold"))
	if found := codes(parsed.Diagnostics, "SOURCE_"); len(found) != 0 {
		t.Fatalf("a project without sources accepts every name: %v", found)
	}
}

// @verifies scn.specsources.97e54e62d47e.unit
func TestAttributeBehaviorWithoutRegisteringSources(t *testing.T) {
	root := fixtureRoot(t)
	writeFixture(t, root, "stele.config.json", `{"schemaVersion":1,"adapter":"openspec"}`+"\n")
	currentHolds(t, root, "### Requirement: Hold books\n<!-- id: req.holds.111111111111 -->\n"+
		"<!-- source: notion BOOK-001 -->\n<!-- source: refactor hold_days (schema/shop/hold-config.ts) -->\n"+
		"The system SHALL hold books.\n\n"+lineageScenario(lineageS1, "Hold", "the book is held"))
	result := verifySourceScope(t, root, verificationScope{currentSpecs: true})
	if found := codes(result.Diagnostics, "SOURCE_"); len(found) != 0 || !result.Passed {
		t.Fatalf("findings = %v", found)
	}
	requirement, _ := projectItem(t, mustProject(t, root, ProjectRequest{}), "req.holds.111111111111")
	if len(requirement.Sources) != 2 || requirement.Sources[0].SourceTitle != "" ||
		requirement.Sources[1].Reference != "hold_days (schema/shop/hold-config.ts)" {
		t.Fatalf("sources = %#v", requirement.Sources)
	}
	sourceConfigJSON(t, root, map[string]any{"notion": map[string]any{"title": "Product Notion"}}, "")
	result = verifySourceScope(t, root, verificationScope{currentSpecs: true})
	if found := codes(result.Diagnostics, "SOURCE_"); !reflect.DeepEqual(found, []string{"SOURCE_UNKNOWN"}) ||
		!result.Passed || !strings.Contains(result.Diagnostics[0].Message, "refactor") {
		t.Fatalf("findings = %v, %#v", found, result.Diagnostics)
	}
	requirement, _ = projectItem(t, mustProject(t, root, ProjectRequest{}), "req.holds.111111111111")
	if requirement.Sources[0].SourceTitle != "Product Notion" || requirement.Sources[1].SourceTitle != "" {
		t.Fatalf("sources = %#v", requirement.Sources)
	}
	if _, err := os.Stat(filepath.Join(root, sourceLockFile)); err == nil {
		t.Fatal("attribution needs no lock")
	}
}

// @verifies scn.specsources.f2e6c089417a.unit
func TestInvalidSourceConfigurationStopsTheCommand(t *testing.T) {
	for _, item := range []struct{ sources, source, field string }{
		{`{"none":{"adapter":"recorded"}}`, "none", "name"},
		{`{"legacy":{"adapter":"git","repository":"../legacy","revision":"main"}}`, "legacy", "revision"},
		{`{"tickets":{"adapter":"command","command":[]}}`, "tickets", "command"},
		{`{"notion":{"adapter":"recorded","token":"secret"}}`, "notion", "token"},
		{`{"notion":{"title":" "}}`, "notion", "title"},
		{`{"notion":{"title":"Notion","excerpt":false}}`, "notion", "excerpt"},
	} {
		root := fixtureRoot(t)
		writeFixture(t, root, "openspec/changes/hold/specs/holds/spec.md", sourceSpecV2(nil, nil))
		writeFixture(t, root, "stele.config.json", `{"schemaVersion":1,"sources":`+item.sources+"}\n")
		var stdout, stderr bytes.Buffer
		code := Run([]string{"verify", "--root", root, "--change", "hold"}, &stdout, &stderr)
		if code != 2 || stdout.Len() != 0 || !strings.Contains(stderr.String(), `source "`+item.source+`"`) ||
			!strings.Contains(stderr.String(), `field "`+item.field+`"`) {
			t.Errorf("%s: verify = %d, %q, %q", item.sources, code, stdout.String(), stderr.String())
		}
	}
}

func TestSourceRegistryRejectsEveryInvalidValue(t *testing.T) {
	git := `"adapter":"git","repository":"../legacy","revision":"` + sourceTestRevision + `"`
	mcp := `"adapter":"mcp","command":["stele-source-mcp"],"server":{"command":["npx","notion-mcp"]},` +
		`"tool":"fetch","arguments":{"id":"{locator}"},"result":{"text":"content","title":"/title"}`
	for _, item := range []struct{ sources, require, problem string }{
		{`[]`, "", "sources must be an object"},
		{`{"Legacy":{"adapter":"recorded"}}`, "", `field "name"`},
		{`{"a":[]}`, "", "must be an object"},
		{`{"a":{"adapter":"svn"}}`, "", `field "adapter"`},
		{`{"a":{"adapter":"recorded","excerpt":"no"}}`, "", `field "excerpt"`},
		{`{"a":{"adapter":"git"}}`, "", `field "repository"`},
		{`{"a":{"adapter":"git","repository":"svn://x"}}`, "", "https:, ssh:, or file:"},
		{`{"a":{"adapter":"git","repository":"/abs"}}`, "", "relative to the project root"},
		{`{"a":{` + git + `,"browse":"ftp://x"}}`, "", `field "browse"`},
		{`{"a":{"adapter":"command","command":["x"],"timeout":"soon"}}`, "", `field "timeout"`},
		{`{"a":{"adapter":"command","command":["x"],"timeout":"-1s"}}`, "", `field "timeout"`},
		{`{"a":{"adapter":"command","command":["x"],"options":[1]}}`, "", `field "options"`},
		{`{"a":{"adapter":"command","command":["x"],"options":{}}}`, "maybe", "requireSources"},
		{`{"a":{` + strings.Replace(mcp, `"server":{"command":["npx","notion-mcp"]}`,
			`"server":{"command":["npx"],"url":"https://x"}`, 1) + `}}`, "", "not both"},
		{`{"a":{` + strings.Replace(mcp, `"server":{"command":["npx","notion-mcp"]}`, `"server":{"url":"https://"}`,
			1) + `}}`, "", `field "server.url"`},
		{`{"a":{` + strings.Replace(mcp, `"server":{"command":["npx","notion-mcp"]}`, `"server":{"command":[]}`,
			1) + `}}`, "", `field "server.command"`},
		{`{"a":{` + strings.Replace(mcp, `"server":{"command":["npx","notion-mcp"]}`,
			`"server":{"command":["x"],"headers":{"A":"b"}}`, 1) + `}}`, "", `field "server.headers"`},
		{`{"a":{` + strings.Replace(mcp, `"server":{"command":["npx","notion-mcp"]}`,
			`"server":{"command":["x"],"env":["1BAD"]}`, 1) + `}}`, "", `field "server.env"`},
		{
			`{"a":{` + strings.Replace(mcp, `"server":{"command":["npx","notion-mcp"]}`, `"server":[]`, 1) + `}}`, "",
			`field "server"`,
		},
		{
			`{"a":{` + strings.Replace(mcp, `"arguments":{"id":"{locator}"}`, `"arguments":"x"`, 1) + `}}`, "",
			`field "arguments"`,
		},
		{`{"a":{` + strings.Replace(mcp, `"result":{"text":"content","title":"/title"}`, `"result":{"text":1}`, 1) +
			`}}`, "", `field "result"`},
		{
			`{"a":{` + strings.Replace(mcp, `"title":"/title"`, `"title":"/title","score":"/s"`, 1) + `}}`, "",
			`field "result.score"`,
		},
		{`{"a":{` + strings.Replace(mcp, `"title":"/title"`, `"title":" "`, 1) + `}}`, "", `field "result.title"`},
		{
			`{"a":{` + strings.Replace(mcp, `"title":"/title"`, `"title":"/t","url":"url"`, 1) + `}}`, "",
			`field "result.url"`,
		},
		{`{"a":{` + strings.Replace(mcp, `"command":["stele-source-mcp"],`, ``, 1) + `}}`, "", `field "command"`},
		{`{"a":{` + mcp + `,"options":{}}}`, "", `field "options"`},
	} {
		_, err := parseSourceRegistry(json.RawMessage(item.sources), item.require)
		if err == nil || !strings.Contains(err.Error(), item.problem) {
			t.Errorf("%s: err = %v, want %q", item.sources, err, item.problem)
		}
	}
	registry, err := parseSourceRegistry(json.RawMessage(`{"legacy":{`+git+
		`,"browse":"https://example.com/{path}","excerpt":false},"cmd":{"adapter":"command","command":["x"],`+
		`"timeout":"5s","options":{ "a" : 1 }},"rec":{"adapter":"recorded"}}`), requireSourcesWarn)
	if err != nil {
		t.Fatal(err)
	}
	if registry.sources["legacy"].Excerpt || registry.sources["cmd"].Timeout.String() != "5s" ||
		string(registry.sources["cmd"].Options) != `{"a":1}` || registry.require != requireSourcesWarn ||
		strings.Join(registry.names(), ",") != "cmd,legacy,rec" {
		t.Fatalf("registry = %#v", registry)
	}
	if registry, err := parseSourceRegistry(nil, ""); err != nil || registry.require != requireSourcesOff ||
		declaredSourceNames(registry) != "none" {
		t.Fatalf("empty registry = %#v, %v", registry, err)
	}
	if remote, _ := parseSourceRegistry(json.RawMessage(`{"r":{"adapter":"git","repository":"https://x/y.git",`+
		`"revision":"`+sourceTestRevision+`"}}`), ""); !remote.sources["r"].remote() {
		t.Fatal("a URL repository must be remote")
	}
}

// mcpConnectorConfigurations are the four connector configurations of the
// sources guide.
func mcpConnectorConfigurations(t *testing.T) map[string]any {
	t.Helper()
	content, err := os.ReadFile(filepath.Join("..", "..", "docs", "guide", "sources.md"))
	if err != nil {
		t.Fatal(err)
	}
	_, after, found := strings.Cut(string(content), "<!-- connector configurations -->\n```json\n")
	document, _, closed := strings.Cut(after, "```")
	if !found || !closed {
		t.Fatal("the sources guide has no connector configurations block")
	}
	var config struct {
		Sources map[string]any `json:"sources"`
	}
	if err := json.Unmarshal([]byte(document), &config); err != nil {
		t.Fatalf("connector configurations: %v", err)
	}
	if _, err := parseSourceRegistry(json.RawMessage(strings.TrimSpace(document[strings.Index(document,
		":")+1:strings.LastIndex(document, "}")])), ""); err != nil {
		t.Fatalf("the guide's configuration is invalid: %v", err)
	}
	return config.Sources
}

// @verifies scn.specsources.35028411cd23.unit
func TestDocumentedConnectorConfigurationsAreAccepted(t *testing.T) {
	sources := mcpConnectorConfigurations(t)
	for _, name := range []string{"notion", "linear", "jira", "slack"} {
		if source, ok := sources[name].(map[string]any); !ok || source["adapter"] != "mcp" {
			t.Fatalf("the guide has no mcp source %s: %#v", name, sources[name])
		}
	}
	root := fixtureRoot(t)
	sourceConfigJSON(t, root, sources, "")
	writeFixture(t, root, "openspec/changes/hold/proposal.md", sourceProposal("- Source: notion PRD notion:3f2a9c"))
	writeFixture(t, root, "openspec/changes/hold/specs/holds/spec.md", sourceSpecV2(nil, nil))
	var received map[string]any
	fakeSourceAdapter(t, func(request map[string]any) (languageExchange, error) {
		if request["operation"] == "describe" {
			return languageExchange{stdout: []byte(sourceStubDescription)}, nil
		}
		received = request
		return languageExchange{stdout: []byte(`{"protocolVersion":1,"adapter":{"name":"stele-source-stub",` +
			`"version":"0.1.0"},"results":[{"locator":"3f2a9c","title":"PRD","text":"Split."}]}`)}, nil
	})
	code, stdout, stderr := runSources(t, "", "resolve", "--root", root)
	if code != 0 {
		t.Fatalf("resolve = %d, %q, %q", code, stdout, stderr)
	}
	notion, isObject := sources["notion"].(map[string]any)
	options, hasOptions := received["options"].(map[string]any)
	if !isObject || !hasOptions {
		t.Fatalf("notion = %#v, request = %#v", sources["notion"], received)
	}
	for _, field := range []string{"server", "tool", "arguments", "result"} {
		want, _ := json.Marshal(notion[field])
		got, _ := json.Marshal(options[field])
		if string(want) != string(got) {
			t.Fatalf("option %s = %s, want %s", field, got, want)
		}
	}
	if len(options) != 4 {
		t.Fatalf("options = %#v", options)
	}
}

// @verifies scn.specsources.b52158c67080.unit
func TestConfigurationThatBreaksTheMCPContractIsRejected(t *testing.T) {
	base := map[string]any{
		"adapter": "mcp", "command": []string{"stele-source-mcp"}, "server": map[string]any{"url": "https://mcp.x"},
		"tool": "fetch", "arguments": map[string]any{"id": "{locator}"},
		"result": map[string]any{"text": "content", "title": "/title"},
	}
	for field, change := range map[string]func(map[string]any){
		`"tool"`: func(source map[string]any) { delete(source, "tool") },
		`"result.text"`: func(source map[string]any) {
			source["result"] = map[string]any{"text": "body", "title": "/t"}
		},
		`"server.url"`: func(source map[string]any) { source["server"] = map[string]any{"url": "http://mcp.x"} },
	} {
		source := map[string]any{}
		maps.Copy(source, base)
		change(source)
		root := fixtureRoot(t)
		writeFixture(t, root, "openspec/changes/hold/specs/holds/spec.md", sourceSpecV2(nil, nil))
		sourceConfigJSON(t, root, map[string]any{"notion": source}, "")
		var stdout, stderr bytes.Buffer
		code := Run([]string{"verify", "--root", root, "--change", "hold"}, &stdout, &stderr)
		if code != 2 || stdout.Len() != 0 || !strings.Contains(stderr.String(), `source "notion"`) ||
			!strings.Contains(stderr.String(), "field "+field) {
			t.Errorf("%s: verify = %d, %q", field, code, stderr.String())
		}
	}
}
