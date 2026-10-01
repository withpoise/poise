package stele

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// reviewStoredLinkExpiry is the longest life of a link the host fetches a
// stored object through.
const reviewStoredLinkExpiry = 60 * time.Second

// The media sources of a review host: local files first, with storage as
// the fallback, or artifact storage first.
const (
	reviewMediaLocal   = "local"
	reviewMediaStorage = "storage"
)

// validMediaSource reports whether a media source is one a host accepts.
func validMediaSource(source string) bool {
	return source == reviewMediaLocal || source == reviewMediaStorage
}

// The reasons a medium cannot be shown.
const (
	reviewMediaNotConfigured = "storage-not-configured"
	reviewMediaNoCredentials = "credentials-missing"
	reviewMediaNotStored     = "not-stored"
	reviewMediaStorageFailed = "storage-failed"
)

// reviewMediaStatus is the answer of the media status route: where the
// host serves a digest from, or why it cannot.
type reviewMediaStatus struct {
	Digest  string `json:"digest"`
	Source  string `json:"source"`
	Reason  string `json:"reason,omitempty"`
	Message string `json:"message,omitempty"`
	Status  int    `json:"status,omitempty"`
	Code    string `json:"code,omitempty"`
	// Stored, with storage first, says whether the bucket holds the object
	// once this session asked it.
	Stored *bool `json:"stored,omitempty"`
}

// reviewMediaFailure is why a stored medium cannot be shown, with the
// storage service's status and error code after a failed fetch.
type reviewMediaFailure struct {
	reason, message string
	status          int
	code            string
}

// reviewStoredMedia holds what one host session fetched from storage:
// verified files in a temporary directory of the session, one fetch per
// digest at a time, and the failures of this session. It writes nothing
// into the project.
type reviewStoredMedia struct {
	mu        sync.Mutex
	directory string
	fetching  map[string]*sync.Mutex
	failures  map[string]reviewMediaFailure
}

func newReviewStoredMedia() *reviewStoredMedia {
	return &reviewStoredMedia{fetching: map[string]*sync.Mutex{}, failures: map[string]reviewMediaFailure{}}
}

// session returns the session directory, creating it on first use.
func (stored *reviewStoredMedia) session() (string, error) {
	stored.mu.Lock()
	defer stored.mu.Unlock()
	if stored.directory == "" {
		directory, err := os.MkdirTemp("", "stele-review-media-")
		if err != nil {
			return "", err
		}
		stored.directory = directory
	}
	return stored.directory, nil
}

// close removes the session directory and everything fetched into it.
//
// @implements req.reviewhost.7b1fe565c978
func (stored *reviewStoredMedia) close() {
	stored.mu.Lock()
	defer stored.mu.Unlock()
	if stored.directory != "" {
		_ = os.RemoveAll(stored.directory)
		stored.directory = ""
	}
}

// lock serializes the fetches of one digest.
func (stored *reviewStoredMedia) lock(digest string) func() {
	stored.mu.Lock()
	lock := stored.fetching[digest]
	if lock == nil {
		lock = &sync.Mutex{}
		stored.fetching[digest] = lock
	}
	stored.mu.Unlock()
	lock.Lock()
	return lock.Unlock
}

// failure returns the recorded failure of a digest in this session.
func (stored *reviewStoredMedia) failure(digest string) (reviewMediaFailure, bool) {
	stored.mu.Lock()
	defer stored.mu.Unlock()
	failure, failed := stored.failures[digest]
	return failure, failed
}

func (stored *reviewStoredMedia) record(digest string, failure *reviewMediaFailure) {
	stored.mu.Lock()
	defer stored.mu.Unlock()
	if failure == nil {
		delete(stored.failures, digest)
		return
	}
	stored.failures[digest] = *failure
}

