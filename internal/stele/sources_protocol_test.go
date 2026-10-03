package stele

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
)

// commandSourceProject writes a project with a command source served by
// command and a change that references locators of it.
func commandSourceProject(t *testing.T, command []string, locators ...string) string {
	t.Helper()
	root := fixtureRoot(t)
	sourceConfigJSON(t, root, map[string]any{"docs": map[string]any{
		"adapter": "command", "command": command, "timeout": "20s", "options": map[string]any{"workspace": "acme"},
	}}, "")
	lines := make([]string, 0, len(locators))
	for _, locator := range locators {
		lines = append(lines, "- Source: docs "+locator+" docs:"+locator)
	}
	writeFixture(t, root, "openspec/changes/hold/proposal.md", sourceProposal(lines...))
	writeFixture(t, root, "openspec/changes/hold/specs/holds/spec.md", sourceSpecV2(nil, nil))
	return root
}

// @verifies scn.specsources.2e0afaa6486e.unit
func TestReferencesResolveThroughAnAdapter(t *testing.T) {
	long := strings.Repeat("é", 5000) + "end"
	command, log := useSourceStub(t, "replay", map[string]string{"zeta": long, "alpha": "Hold books for a week."})
	root := commandSourceProject(t, command, "zeta", "alpha")
	fixedSourceClock(t, "2026-10-01T09:00:00Z")
	code, stdout, stderr := runSources(t, "", "resolve", "--root", root)
	if code != 0 {
		t.Fatalf("resolve = %d, %q, %q", code, stdout, stderr)
	}
	requests := stubRequests(t, log)
	if len(requests) != 2 || requests[0]["operation"] != "describe" {
		t.Fatalf("requests = %#v", requests)
	}
	resolve, _ := json.Marshal(requests[1])
	if string(resolve) != `{"locators":["alpha","zeta"],"operation":"resolve","options":{"workspace":"acme"},`+
		`"protocolVersion":1,"source":"docs"}` {
		t.Fatalf("resolve request = %s", resolve)
	}
	lock := readLock(t, root)
	short := lockEntry(t, lock, "docs", "alpha")
	if short.Adapter != (SourceAdapterIdentity{Name: "stele-source-stub", Version: "0.1.0"}) ||
		short.Title != "Page alpha" || short.URL != "https://docs.example.com/alpha" || short.Version != "v-alpha" ||
		short.Digest != sourceDigest("Hold books for a week.") || short.Excerpt.Text != "Hold books for a week." ||
		short.Excerpt.Truncated || short.ResolvedAt != "2026-10-01T09:00:00Z" {
		t.Fatalf("short entry = %#v", short)
	}
	cut := lockEntry(t, lock, "docs", "zeta")
	if cut.Digest != sourceDigest(long) || !cut.Excerpt.Truncated || len(cut.Excerpt.Text) != 4096 ||
		cut.Excerpt.Text != long[:4096] {
		t.Fatalf("long entry excerpt = %d bytes, truncated %v", len(cut.Excerpt.Text), cut.Excerpt.Truncated)
	}
	odd := sourceExcerpt("a" + strings.Repeat("é", 2100))
	if len(odd.Text) != 4095 || !odd.Truncated {
		t.Fatalf("an excerpt must end at a character boundary: %d", len(odd.Text))
	}
}

// fakeResolve makes the adapter describe itself and answer resolve requests
// with response.
func fakeResolve(t *testing.T, response string) {
	t.Helper()
	fakeSourceAdapter(t, func(request map[string]any) (languageExchange, error) {
		if request["operation"] == "describe" {
			return languageExchange{stdout: []byte(sourceStubDescription)}, nil
		}
		return languageExchange{stdout: []byte(response)}, nil
	})
}

