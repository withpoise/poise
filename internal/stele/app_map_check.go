package stele

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
)

// The findings of `stele ui map check`.
const (
	findingRecordInvalid     = "APP_MAP_RECORD_INVALID"
	findingSourceStale       = "APP_MAP_SOURCE_STALE"
	findingScreenUnrecorded  = "APP_MAP_SCREEN_UNRECORDED"
	findingEntryUnknown      = "APP_MAP_ENTRY_UNKNOWN"
	findingFlowBroken        = "APP_MAP_FLOW_BROKEN"
	findingFlowFileStale     = "APP_MAP_FLOW_FILE_STALE"
	findingRouteUnknown      = "APP_MAP_ROUTE_UNKNOWN"
	findingPlanInvalid       = "APP_MAP_PLAN_INVALID"
	findingSourceOutside     = "APP_MAP_SOURCE_OUTSIDE_TARGET"
	findingTargetMissing     = "APP_MAP_RECORD_TARGET_MISSING"
	appMapCheckSchemaVersion = 1
)

// AppMapFinding is one error of the app map check: a code, where it was found
// (a file with its line, or a plan entry), and what is wrong.
type AppMapFinding struct {
	Code    string `json:"code"`
	Target  string `json:"target"`
	Message string `json:"message"`
}

// AppMapCheckV1 is the report of `stele ui map check`.
type AppMapCheckV1 struct {
	SchemaVersion int             `json:"schemaVersion"`
	Checked       []string        `json:"checked"`
	Findings      []AppMapFinding `json:"findings"`
}

// checkedRecord is a record of the repository to check: where it lies, the
// target it is for, and its load.
type checkedRecord struct {
	path   string
	target string
	load   recordLoad
}

// where names a place in a record: its file and line, and the target of a
// target record.
func (checked checkedRecord) where(line int) string {
	text := fmt.Sprintf("%s:%d", checked.path, line)
	return text + choose(checked.target == "", "", " (target "+checked.target+")")
}

// checkAppMap verifies the current record and the record of each active
// change against the repository, without running an explorer, an adapter, a
// replay, or a test, and without writing a file.
//
// @implements req.appmap.b5c5543723f3
func checkAppMap(root string, files repoFiles, selection targetSelection) (AppMapCheckV1, error) {
	loaded, err := loadAppMap(root, files)
	if err != nil {
		return AppMapCheckV1{}, err
	}
	input := loaded.input
	report := AppMapCheckV1{SchemaVersion: appMapCheckSchemaVersion, Checked: []string{}, Findings: []AppMapFinding{}}
	records := []checkedRecord{{appMapRecordFile, "", input.record}}
	for _, target := range sortedKeys(input.targetRecords) {
		records = append(records, checkedRecord{
			input.targetRecords[target].path, target, input.targetRecords[target],
		})
	}
	for _, id := range sortedKeys(input.changeRecords) {
		records = append(records, checkedRecord{
			"openspec/changes/" + id + "/" + appMapRecordTail, "",
			input.changeRecords[id],
		})
		for _, target := range sortedKeys(input.changeTargetRecords[id]) {
			records = append(records, checkedRecord{
				input.changeTargetRecords[id][target].path, target, input.changeTargetRecords[id][target],
			})
		}
	}
	for _, problem := range input.plan.problems {
		report.Findings = append(report.Findings, AppMapFinding{findingPlanInvalid, appMapPlanFile, problem})
	}
	apps := make(map[string]appMapAppDef, len(input.identified.apps))
	for _, app := range input.identified.apps {
		if !app.proposed {
			apps[app.id] = app
		}
	}
	report.Findings = append(report.Findings, planFindings(input.plan, apps, input.identified.apps)...)
	for _, checked := range records {
		if checked.load.state == recordAbsent || !selection.includes(checked.target) {
			continue
		}
		report.Checked = append(report.Checked, checked.path)
		report.Findings = append(report.Findings, recordFindings(root, files, checked, apps, loaded)...)
	}
	report.Findings = append(report.Findings, unrecordedFindings(loaded, selection)...)
	sort.SliceStable(report.Findings, func(i, j int) bool {
		if report.Findings[i].Target != report.Findings[j].Target {
			return report.Findings[i].Target < report.Findings[j].Target
		}
		return report.Findings[i].Code < report.Findings[j].Code
	})
	return report, nil
}

