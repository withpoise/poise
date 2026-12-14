package stele

import (
	"fmt"
	"strings"
	"unicode"
)

// summaryDocument is everything one summary shows: for --all the table of
// every scope in run order, and the sections in the order they are shown.
type summaryDocument struct {
	all      bool
	table    []summaryScope
	sections []summaryScope
	// base is what --summary-base found, and others the changes that a
	// compared base leaves without a section, in the order they are listed.
	base     *summaryBase
	others   []summaryScope
	checks   []string
	revision string
	dirty    bool
}

// summaryLimits caps the rows, attention entries, capability lines, and
// scope sections a rendering shows, counted in document order; -1 shows
// all. verdictOnly renders only the verdict lines.
type summaryLimits struct {
	rows, attention, capabilities, scopes int
	verdictOnly                           bool
}

func unlimitedSummary() summaryLimits {
	return summaryLimits{rows: -1, attention: -1, capabilities: -1, scopes: -1}
}

func verdictOnlyLimits() summaryLimits {
	limits := unlimitedSummary()
	limits.verdictOnly = true
	return limits
}

// summaryCounter counts the items of one kind a rendering shows.
type summaryCounter struct {
	limit, used int
}

func (counter *summaryCounter) take() bool {
	if counter.limit >= 0 && counter.used >= counter.limit {
		return false
	}
	counter.used++
	return true
}

// summaryRenderer renders one document under limits.
type summaryRenderer struct {
	out                                   strings.Builder
	rows, attention, capabilities, scopes summaryCounter
	limits                                summaryLimits
	// hiddenScopes counts the scope sections the limits leave out.
	hiddenScopes int
}

// boundedSummary renders a document within a byte limit. When the whole
// does not fit, it shows fewer rows, then fewer attention entries, then
// fewer capability lines, then fewer scope sections, each time the most that
// fit, found by a search over a size that grows with the count.
//
// @implements req.prsummary.60395d06fef5
func boundedSummary(document summaryDocument, limit int) string {
	limits := unlimitedSummary()
	fits := func(candidate summaryLimits) bool { return len(renderSummary(document, candidate)) <= limit }
	fields := []func(*summaryLimits) *int{
		func(value *summaryLimits) *int { return &value.rows },
		func(value *summaryLimits) *int { return &value.attention },
		func(value *summaryLimits) *int { return &value.capabilities },
		func(value *summaryLimits) *int { return &value.scopes },
	}
	for tier, field := range fields {
		if fits(limits) {
			break
		}
		total := summaryTotals(document, limits)[tier]
		*field(&limits) = 0
		if !fits(limits) {
			continue
		}
		low, high := 0, total
		for high-low > 1 {
			middle := (low + high) / 2
			*field(&limits) = middle
			if fits(limits) {
				low = middle
			} else {
				high = middle
			}
		}
		*field(&limits) = low
	}
	return renderSummary(document, limits)
}

// summaryTotals counts what a rendering under limits shows of each kind.
func summaryTotals(document summaryDocument, limits summaryLimits) [4]int {
	renderer := render(document, limits)
	return [4]int{renderer.rows.used, renderer.attention.used, renderer.capabilities.used, renderer.scopes.used}
}

// renderSummary renders a document as GitHub-flavoured Markdown.
func renderSummary(document summaryDocument, limits summaryLimits) string {
	renderer := render(document, limits)
	return renderer.out.String()
}

func render(document summaryDocument, limits summaryLimits) *summaryRenderer {
	renderer := &summaryRenderer{
		rows: summaryCounter{limit: limits.rows}, attention: summaryCounter{limit: limits.attention},
		capabilities: summaryCounter{limit: limits.capabilities}, scopes: summaryCounter{limit: limits.scopes},
		limits: limits,
	}
	if document.base != nil && !document.base.compared() {
		renderer.out.WriteString(document.base.notice())
	}
	switch {
	case document.all && document.base.compared() && !limits.verdictOnly:
		renderer.writeAllAgainstBase(document)
	case document.all:
		renderer.writeAll(document)
	default:
		scope := document.sections[0]
		passed := scope.passed && len(document.checks) == 0
		if document.base.compared() && !scope.changed {
			renderer.out.WriteString(otherChangeLine(scope, passed, document.checks, true))
			return renderer
		}
		fmt.Fprintf(&renderer.out, "### Stele · %s · %s\n\n%s\n", scopeHeading(scope), verdictWord(passed),
			verdictLine(passed, document.checks, scope.verdict))
		if !limits.verdictOnly {
			renderer.writeBody(scope)
		}
	}
	if !limits.verdictOnly {
		renderer.writeFooter(document)
	}
	return renderer
}

