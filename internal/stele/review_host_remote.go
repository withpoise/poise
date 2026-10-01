package stele

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

// remoteReviewVia is the provenance of a decision made through a workspace
// host's remote origin.
const remoteReviewVia = "remote-review"

// tailscaleLoginHeader carries the tailnet login Tailscale Serve proxied a
// request for. Tailscale Serve sets it and removes a client's copy.
const tailscaleLoginHeader = "Tailscale-User-Login"

// reviewHostRemote is a workspace host's remote access through Tailscale
// Serve: the one origin it accepts, and the approver each allowed login maps
// to.
type reviewHostRemote struct {
	origin string
	people map[string]string
}

// reviewConfig is the review object of stele.config.json.
type reviewConfig struct {
	Remote *struct {
		People map[string]string `json:"people"`
	} `json:"remote"`
	Media string `json:"media"`
}

var errInvalidOrigin = errors.New("--origin must be an https origin with a host name and an optional port, " +
	"such as https://machine.tailnet.ts.net:7443, with no path, query, fragment, or credentials")

// parseReviewConfig reads the review object of stele.config.json:
// review.remote.people, each tailnet login mapped to a valid reviewer name,
// and review.media, the media source of `stele open`.
//
// @implements req.workspacehost.5be97a2ac66f
// @implements req.reviewhost.f008b6398556
func parseReviewConfig(raw json.RawMessage) (map[string]string, string, error) {
	if len(raw) == 0 {
		return nil, "", nil
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	var config reviewConfig
	if err := decoder.Decode(&config); err != nil {
		return nil, "", fmt.Errorf("invalid review in stele.config.json: %w", err)
	}
	if config.Media != "" && !validMediaSource(config.Media) {
		return nil, "", fmt.Errorf("invalid review.media in stele.config.json: %q must be %q or %q", config.Media,
			reviewMediaLocal, reviewMediaStorage)
	}
	people, err := parseReviewPeople(config)
	return people, config.Media, err
}

// parseReviewPeople checks review.remote.people.
func parseReviewPeople(config reviewConfig) (map[string]string, error) {
	if config.Remote == nil {
		return nil, nil
	}
	for login, name := range config.Remote.People {
		if login == "" || strings.ContainsAny(login, " \t\r\n,") || validateReviewer(name) != nil ||
			strings.TrimSpace(name) != name {
			return nil, fmt.Errorf("invalid review.remote.people in stele.config.json: %q must map a tailnet "+
				"login to a reviewer name", login)
		}
	}
	return config.Remote.People, nil
}

// parseRemoteOrigin checks an --origin value and returns its canonical
// form, https:// and the lower-case host with its port.
func parseRemoteOrigin(value string) (string, error) {
	parsed, err := url.Parse(value)
	if err != nil || parsed.Scheme != "https" || parsed.Hostname() == "" || parsed.User != nil ||
		(parsed.Path != "" && parsed.Path != "/") || parsed.RawQuery != "" || parsed.ForceQuery ||
		parsed.Fragment != "" || strings.HasSuffix(parsed.Host, ":") {
		return "", errInvalidOrigin
	}
	return "https://" + strings.ToLower(parsed.Host), nil
}

// actor is who a request acts for: nobody in particular on a local host,
// and on a remote host the approver its one listed Tailscale login maps to,
// or no one when the login is missing, repeated, or unlisted.
//
// @implements req.workspacehost.5be97a2ac66f
func (host *reviewHostHandler) actor(request *http.Request) hostActor {
	remote := host.config.remote
	if remote == nil {
		return hostActor{Via: localReviewVia}
	}
	logins := request.Header.Values(tailscaleLoginHeader)
	if len(logins) != 1 || remote.people[logins[0]] == "" {
		return hostActor{}
	}
	return hostActor{Reviewer: remote.people[logins[0]], Login: logins[0], Via: remoteReviewVia}
}