// unavailable says, without any request, why the host cannot fetch a
// medium: no storage configuration or no credentials in its environment.
func reviewMediaUnavailable(config *ArtifactStorageConfig) *reviewMediaFailure {
	if config == nil {
		return &reviewMediaFailure{
			reason: reviewMediaNotConfigured,
			message: "This file is not in the workspace, and the project configures no artifact storage to " +
				"fetch it from.",
		}
	}
	if _, err := readArtifactCredentials(artifactLookup); err != nil {
		return &reviewMediaFailure{
			reason: reviewMediaNoCredentials,
			message: "This file is not in the workspace. To show it from artifact storage, set " +
				strings.Join(missingArtifactCredentials(), " and ") + " where stele open runs.",
		}
	}
	return nil
}

// missingArtifactCredentials names the credential variables the
// environment lacks.
func missingArtifactCredentials() []string {
	missing := make([]string, 0, 2)
	for _, name := range []string{"AWS_ACCESS_KEY_ID", "AWS_SECRET_ACCESS_KEY"} {
		if artifactLookup(name) == "" {
			missing = append(missing, name)
		}
	}
	return missing
}

// status reports where the host serves a digest from, or why it cannot,
// without sending a request.
//
// @implements req.reviewhost.7b1fe565c978
func (stored *reviewStoredMedia) status(match reviewMediaMatch, digest string) reviewMediaStatus {
	status := reviewMediaStatus{Digest: digest, Source: "local"}
	if match.local != nil {
		return status
	}
	status.Source = "storage"
	failure := reviewMediaUnavailable(match.storage)
	if failure == nil {
		if recorded, failed := stored.failure(digest); failed {
			failure = &recorded
		}
	}
	if failure != nil {
		status.Source, status.Reason, status.Message = "unavailable", failure.reason, failure.message
		status.Status, status.Code = failure.status, failure.code
	}
	return status
}

// held reports whether the session directory holds the verified object of
// a digest.
func (stored *reviewStoredMedia) held(digest string) bool {
	stored.mu.Lock()
	defer stored.mu.Unlock()
	if stored.directory == "" {
		return false
	}
	_, err := os.Stat(filepath.Join(stored.directory, strings.TrimPrefix(digest, "sha256:")))
	return err == nil
}

// storageFirstStatus reports, with storage first and without a request,
// where the host serves a digest from: storage when this session holds the
// object or has not asked for it yet, the local file after the storage
// service answered 404, and otherwise why it cannot.
//
// @implements req.reviewhost.e0b1564adcbe
func (stored *reviewStoredMedia) storageFirstStatus(match *reviewMediaMatch, digest string) reviewMediaStatus {
	status := reviewMediaStatus{Digest: digest, Source: reviewMediaStorage}
	if stored.held(digest) {
		status.Stored = boolPointer(true)
		return status
	}
	failure := reviewMediaUnavailable(match.storage)
	if failure == nil {
		recorded, failed := stored.failure(digest)
		if !failed {
			return status
		}
		failure = &recorded
		if failure.reason == reviewMediaNotStored {
			status.Stored = boolPointer(false)
			if match.readLocal(); match.local != nil {
				status.Source = reviewMediaLocal
				return status
			}
		}
	}
	status.Source, status.Reason, status.Message = "unavailable", failure.reason, failure.message
	status.Status, status.Code = failure.status, failure.code
	return status
}

// fetch returns the session file of a stored medium, fetching and verifying
// it first unless this session already did. It sends one GET through a
// presigned link of the configured storage, follows no redirect, and keeps
// the bytes only when the answer is 200, within the reference's size bound,
// matching the digest, and of a type the host serves.
//
// @implements req.reviewhost.7b1fe565c978
func (stored *reviewStoredMedia) fetch(ctx context.Context, match reviewMediaMatch, digest string) (string,
	*reviewMediaFailure,
) {
	if failure := reviewMediaUnavailable(match.storage); failure != nil {
		return "", failure
	}
	unlock := stored.lock(digest)
	defer unlock()
	directory, err := stored.session()
	if err != nil {
		return "", &reviewMediaFailure{reason: reviewMediaStorageFailed, message: "The review host cannot " +
			"keep a fetched file: " + err.Error()}
	}
	file := filepath.Join(directory, strings.TrimPrefix(digest, "sha256:"))
	if _, err := os.Stat(file); err == nil {
		return file, nil
	}
	failure := fetchStoredMedia(ctx, match, digest, file)
	stored.record(digest, failure)
	if failure != nil {
		return "", failure
	}
	return file, nil
}