func (renderer *summaryRenderer) writeAll(document summaryDocument) {
	out := &renderer.out
	out.WriteString("| Stele scope | Verdict |\n|---|---|\n")
	for _, scope := range document.table {
		fmt.Fprintf(out, "| %s | %s |\n", scopeHeading(scope), verdictLine(scope.passed, nil, scope.verdict))
	}
	fmt.Fprintf(out, "\n%s\n", overallVerdict(document))
	if renderer.limits.verdictOnly {
		return
	}
	renderer.writeSections(document.sections)
	renderer.writeHiddenScopes()
}

// writeAllAgainstBase writes an --all summary compared with a base: the
// verdict of the run, the sections of the changes the pull request changes,
// one line per other change, and the current specifications.
//
// @implements req.prsummary.d4a766d3c4fc
func (renderer *summaryRenderer) writeAllAgainstBase(document summaryDocument) {
	out := &renderer.out
	fmt.Fprintf(out, "%s · compared with %s at %s\n", overallVerdict(document), summaryCode(document.base.ref),
		summaryCode(shortRevision(document.base.mergeBase)))
	changes := scopesOfKind(document.sections, "change")
	if len(changes) == 0 {
		out.WriteString("\nThis pull request changes no active change.\n")
	}
	renderer.writeSections(changes)
	if len(document.others) > 0 {
		out.WriteString("\n**Other active changes**\n\n")
		for _, scope := range document.others {
			out.WriteString(otherChangeLine(scope, scope.passed, nil, false))
		}
	}
	renderer.writeSections(scopesOfKind(document.sections, "specs"))
	renderer.writeHiddenScopes()
}

// overallVerdict is the verdict line of an --all run.
func overallVerdict(document summaryDocument) string {
	failed := 0
	for _, scope := range document.table {
		failed += boolCount(!scope.passed)
	}
	passed := failed == 0 && len(document.checks) == 0
	overall := fmt.Sprintf("all %d scopes passed", len(document.table))
	if failed > 0 {
		overall = fmt.Sprintf("%d of %d scopes failed", failed, len(document.table))
	}
	if len(document.checks) > 0 {
		overall += " · check: " + summaryText(strings.Join(document.checks, ", "))
	}
	return fmt.Sprintf("**%s** %s", verdictWord(passed), overall)
}

// otherChangeLine is the one line of a change the pull request does not
// change: its verdict and, when the pull request touches files holding its
// anchors, how many.
func otherChangeLine(scope summaryScope, passed bool, checks []string, single bool) string {
	line := "- " + scopeHeading(scope) + " · " + verdictLine(passed, checks, scope.verdict)
	if single {
		line += " · not changed by this pull request"
	}
	if scope.touched > 0 {
		line += " · anchors in " + plural(scope.touched, "changed file")
	}
	return line + "\n"
}

func scopesOfKind(scopes []summaryScope, kind string) []summaryScope {
	kept := make([]summaryScope, 0, len(scopes))
	for _, scope := range scopes {
		if scope.kind == kind {
			kept = append(kept, scope)
		}
	}
	return kept
}

