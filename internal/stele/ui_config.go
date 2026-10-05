package stele

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/url"
	"sort"
	"strings"
)

// uiFileProvider is the built-in design provider for workspace files. It is
// always available and never configured.
const uiFileProvider = "file"

// UiProviderConfig is one declared design provider: the URL prefixes its
// locators must start with.
type UiProviderConfig struct {
	AllowedPrefixes []string `json:"allowedPrefixes"`
}

// UiAdapterConfig names the external adapter command as an argument list,
// run without a shell.
type UiAdapterConfig struct {
	Command []string `json:"command"`
	// Targets name another program for a target, which receives the requests
	// that name it.
	Targets map[string]UiTargetCommand `json:"targets,omitempty"`
}

// UiTargetCommand is the program of one target: an argument list run without
// a shell.
type UiTargetCommand struct {
	Command []string `json:"command"`
}

// UiLimits bounds the media metadata a result manifest may declare. Zero
// fields take the defaults.
type UiLimits struct {
	ImageBytes     int64 `json:"imageBytes,omitempty"`
	RecordingBytes int64 `json:"recordingBytes,omitempty"`
	RecordingMs    int64 `json:"recordingMs,omitempty"`
	ImagePixels    int64 `json:"imagePixels,omitempty"`
	Captures       int64 `json:"captures,omitempty"`
}

// UiDesignCoverageConfig is the project's design coverage policy: whether a
// variant without a design is a finding.
type UiDesignCoverageConfig struct {
	Missing string `json:"missing,omitempty"`
}

// UiReplayConfig names the flow runner that `stele ui map replay` runs, as an
// argument list run without a shell.
type UiReplayConfig struct {
	Command []string `json:"command"`
	// Targets name another flow runner for a target.
	Targets map[string]UiTargetCommand `json:"targets,omitempty"`
}

// UiConfig is the optional ui object of stele.config.json.
type UiConfig struct {
	Providers      map[string]UiProviderConfig `json:"providers,omitempty"`
	Adapter        *UiAdapterConfig            `json:"adapter,omitempty"`
	Limits         *UiLimits                   `json:"limits,omitempty"`
	DesignCoverage *UiDesignCoverageConfig     `json:"designCoverage,omitempty"`
	Apps           *UiAppsConfig               `json:"apps,omitempty"`
	Replay         *UiReplayConfig             `json:"replay,omitempty"`
}

// uiCoveragePolicies are the design coverage policy values.
var uiCoveragePolicies = []string{"required", "optional"}

// uiDefaultLimits are the media bounds without configuration, and
// uiHardLimits the largest values a project may configure.
var (
	uiDefaultLimits = UiLimits{
		ImageBytes: 20_000_000, RecordingBytes: 200_000_000, RecordingMs: 120_000,
		ImagePixels: 16_384, Captures: 1_000,
	}
	uiHardLimits = UiLimits{
		ImageBytes: 100_000_000, RecordingBytes: 2_000_000_000, RecordingMs: 3_600_000,
		ImagePixels: 65_535, Captures: 100_000,
	}
)

// uiTokenPattern is the form of opaque provider, kind, and entrypoint tokens.
var uiTokenPattern = targetNamePattern

// parseUIConfig strictly decodes the ui object of stele.config.json. A
// malformed object stops every command before it runs.
//
// @implements req.uiverification.47104febc6fc
func parseUIConfig(raw json.RawMessage, targets *projectTargets) (*UiConfig, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	var config UiConfig
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&config); err != nil {
		return nil, uiConfigError(strings.TrimPrefix(err.Error(), "json: "))
	}
	if problem := uiConfigProblem(config, targets); problem != "" {
		return nil, uiConfigError(problem)
	}
	return &config, nil
}

func uiConfigError(problem string) error {
	return fmt.Errorf("invalid ui object in stele.config.json: %s", problem)
}

// uiConfigProblem explains why a decoded ui object is invalid, or returns "".
func uiConfigProblem(config UiConfig, targets *projectTargets) string {
	names := make([]string, 0, len(config.Providers))
	for name := range config.Providers {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		if problem := uiProviderProblem(name, config.Providers[name]); problem != "" {
			return problem
		}
	}
	if adapter := config.Adapter; adapter != nil {
		if problem := uiProgramProblem("adapter", adapter.Command, adapter.Targets, targets); problem != "" {
			return problem
		}
	}
	if coverage := config.DesignCoverage; coverage != nil && coverage.Missing != "" &&
		!contains(uiCoveragePolicies, coverage.Missing) {
		return fmt.Sprintf("ui.designCoverage.missing must be required or optional, not %q", coverage.Missing)
	}
	if replay := config.Replay; replay != nil {
		if problem := uiProgramProblem("replay", replay.Command, replay.Targets, targets); problem != "" {
			return problem
		}
	}
	if config.Apps != nil {
		if problem := appsConfigProblem(*config.Apps, targets); problem != "" {
			return problem
		}
	}
	if config.Limits != nil {
		return uiLimitsProblem(*config.Limits)
	}
	return ""
}