// planFindings checks the plan's entries against the apps: an entry names an
// app of the project, an entry of an app that has targets names one of them,
// an entry of an app without targets and a journey name no target of no app.
//
// @implements req.appmap.bb89f48e5c39
func planFindings(plan appMapPlanLoad, apps map[string]appMapAppDef, all []appMapAppDef) []AppMapFinding {
	findings := make([]AppMapFinding, 0)
	invalid := func(code, key, message string) {
		findings = append(findings, AppMapFinding{code, appMapPlanFile, fmt.Sprintf("the plan entry %s %s", key,
			message)})
	}
	for _, planned := range plan.entries {
		entry := planned.entry
		switch app, found := apps[entry.App]; {
		case entry.Kind == planKindJourney && entry.Target != "":
			if !slices.ContainsFunc(all, func(other appMapAppDef) bool { return other.hasTarget(entry.Target) }) {
				invalid(findingPlanInvalid, planned.key, fmt.Sprintf("names the target %s, which no app has",
					entry.Target))
			}
		case entry.Kind != planKindEntry:
		case !found:
			invalid(findingEntryUnknown, planned.key, fmt.Sprintf("names app %s, which is no app of the project",
				entry.App))
		case len(app.targets) == 0 && entry.Target != "":
			invalid(findingPlanInvalid, planned.key, fmt.Sprintf("names the target %s, and app %s has no targets",
				entry.Target, entry.App))
		case len(app.targets) > 0 && entry.Target == "":
			invalid(findingPlanInvalid, planned.key, fmt.Sprintf("names no target, and app %s has the targets %s",
				entry.App, strings.Join(app.targetNames(), ", ")))
		case len(app.targets) > 0 && !app.hasTarget(entry.Target):
			invalid(findingPlanInvalid, planned.key, fmt.Sprintf("names the target %s, which app %s does not have",
				entry.Target, entry.App))
		}
	}
	return findings
}

// recordFindings checks one record: its validity, the digests of its source
// files and flow files, the files' places among the target's paths, its
// entries, its flows, its routes, and the apps its screens and entries name.
//
// @implements req.appmap.3713d1b85f10
func recordFindings(root string, files repoFiles, checked checkedRecord, apps map[string]appMapAppDef,
	loaded appMapLoaded,
) []AppMapFinding {
	findings := make([]AppMapFinding, 0)
	for _, problem := range checked.load.problems {
		findings = append(findings, AppMapFinding{findingRecordInvalid, checked.where(problem.Line), problem.Message})
	}
	if checked.target != "" && !slices.ContainsFunc(loaded.input.identified.apps, func(app appMapAppDef) bool {
		return app.hasTarget(checked.target)
	}) {
		findings = append(findings, AppMapFinding{
			findingTargetMissing, checked.path,
			fmt.Sprintf("%s is the record of the target %s, which no app has", checked.path, checked.target),
		})
	}
	record := checked.load.usable()
	if record == nil {
		return findings
	}
	routes := loaded.input.routes
	if checked.target != "" {
		routes = loaded.input.targetRoutes[checked.target]
	}
	at := func(kind string, index int) string { return checked.where(record.kindLines[kind][index]) }
	for index, screen := range record.screens {
		findings = append(findings, screenFindings(root, files, checked, screen, at(recordScreenKind, index), routes,
			loaded)...)
	}
	for index, entry := range record.entries {
		app, found := apps[entry.App]
		switch {
		case !found:
			findings = append(findings, AppMapFinding{
				findingEntryUnknown, at(recordEntryKind, index),
				fmt.Sprintf("the entry names app %s, which is no app of the project", entry.App),
			})
		case checked.target != "" && !app.hasTarget(checked.target):
			findings = append(findings, AppMapFinding{
				findingEntryUnknown, at(recordEntryKind, index),
				fmt.Sprintf("the entry names app %s, which has no target %s", entry.App, checked.target),
			})
		case checked.target == "" && len(app.targets) > 0:
			findings = append(findings, AppMapFinding{
				findingTargetMissing, at(recordEntryKind, index),
				fmt.Sprintf("the entry names app %s, which has targets, so a record of each target holds it",
					entry.App),
			})
		}
	}
	for index, flow := range record.flows {
		findings = append(findings, flowFindings(root, files, record, flow, at(recordFlowKind, index))...)
	}
	return findings
}

