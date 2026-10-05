package stele

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

const (
	policyMaxRules = 20
	// Effective ratings of a plan.
	ratingHigh    = "high"
	ratingRoutine = "routine"
	ratingUnrated = "unrated"
	// uiNone and uiAllow are the values of a rule's ui field.
	uiNone  = "none"
	uiAllow = "allow"
)

// policyRulePattern is the form of a rule ID.
var policyRulePattern = regexp.MustCompile(`^[a-z][a-z0-9-]{0,62}$`)

// policyRatingNames lists the effective ratings in the order they are shown.
var policyRatingNames = []string{ratingHigh, ratingRoutine, ratingUnrated}

// policyProvenances are the provenances a ratings list may name.
var policyProvenances = []string{viaUI, viaCLI, viaAgentConfirmed, viaPolicy}

// specChangeKinds are the kinds of requirement change a rule may accept.
var specChangeKinds = []string{specChangeAdded, specChangeModified, specChangeRemoved, specChangeRenamed}

// policyRule is one explicit rule: a conjunction of conditions over the
// facts of a change.
type policyRule struct {
	ID                 string
	MaxScenarios       int
	MaxRequirements    *int
	RequirementChanges []string
	Levels             []string
	Targets            []string
	UI                 string
	Allow, Deny        []string
}

// policyConfig is the approvalPolicy object of stele.config.json, with the
// defaults applied.
type policyConfig struct {
	Version    int
	Classifier *advisoryConfig
	// Ratings lists, for each effective rating, the provenances that may
	// approve a plan with it.
	Ratings map[string][]string
	// ratingsWritten is whether the project wrote a ratings object.
	ratingsWritten bool
	// Rules is the explicit rules in file order, Never the capabilities no
	// agent or policy approval may touch.
	Rules []policyRule
	Never []string
	// Digest is the digest of the object as written, canonical in its member
	// order.
	Digest string
}

// rawPolicy is the strict shape of the approvalPolicy object.
type rawPolicy struct {
	Version    json.RawMessage     `json:"version"`
	Classifier json.RawMessage     `json:"classifier"`
	Ratings    map[string][]string `json:"ratings"`
	Rules      []rawPolicyRule     `json:"rules"`
	Never      *struct {
		Capabilities []string `json:"capabilities"`
	} `json:"never"`
}

type rawPolicyRule struct {
	ID                 *string   `json:"id"`
	MaxScenarios       *int      `json:"maxScenarios"`
	MaxRequirements    *int      `json:"maxRequirements"`
	RequirementChanges *[]string `json:"requirementChanges"`
	Levels             *[]string `json:"levels"`
	UI                 *string   `json:"ui"`
	Capabilities       *struct {
		Allow []string `json:"allow"`
		Deny  []string `json:"deny"`
	} `json:"capabilities"`
	Targets *[]string `json:"targets"`
}

// parsePolicyConfig strictly decodes the approvalPolicy object, or returns
// nil for a project without one. Every error names the field.
//
// @implements req.approvalpolicy.44ba58861d8d
func parsePolicyConfig(raw json.RawMessage) (*policyConfig, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	config, err := decodePolicyConfig(raw)
	if err != nil {
		return nil, fmt.Errorf("invalid approvalPolicy in stele.config.json: %w", err)
	}
	return config, nil
}

func decodePolicyConfig(raw json.RawMessage) (*policyConfig, error) {
	var decoded rawPolicy
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&decoded); err != nil {
		return nil, err
	}
	config := &policyConfig{Ratings: defaultPolicyRatings()}
	version, err := decodedVersion(decoded.Version)
	if err != nil {
		return nil, err
	}
	config.Version = version
	if len(decoded.Classifier) > 0 {
		classifier, err := parseCommandConfig(decoded.Classifier)
		if err != nil {
			return nil, fmt.Errorf("classifier: %w", err)
		}
		config.Classifier = &classifier
	}
	if err := applyPolicyRatings(config, decoded.Ratings); err != nil {
		return nil, err
	}
	config.ratingsWritten = decoded.Ratings != nil
	if config.Rules, err = convertPolicyRules(decoded.Rules); err != nil {
		return nil, err
	}
	if decoded.Never != nil {
		if config.Never, err = policyCapabilityPaths(decoded.Never.Capabilities, "never.capabilities"); err != nil {
			return nil, err
		}
	}
	// The raw object always decodes into any: it was decoded above.
	var canonical any
	_ = json.Unmarshal(raw, &canonical)
	content, _ := json.Marshal(canonical)
	config.Digest = contentDigest(content)
	return config, nil
}

// decodedVersion reads the required positive integer version.
func decodedVersion(written json.RawMessage) (int, error) {
	if len(written) == 0 {
		return 0, errors.New("version is required")
	}
	version, err := strconv.Atoi(string(written))
	if err != nil || version < 1 {
		return 0, errors.New("version must be a positive integer")
	}
	return version, nil
}

// defaultPolicyRatings are the safe defaults: a person for high and unrated,
// and a person or an agent's confirmation for routine; policy never.
func defaultPolicyRatings() map[string][]string {
	return map[string][]string{
		ratingHigh:    {viaUI, viaCLI},
		ratingRoutine: {viaUI, viaCLI, viaAgentConfirmed},
		ratingUnrated: {viaUI, viaCLI},
	}
}

