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

// remoteReviewVia is the surface of a request made through a workspace host's
// remote origin; a decision made there records `ui`.
const remoteReviewVia = "remote-review"

// tailscaleLoginHeader carries the tailnet login Tailscale Serve proxied a
// request for. Tailscale Serve sets it and removes a client's copy.
const tailscaleLoginHeader = "Tailscale-User-Login"

// reviewPerson is a person review.remote.people maps a tailnet login to: a
// name, and optionally an email. Its value is either the name as a string or
// `{ "name", "email"? }`.
type reviewPerson struct {
	Name  string `json:"name"`
	Email string `json:"email,omitempty"`
}

// UnmarshalJSON reads the string form as a name and the object form strictly.
func (person *reviewPerson) UnmarshalJSON(content []byte) error {
	var name string
	if err := json.Unmarshal(content, &name); err == nil {
		*person = reviewPerson{Name: name}
		return nil
	}
	type object reviewPerson
	var decoded object
	if err := decodeStrict(content, &decoded); err != nil {
		return err
	}
	*person = reviewPerson(decoded)
	return nil
}

// reviewHostRemote is a workspace host's remote access through Tailscale
// Serve: the one origin it accepts, and the person each allowed login maps
// to.
type reviewHostRemote struct {
	origin string
	people map[string]reviewPerson
}

// reviewConfig is the review object of stele.config.json.
type reviewConfig struct {
	Remote *struct {
		People map[string]reviewPerson `json:"people"`
	} `json:"remote"`
	Media string `json:"media"`
}

var errInvalidOrigin = errors.New("--origin must be an https origin with a host name and an optional port, " +
	"such as https://machine.tailnet.ts.net:7443, with no path, query, fragment, or credentials")

// parseReviewConfig reads the review object of stele.config.json:
// review.remote.people, each tailnet login mapped to a valid reviewer name or
// to `{ "name", "email"? }`, and review.media, the media source of
// `stele open`.
//
// @implements req.workspacehost.5be97a2ac66f
// @implements req.reviewhost.f008b6398556
// @implements req.revieweridentity.a280f1d17867
func parseReviewConfig(raw json.RawMessage) (map[string]reviewPerson, string, error) {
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
func parseReviewPeople(config reviewConfig) (map[string]reviewPerson, error) {
	if config.Remote == nil {
		return nil, nil
	}
	for login, person := range config.Remote.People {
		if login == "" || strings.ContainsAny(login, " \t\r\n,") || validateReviewer(person.Name) != nil ||
			strings.TrimSpace(person.Name) != person.Name ||
			(person.Email != "" && validateEmail(person.Email) != nil) {
			return nil, fmt.Errorf("invalid review.remote.people in stele.config.json: %q must map a tailnet "+
				"login to a reviewer name or to { \"name\", \"email\"? }", login)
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
// and on a remote host the person its one listed Tailscale login maps to, or
// no one when the login is missing, repeated, or unlisted.
//
// @implements req.workspacehost.5be97a2ac66f
func (host *reviewHostHandler) actor(request *http.Request) hostActor {
	remote := host.config.remote
	if remote == nil {
		return hostActor{Via: localReviewVia}
	}
	logins := request.Header.Values(tailscaleLoginHeader)
	if len(logins) != 1 || remote.people[logins[0]].Name == "" {
		return hostActor{}
	}
	person := remote.people[logins[0]]
	return hostActor{Reviewer: person.Name, Email: person.Email, Login: logins[0], Via: remoteReviewVia}
}