// @verifies scn.specsources.cfdb810006bb.unit
func TestResponsesThatBreakTheProtocolAreRejected(t *testing.T) {
	adapter := `"adapter":{"name":"stele-source-stub","version":"0.1.0"}`
	for _, item := range []struct{ response, field string }{
		{`{"protocolVersion":1,` + adapter + `,"results":[{"locator":"beta","title":"B","text":"b"},` +
			`{"locator":"alpha","title":"A","text":"a"}]}`, "results[0].locator"},
		{`{"protocolVersion":1,` + adapter + `,"results":[{"locator":"alpha","title":"A","text":"a","score":1},` +
			`{"locator":"beta","title":"B","text":"b"}]}`, "score"},
		{
			`{"protocolVersion":1,` + adapter + `,"results":[{"locator":"alpha","title":"A","text":"a"}]}`,
			"one result per requested locator",
		},
		{`{"protocolVersion":1,` + adapter + `,"results":[{"locator":"alpha","title":"A","text":"` + "\xff" + `"},` +
			`{"locator":"beta","title":"B","text":"b"}]}`, "results[0].text"},
	} {
		root := commandSourceProject(t, []string{"stub"}, "alpha", "beta")
		fakeResolve(t, item.response)
		code, stdout, _ := runSources(t, "", "resolve", "--root", root, "--json")
		result := sourceResultJSON(t, stdout)
		if code != 1 || len(result.Unresolved) != 1 || !strings.Contains(result.Unresolved[0].Problem, item.field) {
			t.Errorf("%s: resolve = %d, %#v", item.field, code, result.Unresolved)
		}
		if fileExists(root + "/" + sourceLockFile) {
			t.Errorf("%s: a lock was written", item.field)
		}
	}
}

// @verifies scn.specsources.6e0aecf15353.unit
func TestErrorsOfSingleLocatorsAreReported(t *testing.T) {
	command, _ := useSourceStub(t, "replay", map[string]string{"alpha": "a"})
	root := commandSourceProject(t, command, "alpha", "gone")
	sourceConfigJSON(t, root, map[string]any{
		"docs": map[string]any{"adapter": "command", "command": command},
		"slow": map[string]any{"adapter": "command", "command": []string{"slow"}, "timeout": "1s"},
	}, "")
	writeFixture(t, root, "openspec/changes/hold/proposal.md", sourceProposal("- Source: docs alpha docs:alpha",
		"- Source: docs gone docs:gone", "- Source: slow page slow:page"))
	original := runSourceAdapter
	t.Cleanup(func() { runSourceAdapter = original })
	runSourceAdapter = func(directory string, command []string, input []byte, timeout time.Duration) (languageExchange,
		error,
	) {
		if command[0] == "slow" {
			return languageExchange{timedOut: true}, nil
		}
		return original(directory, command, input, timeout)
	}
	code, stdout, _ := runSources(t, "", "resolve", "--root", root, "--json")
	result := sourceResultJSON(t, stdout)
	if code != 1 || len(result.Added) != 1 || result.Added[0].Locator != "alpha" || len(result.Unresolved) != 2 {
		t.Fatalf("resolve = %d, %#v", code, result)
	}
	if !strings.Contains(result.Unresolved[0].Problem, "not-found: no page gone") ||
		!strings.Contains(result.Unresolved[1].Problem, "did not answer within 1s and was stopped") {
		t.Fatalf("problems = %#v", result.Unresolved)
	}
	if _, found := readLock(t, root).entry("docs\x00gone"); found {
		t.Fatal("a failed locator was written")
	}
}

func TestSourceDescriptionsAreValidatedStrictly(t *testing.T) {
	description := func(name, version, versions, extra string) string {
		return `{"protocolVersion":1,"adapter":{"name":"` + name + `","version":"` + version + `"},` +
			`"protocolVersions":` + versions + extra + `}`
	}
	for _, item := range []struct{ response, problem string }{
		{`not json`, "describe response is invalid"},
		{
			strings.Replace(description("a", "1", "[1]", ""), `"protocolVersion":1`, `"protocolVersion":2`, 1),
			"protocolVersion must be 1",
		},
		{description("A", "1", "[1]", ""), "adapter.name"},
		{description("a", "1 2", "[1]", ""), "adapter.version"},
		{description("a", "1", "[2]", ""), "does not support"},
		{description("a", "1", "[1]", `,"locator":{}`), "locator.description"},
	} {
		_, err := validateSourceDescription([]byte(item.response))
		if err == nil || !strings.Contains(err.Error(), item.problem) {
			t.Errorf("%s: err = %v, want %q", item.response, err, item.problem)
		}
	}
	if description, err := validateSourceDescription([]byte(sourceStubDescription)); err != nil ||
		description.Locator.Example != "3f2a9c" {
		t.Fatalf("description = %#v, %v", description, err)
	}
}

