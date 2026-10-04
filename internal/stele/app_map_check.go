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

// checkedRecord is a record of the repository to check: where it lies and
// which scope it belongs to.
type checkedRecord struct {
	path string
	load recordLoad
}

// checkAppMap verifies the current record and the record of each active
// change against the repository, without running an explorer, an adapter, a
// replay, or a test, and without writing a file.
//
// @implements req.appmap.b5c5543723f3
func checkAppMap(root string, files repoFiles) (AppMapCheckV1, error) {
	loaded, err := loadAppMap(root, files)
	if err != nil {
		return AppMapCheckV1{}, err
	}
	input := loaded.input
	report := AppMapCheckV1{SchemaVersion: appMapCheckSchemaVersion, Checked: []string{}, Findings: []AppMapFinding{}}
	records := []checkedRecord{{appMapRecordFile, input.record}}
	for _, id := range sortedKeys(input.changeRecords) {
		records = append(records, checkedRecord{
			"openspec/changes/" + id + "/" + appMapRecordTail,
			input.changeRecords[id],
		})
	}
	for _, problem := range input.plan.problems {
		report.Findings = append(report.Findings, AppMapFinding{findingPlanInvalid, appMapPlanFile, problem})
	}
	apps := make(map[string]bool, len(input.identified.apps))
	for _, app := range input.identified.apps {
		apps[app.id] = !app.proposed
	}
	for _, planned := range input.plan.entries {
		if planned.entry.Kind == planKindEntry && !apps[planned.entry.App] {
			report.Findings = append(report.Findings, AppMapFinding{
				findingEntryUnknown, appMapPlanFile,
				fmt.Sprintf("the plan entry %s names app %s, which is no app of the project", planned.key,
					planned.entry.App),
			})
		}
	}
	for _, checked := range records {
		if checked.load.state == recordAbsent {
			continue
		}
		report.Checked = append(report.Checked, checked.path)
		report.Findings = append(report.Findings, recordFindings(root, files, checked, apps, input.routes)...)
	}
	report.Findings = append(report.Findings, unrecordedFindings(loaded)...)
	sort.SliceStable(report.Findings, func(i, j int) bool {
		if report.Findings[i].Target != report.Findings[j].Target {
			return report.Findings[i].Target < report.Findings[j].Target
		}
		return report.Findings[i].Code < report.Findings[j].Code
	})
	return report, nil
}

// recordFindings checks one record: its validity, the digests of its source
// files and flow files, its entries, its flows, and its routes.
func recordFindings(root string, files repoFiles, checked checkedRecord, apps map[string]bool,
	routes *appMapRoutes,
) []AppMapFinding {
	findings := make([]AppMapFinding, 0)
	for _, problem := range checked.load.problems {
		findings = append(findings, AppMapFinding{
			findingRecordInvalid, fmt.Sprintf("%s:%d", checked.path,
				problem.Line),
			problem.Message,
		})
	}
	record := checked.load.usable()
	if record == nil {
		return findings
	}
	at := func(kind string, index int) string {
		return fmt.Sprintf("%s:%d", checked.path, record.kindLines[kind][index])
	}
	for index, screen := range record.screens {
		if screen.Source != nil {
			if message := fileDigestProblem(root, files, screen.Source.Path, screen.Source.Digest); message != "" {
				findings = append(findings, AppMapFinding{
					findingSourceStale, at(recordScreenKind, index),
					fmt.Sprintf("screen %s: %s", screen.ID, message),
				})
			}
		}
		if routes != nil && screen.Route != "" && !routeKnown(routes, screen.Route) {
			findings = append(findings, AppMapFinding{
				findingRouteUnknown, at(recordScreenKind, index),
				fmt.Sprintf("screen %s names the route %s, which the stored static routes do not list", screen.ID,
					screen.Route),
			})
		}
	}
	for index, entry := range record.entries {
		if !apps[entry.App] {
			findings = append(findings, AppMapFinding{
				findingEntryUnknown, at(recordEntryKind, index),
				fmt.Sprintf("the entry names app %s, which is no app of the project", entry.App),
			})
		}
	}
	for index, flow := range record.flows {
		findings = append(findings, flowFindings(root, files, record, flow, at(recordFlowKind, index))...)
	}
	return findings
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
// specifications presents through a member `screen` key and the current
// record lacks, when a current record exists.
func unrecordedFindings(loaded appMapLoaded) []AppMapFinding {
	record := loaded.input.record.usable()
	findings := make([]AppMapFinding, 0)
	if record == nil {
		return findings
	}
	recorded := make(map[string]bool, len(record.screens))
	for _, screen := range record.screens {
		recorded[screen.ID] = true
	}
	reported := make(map[string]bool)
	for _, scope := range loaded.scopes {
		if scope.ref.Kind != "specs" {
			continue
		}
		for _, state := range orderedScopeStates(scope.model) {
			for _, member := range inventoryMembers(state.current) {
				name := member.Screen + "\x00" + state.scope.ID
				if member.Screen != "" && !recorded[member.Screen] && !reported[name] {
					reported[name] = true
					findings = append(findings, AppMapFinding{
						findingScreenUnrecorded, appMapRecordFile,
						fmt.Sprintf("the specifications present screen %s in UI scope %s, "+
							"and the current record has no such screen", member.Screen, state.scope.ID),
					})
				}
			}
		}
	}
	return findings
}

// uiMapCheckCommand runs `stele ui map check`: exit 0 when it reports
// nothing, 1 when it reports findings, and 2 for invalid options. A project
// without any record has nothing to check.
//
// @implements req.appmap.b5c5543723f3
func uiMapCheckCommand(parsed options, stdout, stderr io.Writer) int {
	report, err := checkAppMap(parsed.root, diskFiles{})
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
