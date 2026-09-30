package stele

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
)

// LanguageAdapterConfig is one entry of the languages object of
// stele.config.json: a command that adds or replaces an adapter, the
// extensions it is narrowed to, and whether it is enabled.
type LanguageAdapterConfig struct {
	Command    []string `json:"command,omitempty"`
	Extensions []string `json:"extensions,omitempty"`
	Enabled    *bool    `json:"enabled,omitempty"`
}

// enabled reports whether the entry leaves its adapter on.
func (config LanguageAdapterConfig) enabled() bool {
	return config.Enabled == nil || *config.Enabled
}

// parseLanguagesConfig strictly decodes the languages object. Any problem
// names the entry, so every command stops before it runs.
//
// @implements req.languageadapters.74c16777e2e5
func parseLanguagesConfig(raw json.RawMessage) (map[string]LanguageAdapterConfig, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	var entries map[string]json.RawMessage
	if err := json.Unmarshal(raw, &entries); err != nil || entries == nil {
		return nil, languagesConfigError("languages must be an object that maps adapter names to entries")
	}
	builtIn := builtInLanguageAdapters()
	configs := make(map[string]LanguageAdapterConfig, len(entries))
	for _, name := range slices.Sorted(maps.Keys(entries)) {
		config, problem := decodeLanguageAdapterConfig(entries[name])
		if problem == "" {
			_, known := builtIn[name]
			problem = languageAdapterConfigProblem(name, config, known)
		}
		if problem != "" {
			return nil, languagesConfigError(fmt.Sprintf("languages.%s: %s", name, problem))
		}
		configs[name] = config
	}
	return configs, nil
}

func languagesConfigError(problem string) error {
	return fmt.Errorf("invalid languages in stele.config.json: %s", problem)
}

// decodeLanguageAdapterConfig reads one entry, rejecting unknown keys and
// values of the wrong type.
func decodeLanguageAdapterConfig(raw json.RawMessage) (LanguageAdapterConfig, string) {
	var config LanguageAdapterConfig
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&config); err != nil {
		return config, strings.TrimPrefix(err.Error(), "json: ")
	}
	return config, ""
}

// languageAdapterConfigProblem explains why a decoded entry is invalid, or
// returns "".
func languageAdapterConfigProblem(name string, config LanguageAdapterConfig, builtIn bool) string {
	switch {
	case !languageAdapterNamePattern.MatchString(name):
		return "an adapter name consists of lowercase letters, digits, '.', '_', and '-', " +
			"and starts with a letter or digit"
	case config.Command == nil && !builtIn:
		return "command is required for an adapter that is not built in"
	case config.Command != nil && len(config.Command) == 0:
		return "command must list the program and its arguments"
	case slices.Contains(config.Command, ""):
		return "command must not contain an empty string"
	case config.Extensions != nil && len(config.Extensions) == 0:
		return "extensions must list at least one extension"
	}
	for index, extension := range config.Extensions {
		switch {
		case !languageExtensionPattern.MatchString(extension):
			return fmt.Sprintf("extension %q must be lowercase and start with '.'", extension)
		case slices.Contains(config.Extensions[:index], extension):
			return fmt.Sprintf("extension %q is listed twice", extension)
		}
	}
	return ""
}
