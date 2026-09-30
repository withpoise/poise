package stele

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"regexp"
	"sort"
	"strings"
)

// Artifact storage bounds: S3's single-PUT limit and a 12-hour link cap.
const (
	artifactMaxObjectBytesCap = 5_368_709_120
	artifactMaxObjectBytes    = 2_000_000_000
	artifactMaxURLExpiryCap   = 43_200
	artifactMaxURLExpiry      = 3_600
	artifactCredentialSources = "credentials come only from AWS_ACCESS_KEY_ID, AWS_SECRET_ACCESS_KEY, " +
		"and AWS_SESSION_TOKEN"
	artifactStorageTypeS3      = "s3"
	artifactDefaultEndpointFmt = "https://s3.%s.amazonaws.com"
)

// ArtifactStorageConfig is the optional artifactStorage object of
// stele.config.json: a private S3-compatible bucket for generated artifacts.
type ArtifactStorageConfig struct {
	Type                string `json:"type"`
	Endpoint            string `json:"endpoint,omitempty"`
	Region              string `json:"region"`
	Bucket              string `json:"bucket"`
	Prefix              string `json:"prefix,omitempty"`
	PathStyle           bool   `json:"pathStyle,omitempty"`
	MaxObjectBytes      int64  `json:"maxObjectBytes,omitempty"`
	MaxURLExpirySeconds int64  `json:"maxUrlExpirySeconds,omitempty"`
	// Upload says when Stele uploads: after every run that records
	// artifacts (auto, required) or only on request (manual).
	Upload string `json:"upload,omitempty"`
	// Compatibility says how uploads use conditional headers.
	Compatibility string `json:"compatibility,omitempty"`
}

// The values of artifactStorage.upload and artifactStorage.compatibility.
const (
	artifactUploadAuto       = "auto"
	artifactUploadRequired   = "required"
	artifactUploadManual     = "manual"
	artifactCompatibleAuto   = "auto"
	artifactCompatibleStrict = "strict"
	artifactCompatiblePlain  = "plain"
)

var (
	artifactUploadModes        = []string{artifactUploadAuto, artifactUploadRequired, artifactUploadManual}
	artifactCompatibilityModes = []string{artifactCompatibleAuto, artifactCompatibleStrict, artifactCompatiblePlain}
)