// screenFindings checks one recorded screen: its source file is current and,
// in a target's record, inside the target's paths, its route is a route the
// code declares, and in the project's record, its app has no targets.
func screenFindings(root string, files repoFiles, checked checkedRecord, screen recordScreen, where string,
	routes *appMapRoutes, loaded appMapLoaded,
) []AppMapFinding {
	findings := make([]AppMapFinding, 0)
	if screen.Source != nil {
		if message := fileDigestProblem(root, files, screen.Source.Path, screen.Source.Digest); message != "" {
			findings = append(findings, AppMapFinding{
				findingSourceStale, where, fmt.Sprintf("screen %s: %s", screen.ID, message),
			})
		}
		if checked.target != "" && !loaded.base.targets.matches(checked.target, screen.Source.Path) {
			findings = append(findings, AppMapFinding{
				findingSourceOutside, where,
				fmt.Sprintf("screen %s: the source file %s is outside the paths of the target %s (%s)", screen.ID,
					screen.Source.Path, checked.target, loaded.base.targets.paths(checked.target)),
			})
		}
	}
	if routes != nil && screen.Route != "" && !routeKnown(routes, screen.Route) {
		findings = append(findings, AppMapFinding{
			findingRouteUnknown, where,
			fmt.Sprintf("screen %s names the route %s, which the stored static routes do not list", screen.ID,
				screen.Route),
		})
	}
	if app := loaded.appOfScreen(screen.ID); checked.target == "" && len(loaded.input.appTargetNames(app)) > 0 {
		findings = append(findings, AppMapFinding{
			findingTargetMissing, where,
			fmt.Sprintf("screen %s belongs to app %s, which has targets, so a record of each target holds it",
				screen.ID, app),
		})
	}
	return findings
}

// appOfScreen is the app a screen of the map belongs to, or "".
func (loaded appMapLoaded) appOfScreen(key string) string {
	for _, screen := range loaded.appMap.Screens {
		if screen.Key == key {
			return screen.App
		}
	}
	return ""
}

// appTargetNames lists the targets of an app by its id, or none.
func (input appMapInput) appTargetNames(app string) []string {
	for _, listed := range input.identified.apps {
		if listed.id == app {
			return listed.targetNames()
		}
	}
	return nil
}

// routeKnown tells whether a stored route list holds a route.
func routeKnown(routes *appMapRoutes, route string) bool {
	return slices.ContainsFunc(routes.Routes, func(listed AppMapRoute) bool { return listed.Route == route })
}

// fileDigestProblem says how a file differs from its recorded digest, or
// returns "".
func fileDigestProblem(root string, files repoFiles, relative, digest string) string {
	content, err := files.readFile(filepath.Join(root, filepath.FromSlash(relative)))
	switch {
	case errors.Is(err, os.ErrNotExist):
		return fmt.Sprintf("the file %s is missing", relative)
	case err != nil:
		return fmt.Sprintf("the file %s cannot be read", relative)
	case contentDigest(content) != digest:
		return fmt.Sprintf("the file %s has changed since it was recorded", relative)
	}
	return ""
}

// flowFindings checks one recorded flow: every pair of consecutive steps has
// a recorded edge, and its flow file is current.
func flowFindings(root string, files repoFiles, record *appMapRecord, flow recordFlow, target string) []AppMapFinding {
	findings := make([]AppMapFinding, 0)
	for index := 1; index < len(flow.Steps); index++ {
		from, to := flow.Steps[index-1].Screen, flow.Steps[index].Screen
		if !slices.ContainsFunc(record.edges, func(edge recordEdge) bool {
			return edge.From == from &&
				edge.To == to
		}) {
			findings = append(findings, AppMapFinding{
				findingFlowBroken, target,
				fmt.Sprintf("flow %s walks %s then %s, but the record has no edge between them", flow.ID, from, to),
			})
		}
	}
	if flow.Replay != nil {
		if message := fileDigestProblem(root, files, flow.Replay.File, flow.Replay.Digest); message != "" {
			findings = append(findings, AppMapFinding{
				findingFlowFileStale, target,
				fmt.Sprintf("flow %s replay: %s", flow.ID, message),
			})
		}
	}
	return findings
}

