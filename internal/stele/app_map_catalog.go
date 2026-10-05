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

const (
	uiCatalogVersion = 1
	// uiCatalogMaxScreens bounds the screens a catalog lists.
	uiCatalogMaxScreens = 5000
	// uiCatalogDir holds the stored catalog, its refresh record, and the
	// adapter's results and media.
	uiCatalogDir      = "artifacts/ui/catalog"
	uiCatalogPath     = uiCatalogDir + "/catalog.json"
	uiCatalogRefresh  = uiCatalogDir + "/refresh.json"
	uiCatalogResults  = uiCatalogDir + "/results"
	uiCatalogMediaDir = uiCatalogDir + "/media"
)

// UiCatalogSource is one design source a catalog request names: the provider,
// locator, and optional selector of a UI scope's design, once each.
type UiCatalogSource struct {
	Provider string `json:"provider"`
	Locator  string `json:"locator"`
	Selector string `json:"selector,omitempty"`
}

// UiCatalogDesign is the design reference of a catalog screen.
type UiCatalogDesign struct {
	Locator  string `json:"locator"`
	Selector string `json:"selector,omitempty"`
	Digest   string `json:"digest"`
}

// UiCatalogScreen is one designed screen of a design source: its key, title,
// optional group such as a design page, design reference, optional display-only
// thumbnail, and optional element counts.
type UiCatalogScreen struct {
	Key       string          `json:"key"`
	Title     string          `json:"title"`
	Group     string          `json:"group,omitempty"`
	Design    UiCatalogDesign `json:"design"`
	Thumbnail *UiMediaRef     `json:"thumbnail,omitempty"`
	Elements  map[string]int  `json:"elements,omitempty"`
}

// UiDesignCatalogV1 is what a UI adapter writes when asked to catalog the
// designed screens of the project's design sources. It only feeds the app
// map's unspecified screens and never affects verification.
type UiDesignCatalogV1 struct {
	SchemaVersion   int               `json:"schemaVersion"`
	Provider        string            `json:"provider"`
	ProviderVersion string            `json:"providerVersion"`
	Revision        string            `json:"revision,omitempty"`
	Screens         []UiCatalogScreen `json:"screens"`
}

// UiCatalogRefreshRecord is the outcome of the last `stele ui catalog`:
// current, unavailable, or invalid, with the reason.
type UiCatalogRefreshRecord struct {
	SchemaVersion int    `json:"schemaVersion"`
	Status        string `json:"status"`
	Reason        string `json:"reason,omitempty"`
}

// uiCatalogProblem explains why a decoded catalog breaks the contract, or
// returns "".
func uiCatalogProblem(catalog UiDesignCatalogV1) string {
	switch {
	case catalog.SchemaVersion != uiCatalogVersion:
		return fmt.Sprintf("schemaVersion %d is not supported", catalog.SchemaVersion)
	case !uiTokenPattern.MatchString(catalog.Provider) || catalog.ProviderVersion == "":
		return "the catalog must name its provider and provider version"
	case len(catalog.Screens) > uiCatalogMaxScreens:
		return fmt.Sprintf("%d screens exceed the limit of %d", len(catalog.Screens), uiCatalogMaxScreens)
	}
	seen := make(map[string]bool, len(catalog.Screens))
	for index, screen := range catalog.Screens {
		name := choose(screen.Key != "", screen.Key, fmt.Sprint(index+1))
		problem := uiCatalogScreenProblem(screen, seen)
		if problem != "" {
			return fmt.Sprintf("screen %s: %s", name, problem)
		}
		seen[screen.Key] = true
	}
	return ""
}

// uiCatalogScreenProblem checks one catalog screen's shape.
func uiCatalogScreenProblem(screen UiCatalogScreen, seen map[string]bool) string {
	switch {
	case !uiKeyPattern.MatchString(screen.Key):
		return "key must use lowercase letters, digits, and hyphens"
	case seen[screen.Key]:
		return "duplicate screen key"
	case strings.TrimSpace(screen.Title) == "":
		return "title is empty"
	case strings.TrimSpace(screen.Design.Locator) == "":
		return "design.locator is empty"
	case !uiDigestPattern.MatchString(screen.Design.Digest):
		return "design.digest must be sha256:<64 lowercase hex>"
	}
	return uiElementsProblem(screen.Elements)
}

