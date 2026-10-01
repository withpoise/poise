package stele

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"
)

// Source adapter kinds of the source registry.
const (
	sourceAdapterGit      = "git"
	sourceAdapterCommand  = "command"
	sourceAdapterMCP      = "mcp"
	sourceAdapterRecorded = "recorded"
)

// Values of requireSources.
const (
	requireSourcesOff   = "off"
	requireSourcesWarn  = "warn"
	requireSourcesError = "error"
)

// sourceDefaultTimeout is how long an adapter may take for one request.
const sourceDefaultTimeout = 60 * time.Second

var (
	gitRevisionPattern = regexp.MustCompile(`^(?:[0-9a-f]{40}|[0-9a-f]{64})$`)
	environmentName    = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
)

// sourceFields are the fields each adapter kind accepts besides title,
// adapter, and excerpt.
var sourceFields = map[string][]string{
	sourceAdapterGit:      {"repository", "revision", "browse"},
	sourceAdapterCommand:  {"command", "timeout", "options"},
	sourceAdapterMCP:      {"command", "timeout", "server", "tool", "arguments", "result"},
	sourceAdapterRecorded: {},
}

// sourceConfig is one source of the registry.
type sourceConfig struct {
	Name string
	// Title is the display name snapshots show beside the source name.
	Title string
	// Adapter is the adapter kind, empty for a source whose references are
	// attribution only.
	Adapter string
	// Excerpt tells whether the lock stores excerpt text for the source.
	Excerpt bool
	// Repository, Revision, and Browse configure a git source.
	Repository string
	Revision   string
	Browse     string
	// Command and Timeout start a command or mcp source's adapter, and
	// Options is the resolve request's options object.
	Command []string
	Timeout time.Duration
	Options json.RawMessage
}

// remote reports whether a git source's repository is a URL.
func (source sourceConfig) remote() bool {
	return strings.Contains(source.Repository, "://")
}

// sourceRegistry is the parsed sources object and requireSources policy.
type sourceRegistry struct {
	sources map[string]sourceConfig
	require string
}