// unrecordedFindings lists the screen keys that a UI scope of the current
// specifications presents through a member `screen` key and the record lacks:
// the current record for a screen of an app without targets, and the record of
// each target the screen is specified for, when that record exists.
//
// @implements req.appmap.3713d1b85f10
func unrecordedFindings(loaded appMapLoaded, selection targetSelection) []AppMapFinding {
	findings := make([]AppMapFinding, 0)
	reported := make(map[string]bool)
	for _, scope := range loaded.scopes {
		if scope.ref.Kind != "specs" {
			continue
		}
		links := reportLinks(scope.report)
		for _, state := range orderedScopeStates(scope.model) {
			app := appOfArea(loaded.input.identified.apps, areaOf(state, links))
			for _, target := range scopeTargets(app, state.scope.Target) {
				load := loaded.input.record
				if target != "" {
					load = loaded.input.targetRecords[target]
				}
				if load.usable() != nil && selection.includes(target) {
					findings = append(findings, unrecordedIn(load, target, state, reported)...)
				}
			}
		}
	}
	return findings
}

// scopeTargets lists the targets a UI scope of an app is specified for: the
// scope's own target when the app has it, else every target of the app, and
// none for an app without targets, which the project's record describes.
func scopeTargets(app *appMapAppDef, scopeTarget string) []string {
	if app == nil || len(app.targets) == 0 {
		return []string{""}
	}
	if app.hasTarget(scopeTarget) {
		return []string{scopeTarget}
	}
	return app.targetNames()
}

// unrecordedIn lists the screens a scope presents that a usable record lacks,
// once for each screen and scope.
func unrecordedIn(load recordLoad, target string, state *uiScopeState, reported map[string]bool,
) []AppMapFinding {
	findings := make([]AppMapFinding, 0)
	for _, member := range inventoryMembers(state.current) {
		name := load.path + "\x00" + member.Screen + "\x00" + state.scope.ID
		if member.Screen == "" || reported[name] || slices.ContainsFunc(load.record.screens,
			func(screen recordScreen) bool { return screen.ID == member.Screen }) {
			continue
		}
		reported[name] = true
		message := fmt.Sprintf("the specifications present screen %s in UI scope %s, "+
			"and the current record has no such screen", member.Screen, state.scope.ID)
		if target != "" {
			message = fmt.Sprintf("the specifications present screen %s in UI scope %s for the target %s, "+
				"and the record of that target has no such screen", member.Screen, state.scope.ID, target)
		}
		findings = append(findings, AppMapFinding{findingScreenUnrecorded, load.path, message})
	}
	return findings
}

// uiMapCheckCommand runs `stele ui map check`: exit 0 when it reports
// nothing, 1 when it reports findings, and 2 for invalid options. A project
// without any record has nothing to check.
//
// @implements req.appmap.b5c5543723f3
func uiMapCheckCommand(parsed options, stdout, stderr io.Writer) int {
	report, err := checkAppMap(parsed.root, diskFiles{}, parsed.selectedTargets)
	if err != nil {
		return writeCommandError(stderr, err)
	}
	passed := len(report.Findings) == 0
	if parsed.json {
		writeMachineJSON(stdout, report)
		return resultExitCode(passed)
	}
	_, _ = fmt.Fprintf(stdout, "stele %s · ui map check\n", Version)
	if len(report.Checked) == 0 && passed {
		_, _ = fmt.Fprintln(stdout, "There is no recorded app map to check.")
		return 0
	}
	for _, finding := range report.Findings {
		_, _ = fmt.Fprintf(stdout, "  %s %s  %s\n    %s\n", markFail, finding.Code, finding.Target, finding.Message)
	}
	_, _ = fmt.Fprintf(stdout, "%s checked: %s\n", plural(len(report.Checked), "record"), strings.Join(report.Checked,
		", "))
	if passed {
		_, _ = fmt.Fprintf(stdout, "  %s the recorded app map is consistent with the specifications\n", markPass)
	}
	return resultExitCode(passed)
}
