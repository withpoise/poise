package stele

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"
)

const (
	uiPlanFile       = "ui-verification-plan.json"
	uiInventoriesDir = "ui-inventories"
	uiPlanVersion    = 1
)

var (
	uiScopeKinds   = []string{"flow", "surface-set", "component-set"}
	uiCaptureKinds = []string{"render", "recording", "accessibility", "interaction"}
	uiPlatforms    = []string{"web", "ios", "android"}
	uiBaselines    = []string{"generated", "committed"}
	// uiIdentityPattern is the form of a UI scope identity.
	uiIdentityPattern = regexp.MustCompile(`^ui\.[a-z0-9]+\.[a-f0-9]{12}$`)
	// uiKeyPattern is the form of variant and member keys.
	uiKeyPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)
	// behaviorIdentityPattern is the form of a requirement or scenario ID.
	behaviorIdentityPattern = regexp.MustCompile(`^(req|scn)\.([a-z0-9]+)\.[a-f0-9]{12}$`)
)

// UiLinks ties a UI scope to the behavior it presents.
type UiLinks struct {
	Requirements     []string `json:"requirements,omitempty"`
	Scenarios        []string `json:"scenarios,omitempty"`
	BehaviorEvidence []string `json:"behaviorEvidence,omitempty"`
}

// UiDesign is the design collection or flow source of a scope. Preview is an
// optional local image for review and is not part of the mapping.
type UiDesign struct {
	Provider string `json:"provider"`
	Locator  string `json:"locator"`
	Selector string `json:"selector,omitempty"`
	Digest   string `json:"digest"`
	Preview  string `json:"preview,omitempty"`
}

// UiEntrypoint is the opaque runtime locator an adapter needs.
type UiEntrypoint struct {
	Kind string `json:"kind"`
	Ref  string `json:"ref"`
}

// UiViewport is a viewport size and scale.
type UiViewport struct {
	Width  int     `json:"width"`
	Height int     `json:"height"`
	Scale  float64 `json:"scale,omitempty"`
}

// UiEnvironment is the capture environment of a variant: the scope's
// defaults with the variant's overrides and the scope target. Platform may
// be planned explicitly; results report the platform the provider used.
type UiEnvironment struct {
	Target   string      `json:"target,omitempty"`
	Theme    string      `json:"theme,omitempty"`
	Viewport *UiViewport `json:"viewport,omitempty"`
	Device   string      `json:"device,omitempty"`
	Locale   string      `json:"locale,omitempty"`
	Fixture  string      `json:"fixture,omitempty"`
	Platform string      `json:"platform,omitempty"`
}

// UiDefaults are the environment values every variant inherits.
type UiDefaults struct {
	Theme    string      `json:"theme,omitempty"`
	Viewport *UiViewport `json:"viewport,omitempty"`
	Device   string      `json:"device,omitempty"`
	Locale   string      `json:"locale,omitempty"`
	Fixture  string      `json:"fixture,omitempty"`
	Platform string      `json:"platform,omitempty"`
}

// UiVariant is one planned environment of a scope.
type UiVariant struct {
	Key      string      `json:"key"`
	Theme    string      `json:"theme,omitempty"`
	Viewport *UiViewport `json:"viewport,omitempty"`
	Device   string      `json:"device,omitempty"`
	Locale   string      `json:"locale,omitempty"`
	Fixture  string      `json:"fixture,omitempty"`
	Platform string      `json:"platform,omitempty"`
}

// UiApproval records the human approval of a UI mapping and its inventory.
type UiApproval struct {
	Approver        string `json:"approver"`
	Date            string `json:"date"`
	Digest          string `json:"digest"`
	InventoryDigest string `json:"inventoryDigest"`
	Via             string `json:"via"`
	Revision        string `json:"revision,omitempty"`
	// Login is the remote identity of an approval made through a remote
	// host request.
	Login string `json:"login,omitempty"`
}

// UiDesignCoveragePolicy is a scope's design coverage policy: whether a
// variant without a design is a finding, for the scope and per variant.
type UiDesignCoveragePolicy struct {
	Missing  string            `json:"missing,omitempty"`
	Variants map[string]string `json:"variants,omitempty"`
}

// UiScope is one high-level UI verification scope: a flow, a surface set,
// or a component set.
type UiScope struct {
	ID             string                  `json:"id,omitempty"`
	Kind           string                  `json:"kind"`
	Links          UiLinks                 `json:"links"`
	Title          string                  `json:"title,omitempty"`
	Design         UiDesign                `json:"design"`
	Entrypoint     UiEntrypoint            `json:"entrypoint"`
	Target         string                  `json:"target,omitempty"`
	Defaults       *UiDefaults             `json:"defaults,omitempty"`
	Variants       []UiVariant             `json:"variants"`
	DesignCoverage *UiDesignCoveragePolicy `json:"designCoverage,omitempty"`
	Approval       *UiApproval             `json:"approval,omitempty"`
	extra          uiScopeExtras           // not serialized
}