var (
	artifactRegionPattern  = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)
	artifactBucketPattern  = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]{1,61}[a-z0-9]$`)
	artifactSegmentPattern = regexp.MustCompile(`^[a-z0-9._-]+$`)
	// artifactCredentialField matches a field name that looks like a
	// credential, which configuration must never hold.
	artifactCredentialField = regexp.MustCompile(`(?i)key|secret|token|credential|password`)
)

// parseArtifactStorage strictly decodes the artifactStorage object and fills
// its defaults. A malformed object stops every command; no message repeats
// a field's value.
//
// @implements req.artifactstorage.34ac060a4305
func parseArtifactStorage(raw json.RawMessage) (*ArtifactStorageConfig, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return nil, artifactConfigError("artifactStorage must be an object")
	}
	names := make([]string, 0, len(fields))
	for name := range fields {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		if artifactCredentialField.MatchString(name) {
			return nil, artifactConfigError(fmt.Sprintf("artifactStorage.%s is not allowed: %s", name,
				artifactCredentialSources))
		}
	}
	var config ArtifactStorageConfig
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&config); err != nil {
		return nil, artifactConfigError(artifactDecodeProblem(err))
	}
	if problem := artifactConfigProblem(config); problem != "" {
		return nil, artifactConfigError(problem)
	}
	if config.Endpoint == "" {
		config.Endpoint = fmt.Sprintf(artifactDefaultEndpointFmt, config.Region)
	}
	config.Endpoint = strings.TrimSuffix(config.Endpoint, "/")
	if config.MaxObjectBytes == 0 {
		config.MaxObjectBytes = artifactMaxObjectBytes
	}
	if config.MaxURLExpirySeconds == 0 {
		config.MaxURLExpirySeconds = artifactMaxURLExpiry
	}
	config.Upload = choose(config.Upload != "", config.Upload, artifactUploadAuto)
	config.Compatibility = choose(config.Compatibility != "", config.Compatibility, artifactCompatibleAuto)
	return &config, nil
}

func artifactConfigError(problem string) error {
	return fmt.Errorf("invalid artifactStorage in stele.config.json: %s", problem)
}

// artifactDecodeProblem names the field of a decoding error without its
// value.
func artifactDecodeProblem(err error) string {
	var typeError *json.UnmarshalTypeError
	if errors.As(err, &typeError) {
		return fmt.Sprintf("artifactStorage.%s must be a %s", typeError.Field, typeError.Type)
	}
	// Decoding an object that already parsed fails only for a type or an
	// unknown field.
	return "artifactStorage has the " + strings.TrimPrefix(err.Error(), "json: ")
}

// artifactConfigProblem explains why a decoded object is invalid, or
// returns "".
func artifactConfigProblem(config ArtifactStorageConfig) string {
	switch {
	case config.Type != artifactStorageTypeS3:
		return "artifactStorage.type must be s3"
	case !artifactRegionPattern.MatchString(config.Region):
		return "artifactStorage.region must be a signing region such as eu-west-1 or auto"
	case !artifactBucketPattern.MatchString(config.Bucket):
		return "artifactStorage.bucket must be a bucket name of lowercase letters, digits, dots, and hyphens"
	case config.MaxObjectBytes < 0 || config.MaxObjectBytes > artifactMaxObjectBytesCap:
		return fmt.Sprintf("artifactStorage.maxObjectBytes must be between 1 and %d", artifactMaxObjectBytesCap)
	case config.MaxURLExpirySeconds < 0 || config.MaxURLExpirySeconds > artifactMaxURLExpiryCap:
		return fmt.Sprintf("artifactStorage.maxUrlExpirySeconds must be between 1 and %d", artifactMaxURLExpiryCap)
	case config.Upload != "" && !contains(artifactUploadModes, config.Upload):
		return "artifactStorage.upload must be one of " + strings.Join(artifactUploadModes, ", ")
	case config.Compatibility != "" && !contains(artifactCompatibilityModes, config.Compatibility):
		return "artifactStorage.compatibility must be one of " + strings.Join(artifactCompatibilityModes, ", ")
	}
	if config.Endpoint != "" {
		if problem := artifactEndpointProblem(config.Endpoint); problem != "" {
			return "artifactStorage.endpoint " + problem
		}
	}
	return artifactPrefixProblem(config.Prefix)
}

// artifactEndpointProblem requires an https URL with a host and nothing
// else, or http for a loopback host.
func artifactEndpointProblem(endpoint string) string {
	parsed, err := url.Parse(endpoint)
	switch {
	case err != nil || parsed.Host == "" || (parsed.Scheme != "https" && parsed.Scheme != "http"):
		return "must be an https URL with a host"
	case parsed.User != nil || strings.Trim(parsed.Path, "/") != "" || parsed.RawQuery != "" ||
		parsed.Fragment != "" || strings.HasSuffix(endpoint, "?") || strings.Contains(endpoint, "#"):
		return "must not carry user information, a path, a query, or a fragment"
	case parsed.Scheme == "http" && !loopbackHost(parsed.Hostname()):
		return "may use http only for a loopback host"
	}
	return ""
}

// loopbackHost tells whether a host name is localhost or a loopback address.
func loopbackHost(host string) bool {
	if host == "localhost" {
		return true
	}
	address := net.ParseIP(host)
	return address != nil && address.IsLoopback()
}

// artifactPrefixProblem checks a key prefix: slash-separated safe segments,
// none empty, "." or "..".
func artifactPrefixProblem(prefix string) string {
	if prefix == "" {
		return ""
	}
	for segment := range strings.SplitSeq(prefix, "/") {
		if !artifactSegmentPattern.MatchString(segment) || segment == "." || segment == ".." {
			return "artifactStorage.prefix must be slash-separated segments of lowercase letters, digits, dots, " +
				"underscores, and hyphens, without an empty, . or .. segment"
		}
	}
	return ""
}

// objectKey is the immutable object key of a digest.
func (config *ArtifactStorageConfig) objectKey(digest string) string {
	key := "sha256/" + strings.TrimPrefix(digest, "sha256:")
	if config.Prefix != "" {
		key = config.Prefix + "/" + key
	}
	return key
}

// objectURL addresses an object path-style or virtual-hosted.
func (config *ArtifactStorageConfig) objectURL(key string) *url.URL {
	endpoint, _ := url.Parse(config.Endpoint)
	if config.PathStyle {
		endpoint.Path = "/" + config.Bucket + "/" + key
	} else {
		endpoint.Host = config.Bucket + "." + endpoint.Host
		endpoint.Path = "/" + key
	}
	return endpoint
}

// artifactCredentials are the storage credentials of the environment.
type artifactCredentials struct {
	accessKey, secretKey, sessionToken string
}

// readArtifactCredentials reads the credentials from the three environment
// variables only, and names the missing required ones.
//
// @implements req.artifactstorage.894887971121
func readArtifactCredentials(lookup func(string) string) (artifactCredentials, error) {
	credentials := artifactCredentials{
		accessKey: lookup("AWS_ACCESS_KEY_ID"), secretKey: lookup("AWS_SECRET_ACCESS_KEY"),
		sessionToken: lookup("AWS_SESSION_TOKEN"),
	}
	missing := make([]string, 0, 2)
	if credentials.accessKey == "" {
		missing = append(missing, "AWS_ACCESS_KEY_ID")
	}
	if credentials.secretKey == "" {
		missing = append(missing, "AWS_SECRET_ACCESS_KEY")
	}
	if len(missing) > 0 {
		sort.Strings(missing)
		return credentials, fmt.Errorf("artifact storage needs credentials: %s %s not set; %s",
			strings.Join(missing, " and "), choose(len(missing) == 1, "is", "are"), artifactCredentialSources)
	}
	return credentials, nil
}
