package stele

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// sourceProtocolVersion is the source adapter protocol version Stele speaks.
const sourceProtocolVersion = 1

// sourceErrorCodes are the codes of a result's error.
var sourceErrorCodes = []string{"not-found", "forbidden", "unavailable", "invalid-locator"}

// SourceDescribeRequest asks an adapter to describe itself.
type SourceDescribeRequest struct {
	ProtocolVersion int    `json:"protocolVersion"`
	Operation       string `json:"operation"`
}

// SourceLocatorHint tells people how an adapter's locators look.
type SourceLocatorHint struct {
	Description string `json:"description"`
	Example     string `json:"example,omitempty"`
}

// SourceDescribeResponse is an adapter's description of itself.
type SourceDescribeResponse struct {
	ProtocolVersion  int                   `json:"protocolVersion"`
	Adapter          SourceAdapterIdentity `json:"adapter"`
	ProtocolVersions []int                 `json:"protocolVersions"`
	Locator          *SourceLocatorHint    `json:"locator,omitempty"`
}

// SourceResolveRequest asks an adapter to resolve the locators of a source.
type SourceResolveRequest struct {
	ProtocolVersion int             `json:"protocolVersion"`
	Operation       string          `json:"operation"`
	Source          string          `json:"source"`
	Options         json.RawMessage `json:"options"`
	Locators        []string        `json:"locators"`
}

// SourceResultError is why an adapter could not resolve one locator.
type SourceResultError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// SourceResolveResult is what one locator resolved to, or why it did not.
type SourceResolveResult struct {
	Locator string             `json:"locator"`
	Title   string             `json:"title,omitempty"`
	Text    *string            `json:"text,omitempty"`
	URL     string             `json:"url,omitempty"`
	Version string             `json:"version,omitempty"`
	Error   *SourceResultError `json:"error,omitempty"`
}

// SourceResolveResponse is an adapter's answer to a resolve request.
type SourceResolveResponse struct {
	ProtocolVersion int                   `json:"protocolVersion"`
	Adapter         SourceAdapterIdentity `json:"adapter"`
	Results         []SourceResolveResult `json:"results"`
}

// runSourceAdapter runs a source adapter once from the project root with
// the request on standard input, and stops it after timeout.
var runSourceAdapter = func(root string, command []string, input []byte, timeout time.Duration) (languageExchange,
	error,
) {
	return execLanguageAdapter(root, resolveLanguageCommand(root, command), input, timeout)
}

// exchangeSource runs one request and returns the adapter's standard output
// when it exited with code 0 in time.
func exchangeSource(root string, source sourceConfig, request any) ([]byte, error) {
	if inertRoot(root) {
		return nil, errInertRoot
	}
	// Requests hold only strings, numbers, and valid JSON, so they marshal.
	input, _ := json.Marshal(request)
	exchange, err := runSourceAdapter(root, source.Command, input, source.Timeout)
	switch {
	case err != nil:
		return nil, fmt.Errorf("the adapter of source %s could not be started: %w", source.Name, err)
	case exchange.timedOut:
		return nil, fmt.Errorf("the adapter of source %s did not answer within %s and was stopped", source.Name,
			source.Timeout)
	case exchange.exitCode != 0:
		return nil, fmt.Errorf("the adapter of source %s exited with code %d: %s", source.Name, exchange.exitCode,
			strings.TrimSpace(limitText(string(exchange.stderr), languageStderrLimit)))
	}
	return exchange.stdout, nil
}

// limitText cuts text to at most limit bytes at a character boundary.
func limitText(text string, limit int) string {
	if len(text) <= limit {
		return text
	}
	for limit > 0 && !utf8.RuneStart(text[limit]) {
		limit--
	}
	return text[:limit]
}

// validateSourceDescription checks a describe response.
//
// @implements req.specsources.a77635c2282b
func validateSourceDescription(content []byte) (SourceDescribeResponse, error) {
	var response struct {
		ProtocolVersion  *int                   `json:"protocolVersion"`
		Adapter          *SourceAdapterIdentity `json:"adapter"`
		ProtocolVersions []int                  `json:"protocolVersions"`
		Locator          *SourceLocatorHint     `json:"locator"`
	}
	if err := decodeStrict(content, &response); err != nil {
		return SourceDescribeResponse{}, fmt.Errorf("the describe response is invalid: %w", err)
	}
	switch {
	case response.ProtocolVersion == nil || *response.ProtocolVersion != sourceProtocolVersion:
		return SourceDescribeResponse{}, fmt.Errorf("the describe response's protocolVersion must be %d",
			sourceProtocolVersion)
	case response.Adapter == nil || !languageAdapterNamePattern.MatchString(response.Adapter.Name):
		return SourceDescribeResponse{}, fmt.Errorf("the describe response's adapter.name must be lowercase letters, " +
			"digits, ., _, and -")
	case response.Adapter.Version == "" || strings.ContainsAny(response.Adapter.Version, " \t\r\n"):
		return SourceDescribeResponse{}, fmt.Errorf("the describe response's adapter.version must be non-empty " +
			"without whitespace")
	case !slices.Contains(response.ProtocolVersions, sourceProtocolVersion):
		return SourceDescribeResponse{}, fmt.Errorf("the adapter does not support source adapter protocol version %d",
			sourceProtocolVersion)
	case response.Locator != nil && response.Locator.Description == "":
		return SourceDescribeResponse{}, fmt.Errorf("the describe response's locator.description must be non-empty")
	}
	return SourceDescribeResponse{
		ProtocolVersion: sourceProtocolVersion, Adapter: *response.Adapter, ProtocolVersions: response.ProtocolVersions,
		Locator: response.Locator,
	}, nil
}

