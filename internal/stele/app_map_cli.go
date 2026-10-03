package stele

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"
)

var (
	errMapScoped = errors.New("--change selects one scope, but the app map covers the whole project")
	errMapSelect = errors.New("stele ui map takes no UI scope selection; it covers the whole project")
)

// checkAppMapOptions refuses what only a scoped command takes: `stele ui map`
// covers the whole project, and `stele ui catalog` asks for every design
// source, so neither accepts --change or a selection.
//
// @implements req.appmap.c966f58754f2
func checkAppMapOptions(command string, flags *flag.FlagSet, parsed *options) error {
	if command != "ui map" && command != "ui catalog" {
		return nil
	}
	var err error
	flags.Visit(func(set *flag.Flag) {
		if set.Name == "change" {
			err = errMapScoped
		}
	})
	if err == nil && len(parsed.selections) > 0 {
		err = fmt.Errorf("%w: %s", errMapSelect, strings.Join(parsed.selections, ", "))
	}
	parsed.withoutScope = true
	return err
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

// renderAppMap prints the counts, one line per area, the gap counts by kind,
// and the catalog state.
func renderAppMap(writer io.Writer, appMap ProjectAppMapV1) {
	var out strings.Builder
	fmt.Fprintf(&out, "stele %s · ui map · %s\n", Version, appMap.Project.Name)
	counts := appMap.Counts
	fmt.Fprintf(&out, "%s (%d specified, %d planned, %d unspecified) · %s · %s · %s\n",
		plural(counts.Screens, "screen"), counts.Specified, counts.Planned, counts.Unspecified,
		plural(counts.Flows, "flow"), plural(counts.Components, "component"),
		plural(counts.Elements.Total, "element"))
	if appMapEmpty(appMap) {
		out.WriteString("The app map is empty: the project has no UI verification plan and no stored design catalog.\n")
	}
	for _, area := range appMap.Areas {
		fmt.Fprintf(&out, "  %s  %s · %s\n", pad(area.Path, 24), plural(area.Screens, "screen"),
			plural(area.Flows, "flow"))
	}
	gaps := make([]string, 0, len(appMapGapKinds))
	for _, kind := range appMapGapKinds {
		gaps = append(gaps, fmt.Sprintf("%d %s", appMap.Totals.GapsByKind[kind], kind))
	}
	fmt.Fprintf(&out, "Gaps: %s\n", strings.Join(gaps, " · "))
	fmt.Fprintf(&out, "Catalog: %s\n", catalogText(appMap.Catalog))
	_, _ = io.WriteString(writer, out.String())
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
