package poise

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func put(t *testing.T, root, name, body string) {
	t.Helper()
	file := filepath.Join(root, name)
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

const ruleText = "List entries in ascending order."

func project(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	put(t, root, ".poise/config.json", `{"format":1,"repo":"demo","adapters":{
 "playwright":{"project":"test","command":["test"],"inputs":["run.js"],"coverage":{"roots":["src"]}}}}`)
	put(t, root, "run.js", "throw Error('must never run')")
	put(t, root, "src/list.js", "export function order() {}")
	put(t, root, "rules.md", "# Order\r\n\r\n"+ruleText+" <!--p:order-->\r\n")
	put(t, root, ".poise/links/rules.json", `{
 "documents":[{"id":"guide","path":"rules.md"}],
 "rules":[{"id":"order","name":"Order","anchor":{"inline":true,"paragraph":"`+hash([]byte(ruleText))+`"}}],
 "symbols":[{"id":"sort","path":"src/list.js","export":"order"}],
 "implements":[{"symbol":"sort","rule":"order"}],
 "checks":[{"id":"unit","rule":"order","required":true,"test":{"name":"sorted","runner":"node","path":"run.js"}}]}`)
	put(t, root, ".poise/journeys/sort.json", `{"id":"browse","name":"Browse entries",
 "steps":[{"id":"view","action":"Open the list","rules":["order"],"outcomes":[
 {"id":"first","rules":["order"],"name":"First item","occurrences":2,"fingerprint":"`+hash([]byte("expect"))+`"}]}],
 "test":{"runner":"playwright","name":"browse","path":"run.js"}}`)
	put(t, root, ".poise/screens/list.json", `{"id":"list","name":"List","visits":[
 {"step":"view","platform":"web"},{"step":"view","platform":"ios"}]}`)
	return root
}

func inspectOK(t *testing.T, root string) Graph {
	t.Helper()
	g, err := Inspect(root)
	if err != nil {
		t.Fatal(err)
	}
	return g
}

func sample(g Graph) Evidence {
	ok := true
	return Evidence{Snapshots: g.Snapshots, Runs: []Execution{
		{Key: "demo/unit", Passed: &ok},
		{Key: "demo/browse", Passed: &ok, Outcomes: []Observation{{ID: "first", Status: "passed", Observed: 2}}},
	}}
}

func TestReplay(t *testing.T) {
	g := inspectOK(t, project(t))
	if len(g.Edges) != 6 || len(g.Screens[0].Visits) != 2 || g.Locations["demo/order"].Line != 3 {
		t.Fatal(g)
	}
	no := false
	for _, tc := range []struct {
		name   string
		edit   func(*Evidence)
		reason string
		counts [3]int
	}{
		{"all passed", func(e *Evidence) { slices.Reverse(e.Runs) }, "", [3]int{1, 1, 1}},
		{"check only", func(e *Evidence) { e.Runs[0].Passed = &no }, "failed", [3]int{0, 1, 1}},
		{"journey only", func(e *Evidence) { e.Runs[1].Passed = &no }, "failed", [3]int{1, 0, 1}},
		{"outcome only", func(e *Evidence) { e.Runs[1].Outcomes[0].Status = "failed" }, "failed", [3]int{1, 1, 0}},
		{"too few", func(e *Evidence) { e.Runs[1].Outcomes[0].Observed = 1 }, "incomplete", [3]int{1, 1, 0}},
		{"too many", func(e *Evidence) { e.Runs[1].Outcomes[0].Observed = 3 }, "incomplete", [3]int{1, 1, 0}},
		{"ambiguous", func(e *Evidence) { e.Runs[1].Outcomes[0].Status = "review" }, "review", [3]int{1, 1, 0}},
		{"no observation", func(e *Evidence) { e.Runs[1].Outcomes = nil }, "missing", [3]int{1, 1, 0}},
		{"no execution", func(e *Evidence) { e.Runs = e.Runs[:1] }, "missing", [3]int{1, 0, 0}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := sample(g)
			tc.edit(&e)
			r, err := Replay(g, e)
			if err != nil || r.Passed != (tc.reason == "") {
				t.Fatal(r, err)
			}
			if !r.Passed && r.Diagnostics[0].Reason != tc.reason {
				t.Fatal(r)
			}
			s := r.Summary
			if [3]int{s.Checks.Passed, s.Journeys.Passed, s.Outcomes.Passed} != tc.counts {
				t.Fatal(r)
			}
		})
	}
}