// uiScopeExtras is what loading learns about a scope beyond its fields.
type uiScopeExtras struct {
	// line is the scope's line in its plan, and invalid tells whether its
	// fields broke the grammar.
	line    int
	invalid bool
}

// UiPlan is a ui-verification-plan.json file.
type UiPlan struct {
	SchemaVersion int       `json:"schemaVersion"`
	ChangeID      string    `json:"changeId"`
	Baselines     string    `json:"baselines,omitempty"`
	BaselineDir   string    `json:"baselineDir,omitempty"`
	Scopes        []UiScope `json:"scopes"`
}

// uiPlanHeader is the plan with its scopes kept raw, so each scope decodes
// and reports on its own.
type uiPlanHeader struct {
	SchemaVersion int               `json:"schemaVersion"`
	ChangeID      string            `json:"changeId"`
	Baselines     string            `json:"baselines,omitempty"`
	BaselineDir   string            `json:"baselineDir,omitempty"`
	Scopes        []json.RawMessage `json:"scopes"`
}

// decodeStrict decodes JSON and rejects unknown fields and trailing data.
func decodeStrict(content []byte, target any) error {
	decoder := json.NewDecoder(bytes.NewReader(content))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	if decoder.More() {
		return fmt.Errorf("unexpected data after the JSON value")
	}
	return nil
}

// jsonProblem shortens a decoding error for a finding.
func jsonProblem(err error) string {
	return strings.TrimPrefix(err.Error(), "json: ")
}

// parseUIPlan strictly decodes a UI plan. It returns the plan with every
// scope that decoded, and a finding for every problem: an unsupported schema
// version, a malformed file, and each malformed scope with its field.
//
// @implements req.uiverification.e6c41d679531
func parseUIPlan(content []byte, source string) (UiPlan, []Diagnostic) {
	report := func(code, identity, message string, line int) Diagnostic {
		return diagnostic(code, "error", message, source, line, identity)
	}
	var header uiPlanHeader
	if err := decodeStrict(content, &header); err != nil {
		var version struct {
			SchemaVersion int `json:"schemaVersion"`
		}
		if json.Unmarshal(content, &version) == nil && version.SchemaVersion != uiPlanVersion {
			return UiPlan{}, []Diagnostic{unsupportedUIPlan(source, version.SchemaVersion)}
		}
		return UiPlan{}, []Diagnostic{report("UI_PLAN_INVALID", "",
			fmt.Sprintf("UI plan %s is invalid: %s.", source, jsonProblem(err)), 1)}
	}
	if header.SchemaVersion != uiPlanVersion {
		return UiPlan{}, []Diagnostic{unsupportedUIPlan(source, header.SchemaVersion)}
	}
	plan := UiPlan{
		SchemaVersion: header.SchemaVersion, ChangeID: header.ChangeID,
		Baselines: header.Baselines, BaselineDir: header.BaselineDir, Scopes: []UiScope{},
	}
	diagnostics := make([]Diagnostic, 0)
	for index, raw := range header.Scopes {
		var named struct {
			ID string `json:"id"`
		}
		_ = json.Unmarshal(raw, &named)
		line := uiLineOf(content, named.ID)
		label := choose(named.ID != "", named.ID, fmt.Sprintf("scope %d", index+1))
		var scope UiScope
		if err := decodeStrict(raw, &scope); err != nil {
			diagnostics = append(diagnostics, report("UI_PLAN_INVALID", named.ID,
				fmt.Sprintf("UI scope %s is invalid: %s.", label, jsonProblem(err)), line))
			continue
		}
		scope.extra.line = line
		if problem := uiScopeProblem(scope); problem != "" {
			scope.extra.invalid = true
			diagnostics = append(diagnostics, report("UI_PLAN_INVALID", scope.ID,
				fmt.Sprintf("UI scope %s is invalid: %s.", label, problem), line))
		}
		plan.Scopes = append(plan.Scopes, scope)
	}
	if problem := uiPlanProblem(plan); problem != "" {
		diagnostics = append(diagnostics, report("UI_PLAN_INVALID", "",
			fmt.Sprintf("UI plan %s is invalid: %s.", source, problem), 1))
	}
	return plan, diagnostics
}

func unsupportedUIPlan(source string, version int) Diagnostic {
	return diagnostic("UI_PLAN_UNSUPPORTED", "error",
		fmt.Sprintf("UI plan %s uses schema version %d; this release supports version %d.", source, version,
			uiPlanVersion),
		source, 1, "")
}

