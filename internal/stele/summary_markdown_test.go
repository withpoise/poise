package stele

import (
	"fmt"
	"strings"
	"testing"
)

// syntheticScope is a failed change with capabilities of one requirement
// each, with scenarios per capability, and attention entries.
func syntheticScope(name string, capabilities, scenarios, attention int) summaryScope {
	scope := summaryScope{
		name: name, kind: "change", label: "change " + name, delta: true,
		verdict: " — test execution (1 failed test)",
		status:  []string{"Linkage **pass**", "Tests **failed**", "Human review **not reviewed**"},
	}
	for index := range attention {
		scope.attention = append(scope.attention, summaryEntry{
			text:  fmt.Sprintf("✗ `CODE_%03d` ×2 — meaning", index),
			items: []string{"`scn.a.aaaaaaaaaaaa.unit` title", "`scn.a.bbbbbbbbbbbb.unit` title"},
		})
	}
	for capability := range capabilities {
		item := summaryCapability{
			name: fmt.Sprintf("capability-%03d", capability),
			line: fmt.Sprintf("+1 ~0 −0 requirements · +%d ~0 −0 scenarios", scenarios),
			rows: []summaryRow{{mark: "+", requirement: true, title: "Requirement", id: "req.a.aaaaaaaaaaaa"}},
		}
		for scenario := range scenarios {
			item.rows = append(item.rows, summaryRow{
				mark: "+", title: fmt.Sprintf("Scenario %d of %d", scenario, capability),
				id: fmt.Sprintf("scn.a.%012d", scenario), plan: "approved", evidence: "unit passed · e2e stale",
			})
		}
		scope.capabilities = append(scope.capabilities, item)
	}
	return scope
}

// @verifies scn.prsummary.1f214289c70a.unit
func TestSummaryCollapsesTheRowsOfASmallChange(t *testing.T) {
	scope := syntheticScope("small", 2, 3, 1)
	scope.capabilities[1].rows[2].mark = deltaRemoved
	scope.ui = []string{"`ui.a.aaaaaaaaaaaa` flow · mapping approved · passed · 2 passed"}
	document := summaryDocument{
		table: []summaryScope{scope}, sections: []summaryScope{scope},
		revision: "0123456789abcdef0123", dirty: true,
	}
	summary := boundedSummary(document, summaryByteLimit)
	assertGolden(t, "small-change.md", summary)
	if strings.Count(summary, "<details><summary><b>capability-") != 2 || strings.Contains(summary, "not shown") {
		t.Fatalf("small change:\n%s", summary)
	}
}

// @verifies scn.prsummary.ba17098ae383.unit
func TestSummaryTruncatesALargeChangeDeterministically(t *testing.T) {
	document := summaryDocument{table: []summaryScope{syntheticScope("big", 20, 100, 3)}}
	document.sections = document.table
	first, second := boundedSummary(document, summaryByteLimit), boundedSummary(document, summaryByteLimit)
	if first != second || len(first) > summaryByteLimit || len(first) < summaryByteLimit-1000 {
		t.Fatalf("summaries of %d and %d bytes differ or miss the bound", len(first), len(second))
	}
	shown := strings.Count(first, "| `+` | ↳ ")
	requirements := strings.Count(first, "| `+` | **Requirement:**")
	notShown := fmt.Sprintf("… %d requirements and %d scenarios not shown; run `stele check --change big` to see them.",
		20-requirements, 2000-shown)
	assertOrdered(t, first, "### Stele · change `big` · FAILED\n\n**FAILED** — test execution (1 failed test)\n",
		"Linkage **pass** · Tests **failed**", "`CODE_000` ×2", "`CODE_002` ×2", "capability-019", notShown)
	if strings.Count(first, "<details>") != strings.Count(first, "</details>") ||
		strings.Count(first, "+1 ~0 −0 requirements · +100 ~0 −0 scenarios") != 20 {
		t.Fatalf("an open details block or a missing capability line:\n%s", first)
	}
}

func TestSummaryTruncatesAttentionCapabilitiesAndScopes(t *testing.T) {
	attention := summaryDocument{table: []summaryScope{syntheticScope("noisy", 1, 1, 2000)}}
	attention.sections = attention.table
	summary := boundedSummary(attention, summaryByteLimit)
	if len(summary) > summaryByteLimit || strings.Contains(summary, "| `+` |") ||
		!strings.Contains(summary, "more attention items not shown; run `stele check --change noisy` to see them") {
		t.Fatalf("attention truncation of %d bytes:\n%s", len(summary), summary[len(summary)-600:])
	}
	capabilities := summaryDocument{table: []summaryScope{syntheticScope("wide", 3000, 0, 0)}}
	capabilities.sections = capabilities.table
	summary = boundedSummary(capabilities, summaryByteLimit)
	if len(summary) > summaryByteLimit || !strings.Contains(summary, "more capability lines not shown.") ||
		!strings.Contains(summary, "requirements and 0 scenarios not shown") {
		t.Fatalf("capability truncation of %d bytes", len(summary))
	}
	scopes := make([]summaryScope, 0, 300)
	for index := range 300 {
		scope := syntheticScope(fmt.Sprintf("change-%03d", index), 2, 5, 1)
		scope.passed = index%2 == 0
		scopes = append(scopes, scope)
	}
	scopes = append(scopes, summaryScope{
		name: "specs", kind: "specs", label: "current specifications",
		passed: true, capabilities: []summaryCapability{{name: "demo", line: "1 requirement"}},
	})
	all := summaryDocument{all: true, table: scopes, sections: scopes, checks: []string{"annotations (1 file)"}}
	summary = boundedSummary(all, summaryByteLimit)
	if len(summary) > summaryByteLimit ||
		!strings.Contains(summary, "more scopes not shown; run `stele check --all`") ||
		!strings.Contains(summary, "**FAILED** 150 of 301 scopes failed · check: annotations (1 file)") {
		t.Fatalf("scope truncation of %d bytes", len(summary))
	}
	tiny := boundedSummary(all, 10)
	if tiny != renderSummary(all, summaryLimits{rows: 0, attention: 0, capabilities: 0, scopes: 0}) {
		t.Fatal("a summary that cannot fit is not reduced to its verdict lines")
	}
}