// uiCatalogReferenceProblem checks the references of a catalog: each design
// locator by the rules of the catalog's provider, and each thumbnail as valid
// media under artifacts/ui/. A catalog stored earlier is not checked again.
//
// @implements req.appmap.463759c833a7
func uiCatalogReferenceProblem(root string, config *UiConfig, catalog UiDesignCatalogV1) string {
	for _, screen := range catalog.Screens {
		cell := UiDesignCell{
			Locator: screen.Design.Locator, Selector: screen.Design.Selector, Digest: screen.Design.Digest,
			Thumbnail: screen.Thumbnail,
		}
		if problem := designReferenceProblem(root, config, catalog.Provider, "design", cell); problem != "" {
			return strings.Replace(problem, "{member}", "screen "+screen.Key, 1)
		}
	}
	return ""
}

// canonicalCatalog orders a catalog's screens by key.
func canonicalCatalog(catalog UiDesignCatalogV1) UiDesignCatalogV1 {
	screens := slices.Clone(catalog.Screens)
	sort.Slice(screens, func(i, j int) bool { return screens[i].Key < screens[j].Key })
	catalog.Screens = screens
	return catalog
}

// readStoredCatalog reads the stored catalog and the record of its last
// refresh. Either is nil when it is absent or unreadable.
func readStoredCatalog(repo repoFiles, root string) (*UiDesignCatalogV1, *UiCatalogRefreshRecord) {
	var catalog UiDesignCatalogV1
	var record UiCatalogRefreshRecord
	var stored *UiDesignCatalogV1
	var refresh *UiCatalogRefreshRecord
	if readJSONFrom(repo, filepath.Join(root, filepath.FromSlash(uiCatalogPath)), &catalog) &&
		uiCatalogProblem(catalog) == "" {
		stored = &catalog
	}
	if readJSONFrom(repo, filepath.Join(root, filepath.FromSlash(uiCatalogRefresh)), &record) {
		refresh = &record
	}
	return stored, refresh
}

// uiCatalogRequest is one `stele ui catalog` run.
type uiCatalogRequest struct {
	root   string
	output io.Writer
}

// uiCatalogResult is what a catalog run did: where the request lies, the
// refresh record, and the number of screens now stored.
type uiCatalogResult struct {
	Operation string                 `json:"operation"`
	Request   string                 `json:"request,omitempty"`
	Refresh   UiCatalogRefreshRecord `json:"refresh"`
	Screens   int                    `json:"screens"`
}

var errNoCatalogSources = errors.New("no UI scope names a design source to catalog")

// catalogSources lists the distinct design sources of every UI scope of the
// project, in order: one per provider, locator, and selector.
func catalogSources(scopes []appMapScope) []UiCatalogSource {
	seen := make(map[UiCatalogSource]bool)
	sources := make([]UiCatalogSource, 0)
	for _, project := range scopes {
		for _, state := range project.model.selectedScopes() {
			design := state.scope.Design
			source := UiCatalogSource{Provider: design.Provider, Locator: design.Locator, Selector: design.Selector}
			if !state.unsafe && !seen[source] {
				seen[source] = true
				sources = append(sources, source)
			}
		}
	}
	sort.Slice(sources, func(i, j int) bool {
		left, right := sources[i], sources[j]
		if left.Provider != right.Provider {
			return left.Provider < right.Provider
		}
		if left.Locator != right.Locator {
			return left.Locator < right.Locator
		}
		return left.Selector < right.Selector
	})
	return sources
}

// runUICatalog asks the configured adapter to list the designed screens of
// the project's design sources and stores the valid result under
// artifacts/ui/catalog/. An invalid catalog, an unavailable adapter, or no
// output keeps the previous catalog and records the failed refresh. It never
// changes verification.
//
// @implements req.appmap.463759c833a7
func runUICatalog(request uiCatalogRequest) (uiCatalogResult, error) {
	result := uiCatalogResult{Operation: "catalog"}
	composition, err := newProjectComposition(request.root, nil)
	if err != nil {
		return result, err
	}
	scopes, err := composition.uiScopes()
	if err != nil {
		return result, err
	}
	sources := catalogSources(scopes)
	if len(sources) == 0 {
		return result, errNoCatalogSources
	}
	config := composition.base.ui
	revision, _ := gitState(composition.root)
	adapterRequest := UiAdapterRequestV1{
		SchemaVersion: uiRequestVersion, Operation: "catalog", Revision: revision, Scopes: []UiRequestScope{},
		Sources: sources,
	}
	path, err := writeAdapterRequest(composition.root, &adapterRequest)
	if err != nil {
		return result, err
	}
	result.Request = path
	run := runCatalogAdapter(composition.root, config, path, request.output)
	record, catalog := judgeCatalog(composition.root, config, adapterRequest, run)
	if record.Status == "current" {
		if err := writeJSON(filepath.Join(composition.root, filepath.FromSlash(uiCatalogPath)), catalog); err != nil {
			return result, err
		}
		result.Screens = len(catalog.Screens)
	} else if stored, _ := readStoredCatalog(diskFiles{}, composition.root); stored != nil {
		result.Screens = len(stored.Screens)
	}
	result.Refresh = record
	return result, writeJSON(filepath.Join(composition.root, filepath.FromSlash(uiCatalogRefresh)), record)
}

