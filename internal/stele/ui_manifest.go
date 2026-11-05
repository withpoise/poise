package stele

import (
	"fmt"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

const (
	uiResultVersion  = 1
	uiArtifactsDir   = "artifacts/ui"
	uiResultsPath    = "artifacts/ui/results.json"
	uiStatusMatched  = "matched"
	uiStatusMismatch = "mismatched"
	uiStatusError    = "error"
	uiStatusMissing  = "unavailable"
)

// uiPreviewResultsPath holds the preview captures, which never count.
const uiPreviewResultsPath = "artifacts/ui/preview/results.json"

// uiResultStatuses are the statuses a provider may report for a capture.
var uiResultStatuses = []string{uiStatusMatched, uiStatusMismatch, uiStatusError, uiStatusMissing}

// uiCaptureStates are the Stele states of a capture, most severe first.
var uiCaptureStates = []string{"failed", "stale", "unavailable", "not-run", "passed"}

// UiResultEntry is one capture observation of a result manifest.
type UiResultEntry struct {
	Capture         string        `json:"capture"`
	Scope           string        `json:"scope"`
	Member          string        `json:"member"`
	Status          string        `json:"status"`
	Reason          string        `json:"reason,omitempty"`
	InventoryDigest string        `json:"inventoryDigest,omitempty"`
	DesignDigest    string        `json:"designDigest,omitempty"`
	InputDigest     string        `json:"inputDigest,omitempty"`
	Revision        string        `json:"revision,omitempty"`
	Environment     UiEnvironment `json:"environment"`
	Expected        *UiMediaRef   `json:"expected,omitempty"`
	Actual          *UiMediaRef   `json:"actual,omitempty"`
	Diff            *UiMediaRef   `json:"diff,omitempty"`
	Recording       *UiMediaRef   `json:"recording,omitempty"`
	Accessibility   *UiMediaRef   `json:"accessibility,omitempty"`
	Interaction     *UiMediaRef   `json:"interaction,omitempty"`
}

// UiAdapterResultV1 is the result manifest an adapter writes for a capture
// request. GeneratedAt is provider metadata that Stele does not store.
type UiAdapterResultV1 struct {
	SchemaVersion   int             `json:"schemaVersion"`
	Provider        string          `json:"provider"`
	ProviderVersion string          `json:"providerVersion"`
	GeneratedAt     string          `json:"generatedAt,omitempty"`
	Captures        []UiResultEntry `json:"captures"`
}

// UiStoredCapture is a validated capture result as Stele stores it: the
// manifest entry, its provider, and the mapping digest of the request.
type UiStoredCapture struct {
	UiResultEntry
	Provider        string `json:"provider,omitempty"`
	ProviderVersion string `json:"providerVersion,omitempty"`
	MappingDigest   string `json:"mappingDigest"`
}

// UiResultsFile is artifacts/ui/results.json, keyed by capture identity.
type UiResultsFile struct {
	SchemaVersion int               `json:"schemaVersion"`
	Captures      []UiStoredCapture `json:"captures"`
}

// UiFinding is one reason a capture is not passed.
type UiFinding struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// uiJudgeContext is what a capture is judged against.
type uiJudgeContext struct {
	root    string
	scope   UiScope
	capture uiCapture
	// inventoryDigest is the approved inventory digest, mappingDigest the
	// current mapping digest, and inputDigest the scope's UI input digest.
	inventoryDigest string
	mappingDigest   string
	inputDigest     string
	plan            UiPlan
	limits          UiLimits
}

// uiMediaRoles lists a result's references by role.
func (entry UiResultEntry) mediaRoles() []struct {
	role  string
	media *UiMediaRef
} {
	return []struct {
		role  string
		media *UiMediaRef
	}{
		{"expected", entry.Expected},
		{"actual", entry.Actual},
		{"diff", entry.Diff},
		{"recording", entry.Recording},
		{"accessibility", entry.Accessibility},
		{"interaction", entry.Interaction},
	}
}

// requiredRoles lists the references a capture kind needs for a status.
func requiredRoles(kind, status string) []string {
	if status != uiStatusMatched && status != uiStatusMismatch {
		return nil
	}
	roles := map[string][]string{
		"render": {"expected", "actual"}, "recording": {"recording"},
		"accessibility": {"accessibility"}, "interaction": {"interaction"},
	}[kind]
	if kind == "render" && status == uiStatusMismatch {
		roles = append(roles, "diff")
	}
	return roles
}

// judgeCapture derives a capture's Stele state from its stored result:
// failed for unsafe or invalid references, a reported error, a difference,
// or a result of the wrong design, inventory, or environment; stale when the
// scope's inputs or mapping changed since; unavailable when the provider
// said so; not-run without a result; and otherwise passed.
//
// @implements req.uiverification.5f8895fc9d58
func judgeCapture(context uiJudgeContext, stored *UiStoredCapture) (string, []UiFinding) {
	if stored == nil {
		return "not-run", nil
	}
	if findings := referenceFindings(context, stored.UiResultEntry); len(findings) > 0 {
		return "failed", findings
	}
	switch {
	case stored.MappingDigest != context.mappingDigest || stored.InputDigest != context.inputDigest:
		return "stale", nil
	case stored.Status == uiStatusMissing:
		return "unavailable", nil
	case stored.Status == uiStatusError:
		return "failed", []UiFinding{{"UI_RESULT_ERROR", fmt.Sprintf("The provider reported an error for %s: %s",
			stored.Capture, choose(stored.Reason != "", stored.Reason, "no reason given"))}}
	}
	findings := comparisonFindings(context, stored.UiResultEntry)
	if len(findings) > 0 {
		return "failed", findings
	}
	return "passed", nil
}

// referenceFindings checks the references a capture kind requires, their
// placement, their metadata, and their bytes.
func referenceFindings(context uiJudgeContext, entry UiResultEntry) []UiFinding {
	findings := make([]UiFinding, 0)
	present := make(map[string]bool)
	for _, reference := range entry.mediaRoles() {
		if reference.media == nil {
			continue
		}
		present[reference.role] = true
		if problem := placementProblem(context.plan, reference.role, reference.media.Ref); problem != "" {
			findings = append(findings, UiFinding{
				"UI_REFERENCE_UNSAFE",
				fmt.Sprintf("%s reference %s of %s is unsafe: %s", reference.role, reference.media.Ref, entry.Capture,
					problem),
			})
			continue
		}
		if problem := mediaMetadataProblem(reference.role, *reference.media, context.limits); problem != "" {
			findings = append(findings, UiFinding{
				"UI_MEDIA_INVALID",
				fmt.Sprintf("%s reference %s of %s is invalid: %s", reference.role, reference.media.Ref, entry.Capture,
					problem),
			})
			continue
		}
		if code, message := mediaContentFinding(context.root, reference.role, *reference.media); code != "" {
			findings = append(findings, UiFinding{code, message})
		}
	}
	for _, role := range requiredRoles(context.capture.Kind, entry.Status) {
		if !present[role] {
			findings = append(findings, UiFinding{
				"UI_MEDIA_INVALID",
				fmt.Sprintf("%s capture %s has no %s reference", context.capture.Kind, entry.Capture, role),
			})
		}
	}
	return findings
}

// placementProblem requires generated media under artifacts/ui/, and an
// expected image there too unless the plan commits baselines under its
// baselineDir.
//
// @implements req.uiverification.90313188b1c7
func placementProblem(plan UiPlan, role, reference string) string {
	relative := !strings.HasPrefix(reference, "/")
	cleaned := path.Clean(reference)
	switch {
	case relative && strings.HasPrefix(cleaned, uiArtifactsDir+"/"):
		return ""
	case role != "expected" || plan.Baselines != "committed":
		return "generated media must lie under " + uiArtifactsDir + "/"
	case relative && strings.HasPrefix(cleaned, path.Clean(plan.BaselineDir)+"/"):
		return ""
	}
	return "an expected image must lie under " + uiArtifactsDir + "/ or the baselineDir " + plan.BaselineDir
}

// comparisonFindings compares a result with the approved inventory, the
// planned design and environment, and reports a provider mismatch.
func comparisonFindings(context uiJudgeContext, entry UiResultEntry) []UiFinding {
	findings := make([]UiFinding, 0)
	if entry.InventoryDigest != context.inventoryDigest {
		findings = append(findings, UiFinding{
			"UI_RESULT_INVENTORY_MISMATCH",
			fmt.Sprintf("%s reports inventory %s, not the approved %s", entry.Capture,
				choose(entry.InventoryDigest != "", entry.InventoryDigest, "none"), context.inventoryDigest),
		})
	}
	if entry.DesignDigest != context.scope.Design.Digest {
		findings = append(findings, UiFinding{
			"UI_RESULT_DESIGN_MISMATCH",
			fmt.Sprintf("%s reports design %s, not the planned %s", entry.Capture,
				choose(entry.DesignDigest != "", entry.DesignDigest, "none"), context.scope.Design.Digest),
		})
	}
	variant, _ := context.scope.variant(context.capture.Variant)
	if difference := environmentDifference(context.scope.environment(variant), entry.Environment); difference != "" {
		findings = append(findings, UiFinding{
			"UI_RESULT_ENVIRONMENT_MISMATCH",
			fmt.Sprintf("%s ran with %s", entry.Capture, difference),
		})
	}
	if entry.Status == uiStatusMismatch {
		diff := "no diff"
		if entry.Diff != nil {
			diff = "diff " + entry.Diff.Ref
		}
		findings = append(findings, UiFinding{
			"UI_RESULT_MISMATCHED",
			fmt.Sprintf("The provider reports a visual difference for %s (%s)", entry.Capture, diff),
		})
	}
	return findings
}

// environmentDifference names every planned environment value the observed
// environment does not match, or returns "". The platform is observed only.
func environmentDifference(planned, observed UiEnvironment) string {
	differences := make([]string, 0)
	for _, field := range []struct{ name, planned, observed string }{
		{"target", planned.Target, observed.Target},
		{"theme", planned.Theme, observed.Theme},
		{"device", planned.Device, observed.Device},
		{"locale", planned.Locale, observed.Locale},
		{"fixture", planned.Fixture, observed.Fixture},
		{"platform", planned.Platform, observed.Platform},
	} {
		if field.planned != "" && field.planned != field.observed {
			differences = append(differences, fmt.Sprintf("%s %s instead of the planned %s", field.name,
				choose(field.observed != "", field.observed, "(none)"), field.planned))
		}
	}
	if planned.Viewport != nil && viewportText(planned.Viewport) != viewportText(observed.Viewport) {
		differences = append(differences, fmt.Sprintf("viewport %s instead of the planned %s",
			viewportText(observed.Viewport), viewportText(planned.Viewport)))
	}
	return strings.Join(differences, ", ")
}

// viewportText renders a viewport as WIDTHxHEIGHT@SCALE, with scale 1 when
// none is given.
func viewportText(viewport *UiViewport) string {
	if viewport == nil {
		return "(none)"
	}
	scale := viewport.Scale
	if scale == 0 {
		scale = 1
	}
	return fmt.Sprintf("%dx%d@%g", viewport.Width, viewport.Height, scale)
}

// uiResultsPathOf is the stored results file of captures or of previews.
func uiResultsPathOf(preview bool) string {
	if preview {
		return uiPreviewResultsPath
	}
	return uiResultsPath
}

// readUIResultsFile reads stored capture results by capture identity from
// the results file at path.
func readUIResultsFile(repo repoFiles, root, path string) map[string]UiStoredCapture {
	results := make(map[string]UiStoredCapture)
	var file UiResultsFile
	if !readJSONFrom(repo, filepath.Join(root, filepath.FromSlash(path)), &file) {
		return results
	}
	for _, capture := range file.Captures {
		results[capture.Capture] = capture
	}
	return results
}

// writeUIResultsFile merges captures into the results file at path, keeping
// every other capture, and writes them sorted by capture identity.
func writeUIResultsFile(root, path string, captures []UiStoredCapture) error {
	results := readUIResultsFile(diskFiles{}, root, path)
	for _, capture := range captures {
		results[capture.Capture] = capture
	}
	file := UiResultsFile{SchemaVersion: uiResultVersion, Captures: make([]UiStoredCapture, 0, len(results))}
	for _, capture := range results {
		file.Captures = append(file.Captures, capture)
	}
	sort.Slice(file.Captures, func(i, j int) bool { return file.Captures[i].Capture < file.Captures[j].Capture })
	return writeJSON(filepath.Join(root, filepath.FromSlash(path)), file)
}

// uiStateRank orders capture states by severity, most severe first.
func uiStateRank(state string) int {
	for index, candidate := range uiCaptureStates {
		if candidate == state {
			return index
		}
	}
	return len(uiCaptureStates)
}

// foldUIStates returns the most severe state, or passed for no states.
func foldUIStates(states []string) string {
	verdict := "passed"
	for _, state := range states {
		if uiStateRank(state) < uiStateRank(verdict) {
			verdict = state
		}
	}
	return verdict
}