func TestSummaryRendersEveryScopeAndVerdictLines(t *testing.T) {
	change := syntheticScope("example", 1, 1, 0)
	change.passed, change.verdict = true, ""
	specs := summaryScope{
		name: "specs", kind: "specs", label: "current specifications", passed: true,
		capabilities: []summaryCapability{{name: "demo", line: "1 requirement · 1 scenario · 1 passed"}},
	}
	document := summaryDocument{
		all: true, table: []summaryScope{specs, change}, sections: []summaryScope{change, specs},
	}
	summary := renderSummary(document, unlimitedSummary())
	assertOrdered(t, summary, "| Stele scope | Verdict |\n|---|---|\n| current specifications | **PASSED** |\n",
		"| change `example` | **PASSED** |\n\n**PASSED** all 2 scopes passed\n",
		"\n#### change `example` · PASSED\n\n**PASSED**\n",
		"\n<details><summary>current specifications · PASSED</summary>\n\n**PASSED**\n",
		"- **demo** · 1 requirement · 1 scenario · 1 passed\n\n</details>\n\n<sub>stele ")
	verdicts := renderSummary(document, verdictOnlyLimits())
	if verdicts != "| Stele scope | Verdict |\n|---|---|\n| current specifications | **PASSED** |\n"+
		"| change `example` | **PASSED** |\n\n**PASSED** all 2 scopes passed\n" {
		t.Fatalf("verdict lines of --all = %q", verdicts)
	}
	single := summaryDocument{
		table: []summaryScope{change}, sections: []summaryScope{change},
		checks: []string{"verification-ids (1 heading)"},
	}
	if verdicts := renderSummary(single, verdictOnlyLimits()); verdicts !=
		"### Stele · change `example` · FAILED\n\n**FAILED** — verification-ids (1 heading)\n" {
		t.Fatalf("verdict lines = %q", verdicts)
	}
	if line := verdictLine(false, []string{"annotations"}, " — linkage"); line != "**FAILED** — annotations, linkage" {
		t.Fatalf("verdict line = %q", line)
	}
}

// @verifies scn.prsummary.fcd4c194c0e0.unit
func TestSummaryEscapesTitlesTakenFromSpecifications(t *testing.T) {
	title := "Notify @team <b>now</b> | [docs](https://example.com)"
	escaped := summaryText(title)
	if escaped != "Notify @&#8203;team &lt;b&gt;now&lt;/b&gt; \\| \\[docs\\](https&#58;//example.com)" {
		t.Fatalf("escaped = %q", escaped)
	}
	row := summaryTableRow(summaryRow{
		mark: "+", title: title, id: "scn.a.aaaaaaaaaaaa", plan: "approved",
		evidence: "unit passed",
	})
	if cells := strings.Count(strings.ReplaceAll(row, "\\|", ""), "|"); cells != 5 {
		t.Fatalf("the row has %d separators: %q", cells, row)
	}
	for value, want := range map[string]string{
		"see www.example.com and WWW.x & y":        "see www&#46;example.com and WWW&#46;x &amp; y",
		"a\nb\r\nc\x07d #1 *x* _y_ `z` ~w~ $m$ \\": "a b c d #&#8203;1 \\*x\\* \\_y\\_ \\`z\\` \\~w\\~ \\$m\\$ \\\\",
	} {
		if got := summaryText(value); got != want {
			t.Fatalf("summaryText(%q) = %q, want %q", value, got, want)
		}
	}
	for value, want := range map[string]string{
		"": "", "path/a.ts:3": "`path/a.ts:3`", "a`b": "a\\`b", "a|b": "a\\|b",
	} {
		if got := summaryCode(value); got != want {
			t.Fatalf("summaryCode(%q) = %q, want %q", value, got, want)
		}
	}
	notice := (&summaryBase{ref: "x`@team <b>", reason: "it names no commit in this clone"}).notice()
	if !strings.HasPrefix(notice, "> Stele could not determine the changes of this pull request from "+
		"x\\`@&#8203;team &lt;b&gt;: ") {
		t.Fatalf("an escaped base reference = %q", notice)
	}
	if summaryHTML("<a@b:c&>") != "&lt;a@&#8203;b&#58;c&amp;&gt;" || summaryCodeOrEmpty("") != "" {
		t.Fatal("HTML escaping")
	}
}

func TestSummaryDocumentOrdersChangesBeforeTheCurrentSpecifications(t *testing.T) {
	sink := &summarySink{all: true, scopes: []summaryScope{
		{name: "specs", kind: "specs"},
		{name: "a", kind: "change"},
		{name: "b", kind: "change", revision: "0123456789abcdef", dirty: true},
		{name: "c", kind: "change", revision: "x"},
	}}
	document := sink.document()
	names := make([]string, 0)
	for _, scope := range document.sections {
		names = append(names, scope.name)
	}
	if strings.Join(names, ",") != "a,b,c,specs" || document.revision != "0123456789abcdef" || !document.dirty {
		t.Fatalf("document = %v, %q, %v", names, document.revision, document.dirty)
	}
	if fullReportCommand(summaryScope{kind: "specs"}) != "`stele check --specs`" {
		t.Fatal("the full report command of the current specifications")
	}
}
