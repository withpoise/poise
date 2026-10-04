package stele

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"strconv"
	"time"
)

// artifactDefaultExpiry is the default lifetime of an artifact link.
const artifactDefaultExpiry = 15 * time.Minute

// ArtifactLink is a presigned link to an artifact. It is printed or handed
// to an in-process caller, and never written anywhere.
type ArtifactLink struct {
	Digest  string `json:"digest"`
	Key     string `json:"key"`
	Expires string `json:"expires"`
	URL     string `json:"url"`
	// stored tells whether a local record marks the object as stored.
	stored bool
}

// artifactLinkRequest names the artifact and the link's lifetime.
type artifactLinkRequest struct {
	root, evidencePath string
	config             *ArtifactStorageConfig
	digest             string
	expires            string
}

// artifactLink presigns a GET link to a digest's object offline, bounded by
// maxUrlExpirySeconds and with the recorded content type as the response
// content type.
//
// @implements req.artifactstorage.2556cb78c45b
func artifactLink(request artifactLinkRequest) (ArtifactLink, error) {
	config := request.config
	if !uiDigestPattern.MatchString(request.digest) {
		return ArtifactLink{}, fmt.Errorf("%q is not a sha256:<64 lowercase hex> digest", request.digest)
	}
	maximum := time.Duration(config.MaxURLExpirySeconds) * time.Second
	expires := min(artifactDefaultExpiry, maximum)
	if request.expires != "" {
		parsed, err := parseExpiry(request.expires)
		if err != nil || parsed < time.Second || parsed > maximum {
			return ArtifactLink{}, fmt.Errorf("--expires must be a duration from 1s to %s "+
				"(artifactStorage.maxUrlExpirySeconds %d)", maximum, config.MaxURLExpirySeconds)
		}
		expires = parsed
	}
	credentials, err := readArtifactCredentials(artifactLookup)
	if err != nil {
		return ArtifactLink{}, err
	}
	records := collectArtifacts(request.root, request.evidencePath)
	link := ArtifactLink{Digest: request.digest, Key: config.objectKey(request.digest)}
	target := config.objectURL(link.Key)
	if _, recorded := records.byDigest[request.digest]; recorded {
		query := target.Query()
		query.Set("response-content-type", records.contentType(request.digest))
		target.RawQuery = query.Encode()
	}
	for _, record := range records.byDigest[request.digest] {
		link.stored = link.stored || record.remote != nil
	}
	at := now().UTC()
	signer := sigv4Signer{credentials: credentials, region: config.Region}
	link.URL, _ = signer.presign(target, expires, at)
	link.Expires = at.Add(expires).Format(time.RFC3339)
	return link, nil
}

// artifactSubcommands are the subcommands of `stele artifacts`.
var artifactSubcommands = []string{"push", "url"}

// subcommandOf names a `stele ui` or `stele artifacts` subcommand, or fails
// for an unknown one.
func subcommandOf(group string, rest []string) (string, []string, error) {
	known, err := uiSubcommands, errUnknownUICommand
	if group == "artifacts" {
		known, err = artifactSubcommands, errUnknownArtifactsCommand
	}
	if len(rest) == 0 || !contains(known, rest[0]) {
		return "", nil, err
	}
	if group == "ui" && rest[0] == "map" && len(rest) > 1 && contains(uiMapSubcommands, rest[1]) {
		return "ui map " + rest[1], rest[2:], nil
	}
	return group + " " + rest[0], rest[1:], nil
}

// registerArtifactFlags adds the options of `stele artifacts`.
func registerArtifactFlags(flags *flag.FlagSet, parsed *options) {
	flags.StringVar(&parsed.evidencePath, "evidence-file", "", "evidence path")
	flags.BoolVar(&parsed.dryRun, "dry-run", false, "check and list without requests")
	flags.StringVar(&parsed.expires, "expires", "", "link lifetime")
}

// parseExpiry reads a Go duration such as 10m, or a number of seconds.
func parseExpiry(value string) (time.Duration, error) {
	if seconds, err := strconv.ParseInt(value, 10, 64); err == nil {
		return time.Duration(seconds) * time.Second, nil
	}
	return time.ParseDuration(value)
}

// artifactsCommand runs `stele artifacts push` and `stele artifacts url`.
//
// @implements req.artifactstorage.34ac060a4305
func artifactsCommand(command string, parsed options, stdout, stderr io.Writer) int {
	if parsed.artifactStorage == nil {
		return writeCommandError(stderr, errArtifactStorageMissing)
	}
	if command == "artifacts url" {
		return artifactURLCommand(parsed, stdout, stderr)
	}
	result, err := pushArtifacts(artifactPushRequest{
		root: parsed.root, evidencePath: parsed.evidencePath, config: parsed.artifactStorage,
		digests: parsed.selections, dryRun: parsed.dryRun,
	})
	if err != nil {
		return writeCommandError(stderr, err)
	}
	if parsed.json {
		writeMachineJSON(stdout, result)
	} else {
		renderArtifactPush(stdout, result)
	}
	return resultExitCode(pushSucceeded(result))
}

var (
	errArtifactURLSelection    = errors.New("stele artifacts url takes exactly one digest")
	errUnknownArtifactsCommand = errors.New("unknown artifacts command; use stele artifacts push or url")
)

// artifactURLCommand prints a presigned link, masked first in GitHub
// Actions, and notes on standard error when no record marks it stored.
//
// @implements req.artifactstorage.2556cb78c45b
func artifactURLCommand(parsed options, stdout, stderr io.Writer) int {
	if len(parsed.selections) != 1 {
		return writeCommandError(stderr, errArtifactURLSelection)
	}
	link, err := artifactLink(artifactLinkRequest{
		root: parsed.root, evidencePath: parsed.evidencePath, config: parsed.artifactStorage,
		digest: parsed.selections[0], expires: parsed.expires,
	})
	if err != nil {
		return writeCommandError(stderr, err)
	}
	if !link.stored {
		_, _ = fmt.Fprintf(stderr, "stele: note: no local record marks %s as stored; the link works only if "+
			"the object exists\n", link.Digest)
	}
	if artifactLookup("GITHUB_ACTIONS") == "true" {
		_, _ = fmt.Fprintf(stdout, "::add-mask::%s\n", link.URL)
	}
	if parsed.json {
		writeMachineJSON(stdout, link)
	} else {
		_, _ = fmt.Fprintln(stdout, link.URL)
	}
	return 0
}
