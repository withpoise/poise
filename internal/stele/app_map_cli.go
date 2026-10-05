package stele

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
)

var (
	errMapScoped = errors.New("--change selects one scope, but the app map covers the whole project")
	errMapSelect = errors.New("stele ui map takes no UI scope selection; it covers the whole project")
)

// uiMapSubcommands are the subcommands of `stele ui map`; without one it
// prints the map.
var uiMapSubcommands = []string{"check", "replay", "routes", "normalize", "approve"}

// checkAppMapOptions refuses what only a scoped command takes: `stele ui map`
// and its subcommands cover the whole project, and `stele ui catalog` asks
// for every design source, so none accepts --change (except `normalize`,
// which uses it to name the change whose record it rewrites) or a selection.
//
// @implements req.appmap.c966f58754f2
func checkAppMapOptions(command string, flags *flag.FlagSet, parsed *options) error {
	if !strings.HasPrefix(command, "ui map") && command != "ui catalog" {
		return nil
	}
	var err error
	flags.Visit(func(set *flag.Flag) {
		if set.Name == "change" && command == "ui map normalize" {
			parsed.mapChange = parsed.changeID
		} else if set.Name == "change" {
			err = errMapScoped
		}
	})
	if err == nil && len(parsed.selections) > 0 {
		err = fmt.Errorf("%w: %s", errMapSelect, strings.Join(parsed.selections, ", "))
	}
	parsed.withoutScope = true
	return err
}

// uiMapNormalizeCommand rewrites a record into canonical form and order: the
// current record, or with --change the record of that change, or with --target
// the record of each selected target.
//
// @implements req.appmap.0e9dc0c5225f
// @implements req.appmap.cbc309bf78b8
func uiMapNormalizeCommand(parsed options, stdout, stderr io.Writer) int {
	directory, name := appMapRecordDir, "record.jsonl"
	if parsed.mapChange != "" {
		directory = "openspec/changes/" + parsed.mapChange + "/" + appMapRecordTailDir
	}
	files := map[string]string{directory + "/" + name: ""}
	if len(parsed.selectedTargets) > 0 {
		files = make(map[string]string, len(parsed.selectedTargets))
		for _, target := range parsed.selectedTargets {
			files[directory+"/"+targetRecordName(target)] = target
		}
	}
	code := 0
	for _, relative := range sortedKeys(files) {
		changed, problems, err := normalizeAppMapRecord(parsed.root, relative, files[relative])
		switch {
		case errors.Is(err, os.ErrNotExist):
			return writeCommandError(stderr, fmt.Errorf("there is no record at %s", relative))
		case err != nil:
			return writeCommandError(stderr, err)
		case len(problems) > 0:
			_, _ = fmt.Fprintf(stdout, "%s cannot be normalized: %s\n", relative, recordProblemsText(problems))
			code = 1
		case changed == 0:
			_, _ = fmt.Fprintf(stdout, "%s is already canonical.\n", relative)
		default:
			_, _ = fmt.Fprintf(stdout, "Normalized %s: %s rewritten.\n", relative, plural(changed, "line"))
		}
	}
	return code
}

// uiMapCommand prints the app map: a human summary, or with --json the
// canonical ProjectAppMapV1, which --output-file also writes to a file. It
// never runs an adapter.
//
// @implements req.appmap.c966f58754f2
func uiMapCommand(parsed options, stdout, stderr io.Writer) int {
	appMap, err := ComposeAppMap(parsed.root, AppMapRequest{})
	if err != nil {
		return writeCommandError(stderr, err)
	}
	content, err := CanonicalAppMapJSON(appMap)
	if err != nil {
		return writeCommandError(stderr, err)
	}
	if parsed.outputPath != "" {
		if err := writeFileAtomic(resolveWithin(parsed.root, parsed.outputPath), content); err != nil {
			return writeCommandError(stderr, fmt.Errorf("writing the app map: %w", err))
		}
	}
	if parsed.json {
		_, _ = stdout.Write(content)
		return 0
	}
	renderAppMap(stdout, appMap)
	return 0
}