// uiProgramProblem explains why the program of ui.adapter or ui.replay is
// invalid, or returns "": the single command lists a program, unless the
// object names a program for targets instead, and each target entry names a
// configured target and lists a program.
//
// @implements req.appmap.493fb91589ef
func uiProgramProblem(object string, command []string, perTarget map[string]UiTargetCommand,
	targets *projectTargets,
) string {
	if len(command) == 0 && len(perTarget) == 0 || len(command) > 0 && strings.TrimSpace(command[0]) == "" {
		return object + ".command must list the program and its arguments"
	}
	names := make([]string, 0, len(perTarget))
	for name := range perTarget {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		entry := fmt.Sprintf("%s.targets.%s", object, name)
		switch {
		case !targets.configured(name):
			return fmt.Sprintf("%s names a target that stele.config.json does not configure (configured targets: %s)",
				entry, targets.list())
		case len(perTarget[name].Command) == 0 || strings.TrimSpace(perTarget[name].Command[0]) == "":
			return entry + ".command must list the program and its arguments"
		}
	}
	return ""
}

func uiProviderProblem(name string, provider UiProviderConfig) string {
	switch {
	case !uiTokenPattern.MatchString(name):
		return fmt.Sprintf("provider %q: a provider name is a lowercase letter followed by lowercase letters, "+
			"digits, or hyphens", name)
	case name == uiFileProvider:
		return "provider \"file\" is built in and cannot be configured"
	case len(provider.AllowedPrefixes) == 0:
		return fmt.Sprintf("provider %q: allowedPrefixes must list at least one URL prefix", name)
	}
	for _, prefix := range provider.AllowedPrefixes {
		parsed, err := url.Parse(prefix)
		if err != nil || (parsed.Scheme != "https" && parsed.Scheme != "http") || parsed.Host == "" ||
			parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
			return fmt.Sprintf("provider %q: allowed prefix %q must be an http or https URL with a host and "+
				"without user information, query, or fragment", name, prefix)
		}
	}
	return ""
}

func uiLimitsProblem(limits UiLimits) string {
	for _, limit := range []struct {
		name         string
		value, bound int64
	}{
		{"imageBytes", limits.ImageBytes, uiHardLimits.ImageBytes},
		{"recordingBytes", limits.RecordingBytes, uiHardLimits.RecordingBytes},
		{"recordingMs", limits.RecordingMs, uiHardLimits.RecordingMs},
		{"imagePixels", limits.ImagePixels, uiHardLimits.ImagePixels},
		{"captures", limits.Captures, uiHardLimits.Captures},
	} {
		if limit.value < 0 || limit.value > limit.bound {
			return fmt.Sprintf("limits.%s must be between 1 and %d", limit.name, limit.bound)
		}
	}
	return ""
}

// limits returns the effective media bounds: configured values over the
// defaults.
func (config *UiConfig) limits() UiLimits {
	limits := uiDefaultLimits
	if config == nil || config.Limits == nil {
		return limits
	}
	pick := func(configured, fallback int64) int64 {
		if configured > 0 {
			return configured
		}
		return fallback
	}
	configured := *config.Limits
	return UiLimits{
		ImageBytes:     pick(configured.ImageBytes, limits.ImageBytes),
		RecordingBytes: pick(configured.RecordingBytes, limits.RecordingBytes),
		RecordingMs:    pick(configured.RecordingMs, limits.RecordingMs),
		ImagePixels:    pick(configured.ImagePixels, limits.ImagePixels),
		Captures:       pick(configured.Captures, limits.Captures),
	}
}

// command returns the configured adapter command, or nil.
func (config *UiConfig) command() []string {
	if config == nil || config.Adapter == nil {
		return nil
	}
	return config.Adapter.Command
}

// targetCommand returns the adapter command that serves a target: the
// target's own program, else the single command.
func (config *UiConfig) targetCommand(target string) []string {
	if config != nil && config.Adapter != nil {
		if own, found := config.Adapter.Targets[target]; found {
			return own.Command
		}
	}
	return config.command()
}

// appsConfig returns the ui.apps object, or nil.
func (config *UiConfig) appsConfig() *UiAppsConfig {
	if config == nil {
		return nil
	}
	return config.Apps
}

// replayCommand returns the configured flow runner command, or nil.
func (config *UiConfig) replayCommand() []string {
	if config == nil || config.Replay == nil {
		return nil
	}
	return config.Replay.Command
}

// targetReplayCommand returns the flow runner that serves a target: the
// target's own program, else the single command.
func (config *UiConfig) targetReplayCommand(target string) []string {
	if config != nil && config.Replay != nil {
		if own, found := config.Replay.Targets[target]; found {
			return own.Command
		}
	}
	return config.replayCommand()
}

// provider returns a declared provider.
func (config *UiConfig) provider(name string) (UiProviderConfig, bool) {
	if config == nil {
		return UiProviderConfig{}, false
	}
	provider, declared := config.Providers[name]
	return provider, declared
}

// designCoverageMissing returns the project's design coverage policy, or "".
func (config *UiConfig) designCoverageMissing() string {
	if config == nil || config.DesignCoverage == nil {
		return ""
	}
	return config.DesignCoverage.Missing
}