// writeSections writes one section per scope, as long as the limits allow.
func (renderer *summaryRenderer) writeSections(sections []summaryScope) {
	out := &renderer.out
	for _, scope := range sections {
		if !renderer.scopes.take() {
			renderer.hiddenScopes++
			continue
		}
		heading := fmt.Sprintf("%s · %s", scopeHeading(scope), verdictWord(scope.passed))
		if scope.kind == "specs" {
			fmt.Fprintf(out, "\n<details><summary>%s</summary>\n\n%s\n", summaryHTML(heading),
				verdictLine(scope.passed, nil, scope.verdict))
			renderer.writeBody(scope)
			out.WriteString("\n</details>\n")
			continue
		}
		fmt.Fprintf(out, "\n#### %s\n\n%s\n", heading, verdictLine(scope.passed, nil, scope.verdict))
		renderer.writeBody(scope)
	}
}

func (renderer *summaryRenderer) writeHiddenScopes() {
	if renderer.hiddenScopes > 0 {
		fmt.Fprintf(&renderer.out, "\n… %s not shown; run `stele check --all` to see them.\n",
			plural(renderer.hiddenScopes, "more scope"))
	}
}

// writeBody writes a scope's status line, attention list, capabilities, and
// UI scopes.
func (renderer *summaryRenderer) writeBody(scope summaryScope) {
	out := &renderer.out
	if len(scope.status) > 0 {
		fmt.Fprintf(out, "\n%s\n", strings.Join(scope.status, " · "))
	}
	renderer.writeAttention(scope)
	renderer.writeCapabilities(scope)
	if len(scope.ui) > 0 {
		out.WriteString("\n**UI scopes**\n\n")
		for _, line := range scope.ui {
			out.WriteString("- " + line + "\n")
		}
	}
}

func (renderer *summaryRenderer) writeAttention(scope summaryScope) {
	if len(scope.attention) == 0 {
		return
	}
	out := &renderer.out
	out.WriteString("\n**Needs attention**\n\n")
	hidden := 0
	for _, entry := range scope.attention {
		if !renderer.attention.take() {
			hidden += 1 + len(entry.items)
			continue
		}
		out.WriteString("- " + entry.text + "\n")
		for _, item := range entry.items {
			if !renderer.attention.take() {
				hidden++
				continue
			}
			out.WriteString("  - " + item + "\n")
		}
	}
	if hidden > 0 {
		fmt.Fprintf(out, "- … %s not shown; run %s to see them\n", plural(hidden, "more attention item"),
			fullReportCommand(scope))
	}
}

func (renderer *summaryRenderer) writeCapabilities(scope summaryScope) {
	if len(scope.capabilities) == 0 {
		return
	}
	out := &renderer.out
	out.WriteString(choose(scope.delta, "\n**Behavior delta**\n", "\n**Capabilities**\n\n"))
	hiddenCapabilities, hiddenRequirements, hiddenScenarios := 0, 0, 0
	for _, capability := range scope.capabilities {
		if !renderer.capabilities.take() {
			hiddenCapabilities++
			for _, row := range capability.rows {
				hiddenRequirements += boolCount(row.requirement)
				hiddenScenarios += boolCount(!row.requirement)
			}
			continue
		}
		shown := make([]summaryRow, 0, len(capability.rows))
		for _, row := range capability.rows {
			if renderer.rows.take() {
				shown = append(shown, row)
				continue
			}
			hiddenRequirements += boolCount(row.requirement)
			hiddenScenarios += boolCount(!row.requirement)
		}
		if !scope.delta {
			fmt.Fprintf(out, "- **%s** · %s\n", summaryText(capability.name), capability.line)
			continue
		}
		if len(shown) == 0 {
			fmt.Fprintf(out, "\n**%s** · %s\n", summaryText(capability.name), capability.line)
			continue
		}
		fmt.Fprintf(out, "\n<details><summary><b>%s</b> · %s</summary>\n\n| | Behavior | Plan | Evidence |\n"+
			"|---|---|---|---|\n", summaryHTML(capability.name), capability.line)
		for _, row := range shown {
			out.WriteString(summaryTableRow(row))
		}
		out.WriteString("\n</details>\n")
	}
	if hiddenCapabilities > 0 {
		fmt.Fprintf(out, "\n… %s not shown.\n", plural(hiddenCapabilities, "more capability line"))
	}
	if hiddenRequirements+hiddenScenarios > 0 {
		fmt.Fprintf(out, "\n… %s and %s not shown; run %s to see them.\n", plural(hiddenRequirements, "requirement"),
			plural(hiddenScenarios, "scenario"), fullReportCommand(scope))
	}
}