// renderAppMap prints the counts, one line per app with a line per target, the
// shared domain and the overlays with the targets they touch, the gap counts by
// kind, the recorded map, and the catalog state.
//
// @implements req.appmap.c432dbf1711a
func renderAppMap(writer io.Writer, appMap ProjectAppMapV1) {
	var out strings.Builder
	fmt.Fprintf(&out, "stele %s · ui map · %s\n", Version, appMap.Project.Name)
	counts := appMap.Counts
	fmt.Fprintf(&out, "%s · %s (%d specified, %d planned, %d unspecified) · %s · %s · %s\n",
		plural(counts.Apps, "app"), plural(counts.Screens, "screen"), counts.Specified, counts.Planned,
		counts.Unspecified, plural(counts.Flows, "flow"), plural(counts.Components, "component"),
		plural(counts.Elements.Total, "element"))
	if appMapEmpty(appMap) {
		out.WriteString("The app map is empty: the project has no UI verification plan and no stored design catalog.\n")
	}
	for _, app := range appMap.Apps {
		fmt.Fprintf(&out, "  %s  %s · %s%s%s\n", pad(app.ID, 18), plural(app.Counts.Screens, "screen"),
			plural(app.Counts.Flows, "flow"), choose(app.Proposed, " · proposed", ""), appChangesText(app.Changes))
		for _, target := range app.Targets {
			fmt.Fprintf(&out, "    %s  %s · %s · %s · %s\n", pad(target.Name, 16), targetRecordText(target.Record),
				plural(target.Screens, "screen"), plural(target.Flows, "flow"), plural(target.Edges, "edge"))
		}
	}
	fmt.Fprintf(&out, "Shared: %d %s · Overlays: %s\n", len(appMap.Shared),
		choose(len(appMap.Shared) == 1, "capability", "capabilities"), plural(appMap.Totals.Overlays, "change overlay"))
	gaps := make([]string, 0, len(appMapGapKinds))
	for _, kind := range appMapGapKinds {
		if count, listed := appMap.Totals.GapsByKind[kind]; listed {
			gaps = append(gaps, fmt.Sprintf("%d %s", count, kind))
		}
	}
	fmt.Fprintf(&out, "Gaps: %s\n", strings.Join(gaps, " · "))
	for _, overlay := range appMap.Overlays {
		for _, touch := range overlay.Touches {
			fmt.Fprintf(&out, "Change %s touches %s on %s (%s)\n", overlay.Change, touch.App,
				strings.Join(touch.Targets, ", "), touch.Extent)
		}
	}
	fmt.Fprintf(&out, "Record: %s\n", recordText(appMap.Record))
	fmt.Fprintf(&out, "Catalog: %s\n", catalogText(appMap.Catalog))
	_, _ = io.WriteString(writer, out.String())
}

// targetRecordText describes the record of one target in a few words.
func targetRecordText(record AppMapRecordState) string {
	if record.State == recordRecorded {
		return "recorded at " + record.Revision + " by " + record.Explorer
	}
	return choose(record.State == recordInvalid, "invalid · "+record.Problem, "unrecorded")
}

// appChangesText lists the changes that touch an app.
func appChangesText(changes []AppMapAppChange) string {
	if len(changes) == 0 {
		return ""
	}
	names := make([]string, 0, len(changes))
	for _, change := range changes {
		names = append(names, change.Change+" ("+change.Stage+")")
	}
	return " · changes: " + strings.Join(names, ", ")
}

// recordText describes the state of the current record in one line.
func recordText(record AppMapRecordState) string {
	switch record.State {
	case recordRecorded:
		return fmt.Sprintf("recorded at %s by %s · %s · %s · %s", record.Revision, record.Explorer,
			plural(record.Screens, "screen"), plural(record.Edges, "edge"), plural(record.Flows, "flow"))
	case recordInvalid:
		return "invalid · " + record.Problem
	}
	return "none"
}

// appMapEmpty tells whether a map has nothing: no screen, flow, component,
// or gap, and no stored catalog.
func appMapEmpty(appMap ProjectAppMapV1) bool {
	return appMap.Totals.Screens+appMap.Totals.Flows+appMap.Totals.Components+appMap.Totals.Gaps == 0 &&
		appMap.Catalog.State == "absent"
}

// catalogText describes the catalog's state in one line.
func catalogText(catalog AppMapCatalog) string {
	parts := []string{catalog.State}
	if catalog.State == "stored" {
		parts = append(parts, strings.TrimSpace(catalog.Provider+" "+catalog.ProviderVersion),
			plural(catalog.Screens, "screen"))
		if catalog.Revision != "" {
			parts = append(parts, "revision "+catalog.Revision)
		}
	}
	if refresh := catalog.Refresh; refresh != nil {
		text := "last refresh " + refresh.Status
		if refresh.Reason != "" {
			text += " — " + refresh.Reason
		}
		parts = append(parts, text)
	}
	return strings.Join(parts, " · ")
}