// uiLineOf returns the line of a scope's identity in its plan, or of the
// scopes list for a scope without one.
func uiLineOf(content []byte, identity string) int {
	text := string(content)
	offset := -1
	if identity != "" {
		offset = strings.Index(text, `"`+identity+`"`)
	}
	if offset < 0 {
		offset = max(strings.Index(text, `"scopes"`), 0)
	}
	return strings.Count(text[:offset], "\n") + 1
}

// uiPlanProblem explains a plan-level problem: the baseline policy and
// duplicate identities.
func uiPlanProblem(plan UiPlan) string {
	switch {
	case plan.Baselines != "" && !contains(uiBaselines, plan.Baselines):
		return fmt.Sprintf("baselines must be generated or committed, not %q", plan.Baselines)
	case plan.Baselines == "committed" && plan.BaselineDir == "":
		return "baselines committed needs a baselineDir"
	case plan.Baselines != "committed" && plan.BaselineDir != "":
		return "baselineDir needs baselines committed"
	}
	seen := make(map[string]bool)
	for _, scope := range plan.Scopes {
		if scope.ID != "" && seen[scope.ID] {
			return fmt.Sprintf("identity %s is used by two scopes", scope.ID)
		}
		seen[scope.ID] = true
	}
	return ""
}

// uiScopeProblem explains why a decoded scope breaks the plan grammar, or
// returns "".
func uiScopeProblem(scope UiScope) string {
	checks := []struct {
		failed  bool
		problem string
	}{
		{
			scope.ID != "" && !uiIdentityPattern.MatchString(scope.ID),
			fmt.Sprintf("field id %q is not a ui.<capability>.<12 hex> identity", scope.ID),
		},
		{
			!contains(uiScopeKinds, scope.Kind),
			fmt.Sprintf("field kind %q must be flow, surface-set, or component-set", scope.Kind),
		},
		{
			len(scope.Links.Requirements)+len(scope.Links.Scenarios) == 0,
			"field links must list at least one requirement or scenario",
		},
		{
			!uiTokenPattern.MatchString(scope.Design.Provider),
			fmt.Sprintf("field design.provider %q must be a lowercase token", scope.Design.Provider),
		},
		{strings.TrimSpace(scope.Design.Locator) == "", "field design.locator is empty"},
		{
			!uiDigestPattern.MatchString(scope.Design.Digest),
			fmt.Sprintf("field design.digest %q must be sha256:<64 lowercase hex>", scope.Design.Digest),
		},
		{
			!uiTokenPattern.MatchString(scope.Entrypoint.Kind),
			fmt.Sprintf("field entrypoint.kind %q must be a lowercase token", scope.Entrypoint.Kind),
		},
		{strings.TrimSpace(scope.Entrypoint.Ref) == "", "field entrypoint.ref is empty"},
		{
			scope.Target != "" && !targetNamePattern.MatchString(scope.Target),
			fmt.Sprintf("field target %q is not a target name", scope.Target),
		},
		{
			scope.Defaults != nil && scope.Defaults.Viewport != nil && scope.Defaults.Device != "",
			"field defaults sets both viewport and device",
		},
		{
			scope.Defaults != nil && scope.Defaults.Platform != "" && !contains(uiPlatforms, scope.Defaults.Platform),
			"field defaults.platform must be web, ios, or android",
		},
		{len(scope.Variants) == 0, "field variants must list at least one variant"},
	}
	for _, check := range checks {
		if check.failed {
			return check.problem
		}
	}
	if problem := uiLinksProblem(scope.Links); problem != "" {
		return problem
	}
	if problem := uiVariantsProblem(scope); problem != "" {
		return problem
	}
	if problem := uiCoveragePolicyProblem(scope); problem != "" {
		return problem
	}
	return uiApprovalProblem(scope.Approval)
}

// uiCoveragePolicyProblem checks a scope's design coverage policy: known
// values, and only variants the scope plans.
//
// @implements req.designcoverage.b9137b924c6e
func uiCoveragePolicyProblem(scope UiScope) string {
	policy := scope.DesignCoverage
	if policy == nil {
		return ""
	}
	if policy.Missing != "" && !contains(uiCoveragePolicies, policy.Missing) {
		return fmt.Sprintf("field designCoverage.missing must be required or optional, not %q", policy.Missing)
	}
	for _, variant := range sortedKeys(policy.Variants) {
		if _, planned := scope.variant(variant); !planned {
			return fmt.Sprintf("field designCoverage.variants names variant %q, which the scope does not plan", variant)
		}
		if value := policy.Variants[variant]; !contains(uiCoveragePolicies, value) {
			return fmt.Sprintf("field designCoverage.variants.%s must be required or optional, not %q", variant, value)
		}
	}
	return ""
}