// fetchStoredMedia downloads one object into a temporary file of the
// session and renames it to file only once it is verified.
func fetchStoredMedia(ctx context.Context, match reviewMediaMatch, digest, file string) *reviewMediaFailure {
	config := match.storage
	credentials, _ := readArtifactCredentials(artifactLookup)
	signer := sigv4Signer{credentials: credentials, region: config.Region}
	expires := min(reviewStoredLinkExpiry, time.Duration(config.MaxURLExpirySeconds)*time.Second)
	link, _ := signer.presign(config.objectURL(config.objectKey(digest)), expires, now())
	// The link is built from a validated endpoint and key, so it parses.
	request, _ := http.NewRequestWithContext(ctx, http.MethodGet, link, nil)
	response, err := artifactHTTPClient.Do(request)
	if err != nil {
		return storageFailure(0, "", "network error: "+redactedNetworkError(err))
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		code := response.Header.Get("X-Amz-Error-Code")
		var failure struct {
			Code string `xml:"Code"`
		}
		body, _ := io.ReadAll(io.LimitReader(response.Body, 64*1024))
		if code == "" && xml.Unmarshal(body, &failure) == nil {
			code = failure.Code
		}
		return storageFailure(response.StatusCode, code, "")
	}
	return keepStoredMedia(response.Body, match.served, digest, file)
}

// keepStoredMedia writes an object to the session file of its digest and
// keeps it only when it is verified.
func keepStoredMedia(body io.Reader, ref reviewMediaRef, digest, file string) *reviewMediaFailure {
	output, err := os.OpenFile(file, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return storageFailure(0, "", "the review host cannot keep a fetched file")
	}
	hash := sha256.New()
	head := &leadingBytes{}
	written, err := io.Copy(io.MultiWriter(output, hash, head), io.LimitReader(body, ref.media.Bytes+1))
	_ = output.Close()
	_, _, served := reviewMediaType(ref, head.content)
	var failure *reviewMediaFailure
	switch {
	case err != nil:
		failure = storageFailure(0, "", "the download was interrupted")
	case written > ref.media.Bytes:
		failure = storageFailure(0, "", "the stored object is larger than its reference allows")
	case "sha256:"+hex.EncodeToString(hash.Sum(nil)) != digest:
		failure = storageFailure(0, "", "the stored object does not match its digest")
	case !served:
		failure = storageFailure(0, "", "the stored object is not a type the review host serves")
	}
	if failure != nil {
		_ = os.Remove(file)
	}
	return failure
}

// leadingBytes keeps the first bytes written to it, which show a file's
// image type.
type leadingBytes struct {
	content []byte
}

func (head *leadingBytes) Write(data []byte) (int, error) {
	head.content = append(head.content, data[:min(len(data), 12-len(head.content))]...)
	return len(data), nil
}

// storageFailure describes a failed fetch: not stored for a 404, and
// otherwise the service's status and code or a local reason, never a link
// or a credential.
func storageFailure(status int, code, reason string) *reviewMediaFailure {
	if status == http.StatusNotFound {
		return &reviewMediaFailure{
			reason: reviewMediaNotStored, status: status, code: code,
			message: "This file is neither in the workspace nor in artifact storage; run stele artifacts push " +
				"where it was recorded.",
		}
	}
	if status != 0 {
		reason = strings.TrimSpace("HTTP " + strconv.Itoa(status) + " " + code)
	}
	return &reviewMediaFailure{
		reason: reviewMediaStorageFailed, status: status, code: code,
		message: "Artifact storage could not provide this file: " + reason + ".",
	}
}