func TestAssertionComparison(t *testing.T) {
	g := inspectOK(t, project(t))
	e := sample(g)
	zero, one := 0.0, 1.0
	o := &e.Runs[1].Outcomes[0]
	o.Comparison = &AssertionComparison{Expected: &zero, Actual: &one, Operator: "within", Tolerance: &zero}
	if _, err := Replay(g, e); err == nil {
		t.Fatal("a passing event must not carry a failure comparison")
	}
	o.Status = "failed"
	if r, err := Replay(g, e); err != nil || r.Passed || r.Diagnostics[0].Reason != "failed" {
		t.Fatalf("unexpected verdict %v %v", r, err)
	}
	o.Comparison.Tolerance = nil
	if _, err := Replay(g, e); err == nil {
		t.Fatal("missing tolerance accepted")
	}
	o.Comparison.Operator = "lt"
	if !o.validComparison() {
		t.Fatal("rejected numeric zero")
	}
	o.Comparison.Expected = nil
	if _, err := Replay(g, e); err == nil {
		t.Fatal("missing operand treated as zero")
	}
}

func TestMalformedEvidence(t *testing.T) {
	g := inspectOK(t, project(t))
	for i, edit := range []func(*Evidence){
		func(e *Evidence) { e.Decisions = json.RawMessage("[]") },
		func(e *Evidence) { e.Runs = append(e.Runs, e.Runs[0]) },
		func(e *Evidence) { e.Runs[0].Key = "unknown" },
		func(e *Evidence) { e.Runs[0].Outcomes = e.Runs[1].Outcomes },
		func(e *Evidence) { j := &e.Runs[1]; j.Outcomes = append(j.Outcomes, j.Outcomes[0]) },
		func(e *Evidence) { e.Runs[1].Outcomes[0].ID = "unknown" },
		func(e *Evidence) { e.Runs[1].Outcomes[0].Status = "unknown" },
	} {
		e := sample(g)
		edit(&e)
		if r, err := Replay(g, e); err == nil || r.Passed {
			t.Errorf("accepted malformed case %d", i)
		}
	}
}

func TestCheckoutFreshness(t *testing.T) {
	root := project(t)
	g := inspectOK(t, root)
	e := sample(g)
	put(t, root, "src/dist/unrelated.js", "generated")
	if !reflect.DeepEqual(g, inspectOK(t, root)) {
		t.Fatal("generated file changed the graph")
	}
	put(t, root, "src/extra.js", "watched source")
	updated := inspectOK(t, root)
	r, err := Replay(updated, e)
	if err != nil || r.Passed || r.Diagnostics[0].Kind != "snapshot" {
		t.Fatal(r, err)
	}
	put(t, root, "rules.md", "~~~\nIgnore <!--p:order-->\n~~~\n# Order\nDescending. <!--p:order-->")
	changed := inspectOK(t, root)
	r, err = Replay(changed, sample(changed))
	if err != nil || r.Passed || r.Diagnostics[0].Kind != "rule" || r.Summary.Outcomes.Passed != 1 {
		t.Fatal(r, err)
	}
}

func TestInvalidGraph(t *testing.T) {
	for _, tc := range []struct{ path, body, want string }{
		{"rules.md", "Wrong <!--p:other-->", "missing marker"},
		{"rules.md", "A <!--p:order-->\n\nB <!--p:order-->", "duplicate marker"},
		{"rules.md", "A <!--p:order--> text", "invalid marker"},
		{".poise/config.json", `{"format":1,"repo":"demo","imports":{"x":{}}}`, "without imports"},
		{".poise/links/extra.json", `{"documents":[{"id":"order","path":"extra.md"}]}`, "duplicate ID"},
		{".poise/links/extra.json", `{"documents":[{"id":"escape","path":"../other.md"}]}`, "invalid project path"},
		{".poise/screens/list.json", `{"id":"list","parent":"list"}`, "cycle"},
		{".poise/screens/list.json", `{"id":"list","visits":[{"step":"other","platform":"ios"}]}`, "screen visit"},
		{".poise/screens/list.json", `{"id":"list","design":"http://example.org"}`, "invalid design"},
	} {
		root := project(t)
		put(t, root, "extra.md", "More text.")
		put(t, root, tc.path, tc.body)
		if _, err := Inspect(root); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: %v", tc.path, err)
		}
	}
}