func summaryTableRow(row summaryRow) string {
	behavior := "↳ " + summaryText(row.title) + " " + summaryCode(row.id)
	if row.requirement {
		behavior = "**Requirement:** " + summaryText(row.title) + " " + summaryCode(row.id)
	}
	plan, evidence := row.plan, row.evidence
	if row.requirement || row.mark == deltaRemoved {
		plan, evidence = "", ""
	}
	return fmt.Sprintf("| `%s` | %s | %s | %s |\n", row.mark, behavior, summaryText(plan), summaryText(evidence))
}

func (renderer *summaryRenderer) writeFooter(document summaryDocument) {
	footer := "stele " + Version
	if document.revision != "" {
		footer += " · revision " + shortRevision(document.revision) + choose(document.dirty,
			" with uncommitted changes", "")
	}
	fmt.Fprintf(&renderer.out, "\n<sub>%s</sub>\n", summaryHTML(footer))
}

// fullReportCommand names the command that shows a scope in full.
func fullReportCommand(scope summaryScope) string {
	if scope.validationCommand != "" {
		return summaryCode(scope.validationCommand)
	}
	if scope.kind == "specs" {
		return "`stele check --specs`"
	}
	return summaryCode("stele check --change " + scope.name)
}

func scopeHeading(scope summaryScope) string {
	if scope.kind == "specs" {
		if scope.validationCommand != "" {
			return summaryHTML(scope.label)
		}
		return "current specifications"
	}
	return "change " + summaryCode(scope.name)
}

func verdictWord(passed bool) string {
	return choose(passed, "PASSED", "FAILED")
}

// verdictLine is the verdict in bold and its reasons: the failed check
// steps, then the terminal verdict line's reasons and notes.
func verdictLine(passed bool, checks []string, reasons string) string {
	if len(checks) > 0 {
		rest, found := strings.CutPrefix(reasons, " — ")
		reasons = " — " + strings.Join(checks, ", ") + choose(found, ", ", "") + rest
	}
	return "**" + verdictWord(passed) + "**" + summaryText(reasons)
}

// summaryText escapes text taken from specifications, tests, and reports, so
// that it renders literally: no HTML, link, image, table cell break,
// emphasis, math, or mention. Line breaks become spaces.
//
// @implements req.prsummary.5cdd2bf69999
func summaryText(value string) string {
	value = strings.Join(strings.FieldsFunc(value, func(r rune) bool { return r == '\n' || r == '\r' }), " ")
	var out strings.Builder
	previous := make([]rune, 0, len(value))
	for _, character := range value {
		switch character {
		case '&':
			out.WriteString("&amp;")
		case '<':
			out.WriteString("&lt;")
		case '>':
			out.WriteString("&gt;")
		case '@', '#':
			out.WriteString(string(character) + "&#8203;")
		case ':':
			out.WriteString("&#58;")
		case '.':
			if strings.HasSuffix(strings.ToLower(string(previous)), "www") {
				out.WriteString("&#46;")
			} else {
				out.WriteRune(character)
			}
		case '\\', '`', '*', '_', '[', ']', '|', '~', '$':
			out.WriteString("\\" + string(character))
		default:
			if unicode.IsControl(character) {
				character = ' '
			}
			out.WriteRune(character)
		}
		previous = append(previous, character)
	}
	return out.String()
}

// summaryHTML escapes text inside an HTML element, where Markdown is not
// parsed but mentions and entities still are.
func summaryHTML(value string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", "@", "@&#8203;", ":", "&#58;").
		Replace(value)
}

// summaryCode renders an identity, path, or command as a code span, or as
// escaped text when a code span cannot hold it.
func summaryCode(value string) string {
	if value == "" || strings.ContainsAny(value, "`|\r\n") {
		return summaryText(value)
	}
	return "`" + value + "`"
}

func summaryCodeOrEmpty(value string) string {
	if value == "" {
		return ""
	}
	return summaryCode(value)
}