// names lists the configured source names in order.
func (registry *sourceRegistry) names() []string {
	names := make([]string, 0, len(registry.sources))
	for name := range registry.sources {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// inUse reports whether a reference is in use for the lock: its resolve part
// is a locator of a configured source with an adapter.
func (registry *sourceRegistry) inUse(reference SourceRef) bool {
	return reference.Locator != "" && registry.sources[reference.Source].Adapter != ""
}

// sourceConfigError names the source and field of an invalid configuration.
func sourceConfigError(name, field, problem string) error {
	return fmt.Errorf("invalid stele.config.json: source %q, field %q: %s", name, field, problem)
}

// parseSourceRegistry validates the sources object and requireSources of
// stele.config.json.
//
// @implements req.specsources.9e29afe95214
// @implements req.specsources.577310ca31fc
func parseSourceRegistry(raw json.RawMessage, require string) (*sourceRegistry, error) {
	registry := &sourceRegistry{sources: map[string]sourceConfig{}, require: require}
	switch require {
	case "":
		registry.require = requireSourcesOff
	case requireSourcesOff, requireSourcesWarn, requireSourcesError:
	default:
		return nil, fmt.Errorf("invalid stele.config.json: requireSources must be off, warn, or error, not %q", require)
	}
	if len(raw) == 0 {
		return registry, nil
	}
	var sources map[string]json.RawMessage
	if err := json.Unmarshal(raw, &sources); err != nil || sources == nil {
		return nil, fmt.Errorf("invalid stele.config.json: sources must be an object of named sources")
	}
	names := make([]string, 0, len(sources))
	for name := range sources {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		source, err := parseSourceConfig(name, sources[name])
		if err != nil {
			return nil, err
		}
		registry.sources[name] = source
	}
	return registry, nil
}

// parseSourceConfig validates one source of the registry.
func parseSourceConfig(name string, raw json.RawMessage) (sourceConfig, error) {
	source := sourceConfig{Name: name, Excerpt: true, Timeout: sourceDefaultTimeout}
	if name == sourceNone || !sourceNamePattern.MatchString(name) {
		return source, sourceConfigError(name, "name", "a source name is a lowercase letter followed by lowercase "+
			"letters, digits, or hyphens, and is not none")
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil || fields == nil {
		return source, sourceConfigError(name, "adapter", "the source must be an object")
	}
	if value, found := fields["title"]; found && (json.Unmarshal(value, &source.Title) != nil ||
		strings.TrimSpace(source.Title) == "" || strings.ContainsAny(source.Title, "\r\n")) {
		return source, sourceConfigError(name, "title", "title must be a non-empty single-line display name")
	}
	if value, found := fields["adapter"]; found && (json.Unmarshal(value, &source.Adapter) != nil ||
		sourceFields[source.Adapter] == nil) {
		return source, sourceConfigError(name, "adapter", "adapter must be git, command, mcp, or recorded")
	}
	keys := make([]string, 0, len(fields))
	for key := range fields {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		switch {
		case key == "title" || (source.Adapter != "" && (key == "adapter" || key == "excerpt")):
		case source.Adapter == "":
			return source, sourceConfigError(name, key, "a source without an adapter has only a title")
		case !slices.Contains(sourceFields[source.Adapter], key):
			return source, sourceConfigError(name, key, "a "+source.Adapter+" source has no such field")
		}
	}
	if value, found := fields["excerpt"]; found && json.Unmarshal(value, &source.Excerpt) != nil {
		return source, sourceConfigError(name, "excerpt", "excerpt must be true or false")
	}
	switch source.Adapter {
	case sourceAdapterGit:
		return parseGitSourceConfig(source, fields)
	case sourceAdapterCommand, sourceAdapterMCP:
		return parseCommandSourceConfig(source, fields)
	}
	return source, nil
}

// parseGitSourceConfig validates a git source's repository, revision, and
// browse template.
func parseGitSourceConfig(source sourceConfig, fields map[string]json.RawMessage) (sourceConfig, error) {
	name := source.Name
	if json.Unmarshal(fields["repository"], &source.Repository) != nil || source.Repository == "" {
		return source, sourceConfigError(name, "repository", "repository must be a relative path or a URL")
	}
	if source.remote() {
		scheme, _, _ := strings.Cut(source.Repository, "://")
		if !slices.Contains([]string{"https", "ssh", "file"}, scheme) {
			return source, sourceConfigError(name, "repository", "a repository URL must use https:, ssh:, or file:")
		}
	} else if filepath.IsAbs(source.Repository) || strings.HasPrefix(source.Repository, "/") {
		return source, sourceConfigError(name, "repository", "a repository path must be relative to the project root")
	}
	if json.Unmarshal(fields["revision"], &source.Revision) != nil || !gitRevisionPattern.MatchString(source.Revision) {
		return source, sourceConfigError(name, "revision",
			"revision must be a full commit name of 40 or 64 lowercase hexadecimal characters")
	}
	if value, found := fields["browse"]; found {
		if json.Unmarshal(value, &source.Browse) != nil || !httpURL(source.Browse) {
			return source, sourceConfigError(name, "browse", "browse must be an http or https URL template")
		}
	}
	return source, nil
}

// parseCommandSourceConfig validates a command or mcp source's command,
// timeout, and options.
func parseCommandSourceConfig(source sourceConfig, fields map[string]json.RawMessage) (sourceConfig, error) {
	name := source.Name
	if json.Unmarshal(fields["command"], &source.Command) != nil || len(source.Command) == 0 ||
		slices.Contains(source.Command, "") {
		return source, sourceConfigError(name, "command", "command must be a non-empty list of arguments")
	}
	if value, found := fields["timeout"]; found {
		var text string
		timeout, err := time.Duration(0), json.Unmarshal(value, &text)
		if err == nil {
			timeout, err = time.ParseDuration(text)
		}
		if err != nil || timeout <= 0 {
			return source, sourceConfigError(name, "timeout", "timeout must be a positive duration such as 30s")
		}
		source.Timeout = timeout
	}
	if source.Adapter == sourceAdapterMCP {
		options, err := parseMCPSourceOptions(name, fields)
		source.Options = options
		return source, err
	}
	source.Options = json.RawMessage(`{}`)
	if value, found := fields["options"]; found {
		if !jsonObject(value) {
			return source, sourceConfigError(name, "options", "options must be a JSON object")
		}
		source.Options = compactJSON(value)
	}
	return source, nil
}

// mcpSourceOptions is the generic MCP source adapter contract.
type mcpSourceOptions struct {
	Server    json.RawMessage `json:"server"`
	Tool      string          `json:"tool"`
	Arguments json.RawMessage `json:"arguments"`
	Result    json.RawMessage `json:"result"`
}

// mcpResultFields are the fields of an MCP source's result mapping.
var mcpResultFields = []string{"text", "title", "url", "version"}

// parseMCPSourceOptions validates the generic MCP source adapter contract
// and returns the request options it passes to the adapter.
//
// @implements req.specsources.76ea7c67112a
func parseMCPSourceOptions(name string, fields map[string]json.RawMessage) (json.RawMessage, error) {
	options := mcpSourceOptions{Server: fields["server"], Arguments: fields["arguments"], Result: fields["result"]}
	if err := validateMCPServer(name, options.Server); err != nil {
		return nil, err
	}
	if json.Unmarshal(fields["tool"], &options.Tool) != nil || strings.TrimSpace(options.Tool) == "" {
		return nil, sourceConfigError(name, "tool", "tool must name the MCP tool to call")
	}
	if !jsonObject(options.Arguments) {
		return nil, sourceConfigError(name, "arguments", "arguments must be a JSON object")
	}
	var result map[string]string
	if err := strictObject(options.Result, &result); err != nil {
		return nil, sourceConfigError(name, "result", "result must be an object of strings")
	}
	for _, field := range slices.Sorted(maps.Keys(result)) {
		if !slices.Contains(mcpResultFields, field) {
			return nil, sourceConfigError(name, "result."+field, "the result mapping has no such field")
		}
	}
	text, found := result["text"]
	if !found || (text != "content" && !jsonPointer(text)) {
		return nil, sourceConfigError(name, "result.text", "text must be a JSON Pointer or content")
	}
	if title, found := result["title"]; !found || strings.TrimSpace(title) == "" {
		return nil, sourceConfigError(name, "result.title", "title must be a JSON Pointer or a template")
	}
	for _, field := range []string{"url", "version"} {
		if value, found := result[field]; found && !jsonPointer(value) {
			return nil, sourceConfigError(name, "result."+field, field+" must be a JSON Pointer")
		}
	}
	options.Arguments, options.Result = compactJSON(options.Arguments), compactJSON(options.Result)
	options.Server = compactJSON(options.Server)
	// Every field is valid JSON, so the options always marshal.
	encoded, _ := json.Marshal(options)
	return encoded, nil
}

// validateMCPServer checks an MCP source's server: a command started over
// standard input and output, or a streamable HTTP URL.
func validateMCPServer(name string, raw json.RawMessage) error {
	var server struct {
		Command []string          `json:"command"`
		Env     []string          `json:"env"`
		URL     string            `json:"url"`
		Headers map[string]string `json:"headers"`
	}
	if err := strictObject(raw, &server); err != nil {
		return sourceConfigError(name, "server", "server must be an object with command and env, or url and headers")
	}
	switch {
	case server.URL != "" && (len(server.Command) > 0 || len(server.Env) > 0):
		return sourceConfigError(name, "server", "server has either a command or a url, not both")
	case server.URL != "":
		if !strings.HasPrefix(server.URL, "https://") || len(server.URL) == len("https://") {
			return sourceConfigError(name, "server.url", "an MCP server URL must use https:")
		}
	case len(server.Command) == 0 || slices.Contains(server.Command, ""):
		return sourceConfigError(name, "server.command", "server.command must be a non-empty list of arguments")
	case len(server.Headers) > 0:
		return sourceConfigError(name, "server.headers", "headers belong to a server with a url")
	}
	for _, variable := range server.Env {
		if !environmentName.MatchString(variable) {
			return sourceConfigError(name, "server.env", variable+" is not an environment variable name")
		}
	}
	return nil
}

// strictObject decodes a JSON object without unknown fields into target.
func strictObject(raw json.RawMessage, target any) error {
	if !jsonObject(raw) {
		return fmt.Errorf("not an object")
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	return decoder.Decode(target)
}

// jsonObject reports whether raw is a JSON object.
func jsonObject(raw json.RawMessage) bool {
	var object map[string]json.RawMessage
	return json.Unmarshal(raw, &object) == nil && object != nil
}

// compactJSON removes insignificant whitespace from valid JSON.
func compactJSON(raw json.RawMessage) json.RawMessage {
	var buffer bytes.Buffer
	// Callers pass JSON that already decoded, so compacting cannot fail.
	_ = json.Compact(&buffer, raw)
	return buffer.Bytes()
}

// jsonPointer reports whether a value is a JSON Pointer into a document.
func jsonPointer(value string) bool {
	return strings.HasPrefix(value, "/")
}

// httpURL reports whether a value is an absolute http or https URL.
func httpURL(value string) bool {
	for _, scheme := range []string{"https://", "http://"} {
		if rest, found := strings.CutPrefix(value, scheme); found && rest != "" && !strings.ContainsAny(value,
			" \t\n") {
			return true
		}
	}
	return false
}