func TestJourneyEvidenceOnly(t *testing.T) {
	root := project(t)
	file := ".poise/links/rules.json"
	raw, err := os.ReadFile(filepath.Join(root, file))
	if err != nil {
		t.Fatal(err)
	}
	var group links
	if err = json.Unmarshal(raw, &group); err != nil {
		t.Fatal(err)
	}
	group.Checks = nil
	raw, err = json.Marshal(group)
	if err != nil {
		t.Fatal(err)
	}
	put(t, root, file, string(raw))
	g := inspectOK(t, root)
	e := sample(g)
	e.Runs = e.Runs[1:]
	if r, err := Replay(g, e); err != nil || !r.Passed {
		t.Fatal(r, err)
	}
	put(t, root, ".poise/journeys/sort.json", `{"id":"browse","name":"Browse",
 "steps":[{"id":"view","action":"See list","rules":["order"]}],
 "test":{"runner":"playwright","name":"browse","path":"run.js"}}`)
	if _, err = Inspect(root); err == nil || !strings.Contains(err.Error(), "mapped outcome") {
		t.Fatal(err)
	}
}

func TestLinkFilesAndCoverageRejectSymlinks(t *testing.T) {
	for _, path := range []string{"src/shortcut", ".poise/links/shortcut.json"} {
		root := project(t)
		if err := os.Symlink(filepath.Join(root, "rules.md"), filepath.Join(root, path)); err != nil {
			t.Fatal(err)
		}
		if _, err := Inspect(root); err == nil {
			t.Fatal("followed symlink", path)
		}
	}
}

func TestLastEvidence(t *testing.T) {
	root := project(t)
	g := inspectOK(t, root)
	data, err := json.Marshal(sample(g))
	if err != nil {
		t.Fatal(err)
	}
	const file = ".poise/.local/last-check.json"
	put(t, root, file, string(data))
	e, err := LastEvidence(root)
	if err != nil {
		t.Fatal(err)
	}
	if r, err := Replay(inspectOK(t, root), e); err != nil || !r.Passed {
		t.Fatal(r, err)
	}
	other := project(t)
	if err := os.Symlink(filepath.Join(root, ".poise/.local"), filepath.Join(other, ".poise/.local")); err != nil {
		t.Fatal(err)
	}
	if _, err := LastEvidence(other); err == nil {
		t.Fatal("read through symlink")
	}
}

func TestAdapterObservation(t *testing.T) {
	root := project(t)
	put(t, root, ".poise/config.json", `{"format":1,"repo":"demo","adapters":{
 "device":{"version":1,"module":".poise/adapters/device.mjs"}}}`)
	put(t, root, ".poise/adapters/device.mjs", "throw Error('must never run')")
	put(t, root, "ListTests.swift", "func browse() {}")
	const name = ".poise/journeys/sort.json"
	const journey = `{"id":"browse","name":"Browse entries",
 "steps":[{"id":"view","action":"Open the list","rules":["order"],"outcomes":[
 {"id":"first","rules":["order"],"name":"First item","occurrences":2,"observation":"sorted"}]}],
 "test":{"runner":"device","name":"browse","path":"ListTests.swift"}}`
	put(t, root, name, journey)
	g := inspectOK(t, root)
	if r, err := Replay(g, sample(g)); err != nil || !r.Passed {
		t.Fatal(r, err)
	}
	for _, test := range []string{
		strings.Replace(journey, "device", "missing", 1),
		strings.Replace(journey, "device", "playwright", 1),
		strings.Replace(journey, "sorted", " ", 1),
		strings.Replace(journey, `"occurrences"`, `"sourceCount":2,"occurrences"`, 1),
	} {
		put(t, root, name, test)
		if _, err := Inspect(root); err == nil {
			t.Fatal("accepted invalid adapter outcome")
		}
	}
}

func TestDuplicateSelection(t *testing.T) {
	root := project(t)
	put(t, root, "rules.md", "A😀B")
	sum := hash([]byte("A😀B"))
	put(t, root, ".poise/links/rules.json", `{
 "documents":[{"id":"guide","path":"rules.md"}],
 "rules":[{"id":"order","document":"guide","anchor":{"paragraph":"`+sum+`"}},
 {"id":"next","document":"guide","anchor":{"paragraph":"`+sum+`","range":[0,3]}}],
 "symbols":[{"id":"sort","path":"src/list.js","export":"order"}],
 "implements":[{"symbol":"sort","rule":"order"}],
 "checks":[{"id":"unit","rule":"order","required":true,"test":{"name":"sorted","runner":"node","path":"run.js"}}]}`)
	if _, err := Inspect(root); err == nil || !strings.Contains(err.Error(), "duplicate passage") {
		t.Fatal(err)
	}
}
