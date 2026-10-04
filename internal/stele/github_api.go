package stele

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// githubPageLimit bounds every paginated GitHub read.
const githubPageLimit = 30

// githubHTTP is the HTTP client of GitHub requests; tests replace it.
var githubHTTP = &http.Client{Timeout: 30 * time.Second}

// githubClient talks to the GitHub REST API with the job token. The token
// comes only from the environment, goes only to the API origin, and is
// replaced with *** in every message.
type githubClient struct {
	base       string
	token      string
	repository string
}

// githubAPIError is a GitHub request that failed, with the token redacted.
type githubAPIError struct {
	operation string
	message   string
}

func (failure *githubAPIError) Error() string { return failure.operation + ": " + failure.message }

// githubAPIBase checks GITHUB_API_URL: https, or http only on a loopback
// host, with no credentials, query, or fragment.
func githubAPIBase(value string) (string, error) {
	if value == "" {
		return "https://api.github.com", nil
	}
	parsed, err := url.Parse(value)
	loopback := err == nil && (parsed.Hostname() == "localhost" || net.ParseIP(parsed.Hostname()).IsLoopback())
	if err != nil || parsed.Host == "" || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" ||
		(parsed.Scheme != "https" && (parsed.Scheme != "http" || !loopback)) {
		return "", fmt.Errorf("GITHUB_API_URL must be an https URL, or http on a loopback host")
	}
	return strings.TrimSuffix(value, "/"), nil
}

// redact replaces the token in a message.
func (client *githubClient) redact(message string) string {
	if client.token == "" {
		return message
	}
	return strings.ReplaceAll(message, client.token, "***")
}

// call sends one request and decodes a JSON answer into out, when out is not
// nil. It returns the Link header for pagination.
func (client *githubClient) call(method, path string, body, out any) (string, error) {
	var payload io.Reader
	if body != nil {
		// Request bodies are maps and structs of strings, numbers, and slices.
		encoded, _ := json.Marshal(body)
		payload = bytes.NewReader(encoded)
	}
	operation := method + " " + path
	request, err := http.NewRequest(method, client.base+path, payload)
	if err != nil {
		return "", &githubAPIError{operation: operation, message: client.redact(err.Error())}
	}
	request.Header.Set("Authorization", "Bearer "+client.token)
	request.Header.Set("Accept", "application/vnd.github+json")
	request.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	request.Header.Set("Content-Type", "application/json")
	response, err := githubHTTP.Do(request)
	if err != nil {
		return "", &githubAPIError{operation: operation, message: client.redact(err.Error())}
	}
	defer func() { _ = response.Body.Close() }()
	content, _ := io.ReadAll(io.LimitReader(response.Body, 8<<20)) // A short read leaves an invalid answer.
	if response.StatusCode >= 300 {
		message := fmt.Sprintf("GitHub answered %d: %s", response.StatusCode,
			strings.TrimSpace(string(content[:min(len(content), 500)])))
		return "", &githubAPIError{operation: operation, message: client.redact(message)}
	}
	if out != nil && json.Unmarshal(content, out) != nil {
		return "", &githubAPIError{operation: operation, message: "GitHub answered with unreadable JSON"}
	}
	return response.Header.Get("Link"), nil
}

// githubNotFound reports whether a GitHub request failed with 404.
func githubNotFound(err error) bool {
	failure := &githubAPIError{}
	ok := errors.As(err, &failure)
	return ok && strings.Contains(failure.message, "GitHub answered 404")
}

// nextPage reports whether a Link header names a next page.
func nextPage(link string) bool {
	return strings.Contains(link, `rel="next"`)
}