func TestSourceResolutionsAreValidatedStrictly(t *testing.T) {
	adapter := SourceAdapterIdentity{Name: "stub", Version: "1"}
	request := SourceResolveRequest{ProtocolVersion: 1, Locators: []string{"a"}}
	ok := `"adapter":{"name":"stub","version":"1"}`
	result := func(fields string) string {
		return `{"protocolVersion":1,` + ok + `,"results":[{"locator":"a",` + fields + `}]}`
	}
	for _, item := range []struct{ response, problem string }{
		{`[]`, "resolve response is invalid"},
		{`{"protocolVersion":2,` + ok + `,"results":[]}`, "protocolVersion must be 1"},
		{`{"protocolVersion":1,"adapter":{"name":"x","version":"1"},"results":[]}`, "adapter must be stub 1"},
		{`{"protocolVersion":1,` + ok + `}`, "one result per"},
		{result(`"error":{"code":"not-found","message":"m"},"title":"t"`), "both an error and content"},
		{result(`"error":{"code":"gone","message":"m"}`), "error needs"},
		{result(`"text":"x"`), "title"},
		{result(`"title":"a\nb","text":"x"`), "title"},
		{result(`"title":"t"`), "text"},
		{result(`"title":"t","text":"x","url":"ftp://x"`), "url"},
		{result(`"title":"t","text":"x","version":""`), "version"},
		{result(`"title":"t","text":"` + strings.Repeat("x", sourceTextBytes+1) + `"`), "at most 1 MiB"},
	} {
		_, err := validateSourceResolution([]byte(item.response), request, adapter)
		if err == nil || !strings.Contains(err.Error(), item.problem) {
			t.Errorf("%.80s: err = %v, want %q", item.response, err, item.problem)
		}
	}
	results, err := validateSourceResolution([]byte(result(`"title":"t","text":"x","url":"https://x","version":"7"`)),
		request, adapter)
	if err != nil || results[0].URL != "https://x" || results[0].Version != "7" || *results[0].Text != "x" {
		t.Fatalf("results = %#v, %v", results, err)
	}
}

func TestAdapterFailuresStopTheResolution(t *testing.T) {
	for name, answer := range map[string]func(map[string]any) (languageExchange, error){
		"start": func(map[string]any) (languageExchange, error) {
			return languageExchange{}, errors.New("no such program")
		},
		"exit": func(map[string]any) (languageExchange, error) {
			return languageExchange{exitCode: 3, stderr: []byte(strings.Repeat("e", 3000))}, nil
		},
		"describe": func(map[string]any) (languageExchange, error) {
			return languageExchange{stdout: []byte(`{}`)}, nil
		},
		"resolve-exit": func(request map[string]any) (languageExchange, error) {
			if request["operation"] == "describe" {
				return languageExchange{stdout: []byte(sourceStubDescription)}, nil
			}
			return languageExchange{exitCode: 1}, nil
		},
	} {
		root := commandSourceProject(t, []string{"stub"}, "alpha")
		fakeSourceAdapter(t, answer)
		code, stdout, _ := runSources(t, "", "resolve", "--root", root, "--json")
		if result := sourceResultJSON(t, stdout); code != 1 || len(result.Unresolved) != 1 ||
			result.Unresolved[0].Locator != "" {
			t.Errorf("%s: resolve = %d, %#v", name, code, result)
		}
	}
	if limitText("aé", 2) != "a" || limitText("ab", 5) != "ab" {
		t.Fatal("limitText must cut at a character boundary")
	}
}