// applyPolicyRatings replaces the defaults with the lists a project wrote.
func applyPolicyRatings(config *policyConfig, written map[string][]string) error {
	for _, name := range slices.Sorted(maps.Keys(written)) {
		if !slices.Contains(policyRatingNames, name) {
			return fmt.Errorf("ratings.%s is not a rating; use high, routine, or unrated", name)
		}
		list := written[name]
		for _, via := range list {
			if !slices.Contains(policyProvenances, via) {
				return fmt.Errorf("ratings.%s lists %q; use ui, cli, agent-confirmed, or policy", name, via)
			}
		}
		if !slices.Contains(list, viaUI) || !slices.Contains(list, viaCLI) {
			return fmt.Errorf("ratings.%s must list ui and cli, because a person must always be able to approve", name)
		}
		if len(slices.Compact(slices.Sorted(slices.Values(list)))) != len(list) {
			return fmt.Errorf("ratings.%s lists a provenance twice", name)
		}
		config.Ratings[name] = slices.Clone(list)
	}
	return nil
}

// policyCapabilityPaths validates a list of capability paths.
func policyCapabilityPaths(paths []string, field string) ([]string, error) {
	for _, path := range paths {
		if path == "" || strings.HasPrefix(path, "/") || strings.HasSuffix(path, "/") ||
			strings.Contains(path, "//") || strings.TrimSpace(path) != path {
			return nil, fmt.Errorf("%s names %q, which is not a capability path", field, path)
		}
	}
	return slices.Clone(paths), nil
}

// convertPolicyRules validates the rules and applies their defaults.
func convertPolicyRules(written []rawPolicyRule) ([]policyRule, error) {
	if len(written) > policyMaxRules {
		return nil, fmt.Errorf("rules holds %d rules; at most %d are allowed", len(written), policyMaxRules)
	}
	rules := make([]policyRule, 0, len(written))
	seen := map[string]bool{}
	for index, raw := range written {
		rule, err := convertPolicyRule(raw, fmt.Sprintf("rules[%d]", index))
		if err != nil {
			return nil, err
		}
		if seen[rule.ID] {
			return nil, fmt.Errorf("rules[%d].id %q is used by another rule", index, rule.ID)
		}
		seen[rule.ID] = true
		rules = append(rules, rule)
	}
	return rules, nil
}

// convertPolicyRule validates one rule and applies its defaults.
func convertPolicyRule(raw rawPolicyRule, field string) (policyRule, error) {
	rule := policyRule{RequirementChanges: []string{specChangeAdded}, UI: uiNone}
	switch {
	case raw.ID == nil || !policyRulePattern.MatchString(*raw.ID):
		return rule,
			fmt.Errorf("%s.id must be 1 to 63 lower-case letters, digits, and hyphens that starts with a letter",
				field)
	case raw.MaxScenarios == nil || *raw.MaxScenarios < 1:
		return rule, fmt.Errorf("%s.maxScenarios is required and must be a positive integer", field)
	case raw.MaxRequirements != nil && *raw.MaxRequirements < 1:
		return rule, fmt.Errorf("%s.maxRequirements must be a positive integer", field)
	case raw.UI != nil && *raw.UI != uiNone && *raw.UI != uiAllow:
		return rule, fmt.Errorf("%s.ui must be %q or %q", field, uiNone, uiAllow)
	}
	rule.ID, rule.MaxScenarios, rule.MaxRequirements = *raw.ID, *raw.MaxScenarios, raw.MaxRequirements
	if raw.UI != nil {
		rule.UI = *raw.UI
	}
	if raw.RequirementChanges != nil {
		if err := knownNames(*raw.RequirementChanges, specChangeKinds, field+".requirementChanges"); err != nil {
			return rule, err
		}
		rule.RequirementChanges = slices.Clone(*raw.RequirementChanges)
	}
	if raw.Levels != nil {
		if err := knownNames(*raw.Levels, evidenceLevels, field+".levels"); err != nil {
			return rule, err
		}
		rule.Levels = slices.Clone(*raw.Levels)
	}
	if raw.Targets != nil {
		if err := knownNames(*raw.Targets, nil, field+".targets"); err != nil {
			return rule, err
		}
		rule.Targets = slices.Clone(*raw.Targets)
	}
	return rule, convertRuleCapabilities(raw, &rule, field)
}

// convertRuleCapabilities reads the allow and deny lists of a rule.
func convertRuleCapabilities(raw rawPolicyRule, rule *policyRule, field string) error {
	if raw.Capabilities == nil {
		return nil
	}
	var err error
	if rule.Allow, err = policyCapabilityPaths(raw.Capabilities.Allow, field+".capabilities.allow"); err != nil {
		return err
	}
	rule.Deny, err = policyCapabilityPaths(raw.Capabilities.Deny, field+".capabilities.deny")
	return err
}

// knownNames checks that names are non-empty and, when known is given, drawn
// from it.
func knownNames(names, known []string, field string) error {
	for _, name := range names {
		if strings.TrimSpace(name) == "" || (known != nil && !slices.Contains(known, name)) {
			return fmt.Errorf("%s names %q, which is not understood", field, name)
		}
	}
	return nil
}

// projectPolicy reads the approvalPolicy of a project through its repository
// files: nil without one, and for a configuration that cannot be read, which
// the commands report when they read the configuration.
func projectPolicy(files repoFiles, root string) *policyConfig {
	config, err := readConfigFrom(files, root)
	if err != nil {
		return nil
	}
	policy, _ := parsePolicyConfig(config.ApprovalPolicy) // readConfigFrom validated it.
	return policy
}

// ratingProvenances lists the provenances that may approve a plan with a
// rating.
func (config *policyConfig) ratingProvenances(rating string) []string {
	return config.Ratings[rating]
}