func uiLinksProblem(links UiLinks) string {
	for _, id := range append(append([]string{}, links.Requirements...), links.Scenarios...) {
		if !behaviorIdentityPattern.MatchString(id) {
			return fmt.Sprintf("field links names %q, which is not a requirement or scenario ID", id)
		}
	}
	for _, id := range links.Requirements {
		if !strings.HasPrefix(id, "req.") {
			return fmt.Sprintf("field links.requirements names scenario %s", id)
		}
	}
	for _, id := range links.Scenarios {
		if !strings.HasPrefix(id, "scn.") {
			return fmt.Sprintf("field links.scenarios names requirement %s", id)
		}
	}
	for _, id := range links.BehaviorEvidence {
		if levelOf(id) == "" {
			return fmt.Sprintf("field links.behaviorEvidence names %q, which is not an evidence ID", id)
		}
	}
	return ""
}

func uiVariantsProblem(scope UiScope) string {
	seen := make(map[string]bool)
	for _, variant := range scope.Variants {
		switch {
		case variant.Platform != "" && !contains(uiPlatforms, variant.Platform):
			return fmt.Sprintf("variant %s field platform must be web, ios, or android", variant.Key)
		case !uiKeyPattern.MatchString(variant.Key):
			return fmt.Sprintf("variant key %q must use lowercase letters, digits, and hyphens", variant.Key)
		case seen[variant.Key]:
			return fmt.Sprintf("variant key %q is used twice", variant.Key)
		case variant.Viewport != nil && variant.Device != "":
			return fmt.Sprintf("variant %s sets both viewport and device", variant.Key)
		case variant.Viewport != nil && (variant.Viewport.Width <= 0 || variant.Viewport.Height <= 0 ||
			variant.Viewport.Scale < 0):
			return fmt.Sprintf("variant %s has a viewport without a positive width and height", variant.Key)
		}
		seen[variant.Key] = true
	}
	return ""
}

// uiApprovalProblem names what is wrong with a recorded UI approval: its
// approver, date, provenance, or digests.
//
// @implements req.uiverification.54c3d4cf9e98
func uiApprovalProblem(approval *UiApproval) string {
	if approval == nil {
		return ""
	}
	if approval.Approver == "" || approval.Date == "" || !knownOutsidePlan(approval.Via) ||
		!uiDigestPattern.MatchString(approval.Digest) || !uiDigestPattern.MatchString(approval.InventoryDigest) {
		return "field approval needs an approver, a date, via ui, cli, or agent-confirmed, a digest, and an " +
			"inventoryDigest"
	}
	return ""
}

// environment returns a variant's environment: the scope defaults with the
// variant's overrides and the scope's target. A variant's viewport replaces
// a default device and the other way around.
// @implements req.uiverification.4ec46d0ae456
func (scope UiScope) environment(variant UiVariant) UiEnvironment {
	environment := UiEnvironment{Target: scope.Target}
	if defaults := scope.Defaults; defaults != nil {
		environment.Theme, environment.Viewport, environment.Device = defaults.Theme, defaults.Viewport, defaults.Device
		environment.Locale, environment.Fixture = defaults.Locale, defaults.Fixture
		environment.Platform = defaults.Platform
	}
	override := func(field *string, value string) {
		if value != "" {
			*field = value
		}
	}
	override(&environment.Platform, variant.Platform)
	override(&environment.Theme, variant.Theme)
	override(&environment.Locale, variant.Locale)
	override(&environment.Fixture, variant.Fixture)
	if variant.Viewport != nil {
		environment.Viewport, environment.Device = variant.Viewport, ""
	}
	if variant.Device != "" {
		environment.Viewport, environment.Device = nil, variant.Device
	}
	return environment
}

// variant returns a scope's variant by key.
func (scope UiScope) variant(key string) (UiVariant, bool) {
	for _, variant := range scope.Variants {
		if variant.Key == key {
			return variant, true
		}
	}
	return UiVariant{}, false
}

// linkedBehavior lists a scope's linked requirement and scenario IDs.
func (scope UiScope) linkedBehavior() []string {
	return append(append([]string{}, scope.Links.Requirements...), scope.Links.Scenarios...)
}

// canonicalUIPlan orders the plan's scopes by identity, keeping scopes
// without one after them in their written order, and returns its bytes.
func canonicalUIPlan(plan UiPlan) []byte {
	sort.SliceStable(plan.Scopes, func(i, j int) bool {
		left, right := plan.Scopes[i].ID, plan.Scopes[j].ID
		if left == "" || right == "" {
			return left != "" && right == ""
		}
		return left < right
	})
	content, _ := MarshalDeterministic(plan)
	return content
}