// runCatalogAdapter runs the configured adapter for a catalog request.
func runCatalogAdapter(root string, config *UiConfig, path string, output io.Writer) adapterRun {
	return runTargetAdapter(root, config, "", path, output)
}

// runTargetAdapter runs the adapter that serves a target, or the configured
// one for a request of no target, for a catalog or routes request.
func runTargetAdapter(root string, config *UiConfig, target, path string, output io.Writer) adapterRun {
	command := config.targetCommand(target)
	if len(command) == 0 {
		return adapterRun{true, "no ui.adapter.command is configured in stele.config.json" +
			choose(target == "", "", " for the target "+target)}
	}
	code, err := startUIAdapter(uiProcess{root: root, command: command, request: path, output: output})
	switch {
	case err != nil:
		return adapterRun{true, fmt.Sprintf("the adapter command %s could not be started: %s", command[0], err)}
	case code == uiUnavailableExit:
		return adapterRun{true, "the adapter reported its provider unavailable (exit code 3)"}
	case code != 0:
		return adapterRun{false, fmt.Sprintf("the adapter exited with code %d", code)}
	}
	return adapterRun{}
}

// judgeCatalog reads and validates what the adapter wrote and returns the
// refresh record with the canonical catalog when it is valid.
func judgeCatalog(root string, config *UiConfig, request UiAdapterRequestV1, run adapterRun) (
	UiCatalogRefreshRecord, UiDesignCatalogV1,
) {
	record := UiCatalogRefreshRecord{SchemaVersion: 1, Status: "current"}
	var catalog UiDesignCatalogV1
	content, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(request.Result)))
	problem := ""
	switch {
	case run.unavailable || err != nil:
		record.Status, record.Reason = "unavailable", run.missing("catalog")
		return record, catalog
	default:
		if err := decodeStrict(content, &catalog); err != nil {
			problem = jsonProblem(err)
		} else if problem = uiCatalogProblem(catalog); problem == "" {
			problem = uiCatalogReferenceProblem(root, config, catalog)
		}
	}
	if problem != "" {
		record.Status, record.Reason = "invalid", "the catalog is invalid: "+problem
		return record, UiDesignCatalogV1{}
	}
	return record, canonicalCatalog(catalog)
}

// uiCatalogCommand runs `stele ui catalog`: exit 0 when a catalog was
// stored, 1 when the adapter answered with an invalid or failed catalog, and
// 2 for invalid options.
//
// @implements req.appmap.463759c833a7
func uiCatalogCommand(parsed options, stdout, stderr io.Writer) int {
	result, err := runUICatalog(uiCatalogRequest{root: parsed.root, output: stderr})
	if errors.Is(err, errNoCatalogSources) {
		return reportNoCatalogSources(parsed, stdout)
	}
	if err != nil {
		return writeCommandError(stderr, err)
	}
	passed := result.Refresh.Status == "current"
	if parsed.json {
		writeMachineJSON(stdout, result)
		return resultExitCode(passed)
	}
	_, _ = fmt.Fprintf(stdout, "stele %s · ui catalog\n", Version)
	_, _ = fmt.Fprintf(stdout, "  %s %s  %s\n", choose(passed, markPass, markFail), pad(result.Refresh.Status, 11),
		plural(result.Screens, "designed screen")+choose(passed, " stored in "+uiCatalogPath, " in the stored catalog"))
	if result.Refresh.Reason != "" {
		_, _ = fmt.Fprintf(stdout, "  %s\n", result.Refresh.Reason)
	}
	_, _ = fmt.Fprintf(stdout, "Request: %s\n", result.Request)
	return resultExitCode(passed)
}

// reportNoCatalogSources explains that nothing names a design source.
func reportNoCatalogSources(parsed options, stdout io.Writer) int {
	if parsed.json {
		writeMachineJSON(stdout, map[string]any{"schemaVersion": 1, "uiPlan": false})
		return 0
	}
	_, _ = fmt.Fprintln(stdout, "No UI scope names a design source; there is nothing to catalog.")
	return 0
}