// sourceResultWire is a result as an adapter writes it, before validation.
type sourceResultWire struct {
	Locator *string            `json:"locator"`
	Title   *string            `json:"title"`
	Text    *json.RawMessage   `json:"text"`
	URL     *string            `json:"url"`
	Version *string            `json:"version"`
	Error   *SourceResultError `json:"error"`
}

// validateSourceResolution checks a resolve response against its request
// and the described adapter.
//
// @implements req.specsources.a77635c2282b
func validateSourceResolution(content []byte, request SourceResolveRequest, adapter SourceAdapterIdentity) (
	[]SourceResolveResult, error,
) {
	var response struct {
		ProtocolVersion *int                   `json:"protocolVersion"`
		Adapter         *SourceAdapterIdentity `json:"adapter"`
		Results         *[]sourceResultWire    `json:"results"`
	}
	if err := decodeStrict(content, &response); err != nil {
		return nil, fmt.Errorf("the resolve response is invalid: %w", err)
	}
	switch {
	case response.ProtocolVersion == nil || *response.ProtocolVersion != request.ProtocolVersion:
		return nil, fmt.Errorf("the resolve response's protocolVersion must be %d", request.ProtocolVersion)
	case response.Adapter == nil || *response.Adapter != adapter:
		return nil, fmt.Errorf("the resolve response's adapter must be %s %s, as described", adapter.Name,
			adapter.Version)
	case response.Results == nil || len(*response.Results) != len(request.Locators):
		return nil, fmt.Errorf("the resolve response's results must list one result per requested locator")
	}
	results := make([]SourceResolveResult, 0, len(request.Locators))
	for index, wire := range *response.Results {
		result, err := validateSourceResult(wire, request.Locators[index], fmt.Sprintf("results[%d]", index))
		if err != nil {
			return nil, err
		}
		results = append(results, result)
	}
	return results, nil
}

// validateSourceResult checks one result in its place.
func validateSourceResult(wire sourceResultWire, locator, field string) (SourceResolveResult, error) {
	if wire.Locator == nil || *wire.Locator != locator {
		return SourceResolveResult{}, fmt.Errorf("the resolve response's %s.locator must be %s", field, locator)
	}
	result := SourceResolveResult{Locator: locator}
	if wire.Error != nil {
		if wire.Title != nil || wire.Text != nil || wire.URL != nil || wire.Version != nil {
			return result, fmt.Errorf("the resolve response's %s has both an error and content", field)
		}
		if !slices.Contains(sourceErrorCodes, wire.Error.Code) || wire.Error.Message == "" {
			return result, fmt.Errorf("the resolve response's %s.error needs a code of %s and a message", field,
				strings.Join(sourceErrorCodes, ", "))
		}
		result.Error = wire.Error
		return result, nil
	}
	content, err := validateSourceContent(wire, field)
	if err != nil {
		return result, err
	}
	result.Title, result.Text, result.URL, result.Version = content.Title, &content.Text, content.URL, content.Version
	return result, nil
}

// validateSourceContent checks the title, text, URL, and version of a
// result or a recorded resolution.
func validateSourceContent(wire sourceResultWire, field string) (resolvedContent, error) {
	var content resolvedContent
	if wire.Title == nil || strings.TrimSpace(*wire.Title) == "" || strings.ContainsAny(*wire.Title, "\r\n") {
		return content, fmt.Errorf("%s.title must be a non-empty single line", field)
	}
	if wire.Text == nil || !utf8.Valid(*wire.Text) || json.Unmarshal(*wire.Text, &content.Text) != nil {
		return content, fmt.Errorf("%s.text must be UTF-8 text", field)
	}
	if len(content.Text) > sourceTextBytes {
		return content, fmt.Errorf("%s.text must be at most 1 MiB", field)
	}
	if wire.URL != nil && !httpURL(*wire.URL) {
		return content, fmt.Errorf("%s.url must be an absolute http or https URL", field)
	}
	if wire.Version != nil && (*wire.Version == "" || strings.ContainsAny(*wire.Version, " \t\r\n")) {
		return content, fmt.Errorf("%s.version must be non-empty without whitespace", field)
	}
	content.Title = *wire.Title
	if wire.URL != nil {
		content.URL = *wire.URL
	}
	if wire.Version != nil {
		content.Version = *wire.Version
	}
	return content, nil
}

// describeSourceAdapter describes a command or mcp source's adapter.
func describeSourceAdapter(root string, source sourceConfig) (SourceAdapterIdentity, error) {
	output, err := exchangeSource(root, source,
		SourceDescribeRequest{ProtocolVersion: sourceProtocolVersion, Operation: "describe"})
	if err != nil {
		return SourceAdapterIdentity{}, err
	}
	description, err := validateSourceDescription(output)
	if err != nil {
		return SourceAdapterIdentity{}, fmt.Errorf("source %s: %w", source.Name, err)
	}
	return description.Adapter, nil
}

// resolveWithAdapter resolves locators of a command or mcp source through
// its adapter in one request, in ascending byte order.
func resolveWithAdapter(root string, source sourceConfig, locators []string) (
	SourceAdapterIdentity, []SourceResolveResult, error,
) {
	adapter, err := describeSourceAdapter(root, source)
	if err != nil {
		return adapter, nil, err
	}
	sorted := slices.Clone(locators)
	slices.Sort(sorted)
	request := SourceResolveRequest{
		ProtocolVersion: sourceProtocolVersion, Operation: "resolve", Source: source.Name, Options: source.Options,
		Locators: slices.Compact(sorted),
	}
	output, err := exchangeSource(root, source, request)
	if err != nil {
		return adapter, nil, err
	}
	results, err := validateSourceResolution(output, request, adapter)
	if err != nil {
		return adapter, nil, fmt.Errorf("source %s: %w", source.Name, err)
	}
	return adapter, results, nil
}
