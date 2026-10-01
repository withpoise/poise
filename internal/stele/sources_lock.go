package stele

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"time"
	"unicode/utf8"
)

// sourceLockFile is the committed lock, relative to the project root.
const sourceLockFile = "openspec/sources.lock.json"

// sourceLockSchemaVersion is the lock format version.
const sourceLockSchemaVersion = 1

// sourceExcerptBytes bounds the excerpt the lock stores.
const sourceExcerptBytes = 4096

// sourceTextBytes bounds the text an adapter or Git source may return.
const sourceTextBytes = 1 << 20

// Drift statuses of a lock entry.
const (
	driftChanged = "changed"
	driftMissing = "missing"
)

var sourceDigestPattern = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

// sourceClock is the time Stele records a resolution or an observation at.
var sourceClock = func() time.Time { return time.Now().UTC() }

// sourceTimestamp formats a time in UTC to the second.
func sourceTimestamp() string {
	return sourceClock().UTC().Format(time.RFC3339)
}

// SourceAdapterIdentity names the adapter that resolved an entry. A recorded
// entry has no version.
type SourceAdapterIdentity struct {
	Name    string `json:"name"`
	Version string `json:"version,omitempty"`
}

// SourceExcerpt is the bounded excerpt of a source's text and whether it was
// cut.
type SourceExcerpt struct {
	Text      string `json:"text"`
	Truncated bool   `json:"truncated"`
}

// SourceDrift is what a later resolution observed when it differed from the
// recorded content: changed content, or a source that no longer exists.
type SourceDrift struct {
	Status     string         `json:"status"`
	ObservedAt string         `json:"observedAt"`
	Title      string         `json:"title,omitempty"`
	URL        string         `json:"url,omitempty"`
	Version    string         `json:"version,omitempty"`
	Digest     string         `json:"digest,omitempty"`
	Excerpt    *SourceExcerpt `json:"excerpt,omitempty"`
	Message    string         `json:"message,omitempty"`
}

// SourceLockEntry is what one source and locator resolved to.
type SourceLockEntry struct {
	Source     string                `json:"source"`
	Locator    string                `json:"locator"`
	Adapter    SourceAdapterIdentity `json:"adapter"`
	Title      string                `json:"title"`
	URL        string                `json:"url,omitempty"`
	Version    string                `json:"version,omitempty"`
	Digest     string                `json:"digest"`
	Excerpt    *SourceExcerpt        `json:"excerpt,omitempty"`
	ResolvedAt string                `json:"resolvedAt"`
	Drift      *SourceDrift          `json:"drift,omitempty"`
}

// key identifies the entry's source and locator.
func (entry SourceLockEntry) key() string {
	return entry.Source + "\x00" + entry.Locator
}

// SourceLock is the committed record of every resolved reference.
type SourceLock struct {
	SchemaVersion int               `json:"schemaVersion"`
	Entries       []SourceLockEntry `json:"entries"`
}

// entry finds the entry of a source and locator.
func (lock SourceLock) entry(key string) (SourceLockEntry, bool) {
	for _, entry := range lock.Entries {
		if entry.key() == key {
			return entry, true
		}
	}
	return SourceLockEntry{}, false
}

// errLockMissing reports that the project has no lock file.
var errLockMissing = errors.New("no source lock")

// readSourceLock reads and validates the lock. It returns errLockMissing for
// a project without one.
//
// @implements req.specsources.96f55b00e24d
func readSourceLock(files repoFiles, root string) (SourceLock, error) {
	content, err := files.readFile(filepath.Join(root, filepath.FromSlash(sourceLockFile)))
	if errors.Is(err, os.ErrNotExist) {
		return SourceLock{SchemaVersion: sourceLockSchemaVersion, Entries: []SourceLockEntry{}}, errLockMissing
	}
	if err != nil {
		return SourceLock{}, err
	}
	var lock SourceLock
	decoder := json.NewDecoder(bytes.NewReader(content))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&lock); err != nil {
		return SourceLock{}, fmt.Errorf("it is not valid JSON of the lock format: %w", err)
	}
	if lock.SchemaVersion != sourceLockSchemaVersion || lock.Entries == nil {
		return SourceLock{}, fmt.Errorf("it needs schemaVersion %d and an entries list", sourceLockSchemaVersion)
	}
	for index, entry := range lock.Entries {
		if problem := lockEntryProblem(entry); problem != "" {
			return SourceLock{}, fmt.Errorf("entry %d: %s", index+1, problem)
		}
		if index > 0 && lock.Entries[index-1].key() >= entry.key() {
			return SourceLock{}, fmt.Errorf("entry %d is not after the one before it in source and locator order",
				index+1)
		}
	}
	return lock, nil
}

// lockEntryProblem describes what makes an entry invalid, or "".
func lockEntryProblem(entry SourceLockEntry) string {
	switch {
	case !sourceNamePattern.MatchString(entry.Source) || entry.Source == sourceNone:
		return "its source is not a source name"
	case entry.Locator == "":
		return "it has no locator"
	case entry.Adapter.Name == "":
		return "it names no adapter"
	case entry.Title == "":
		return "it has no title"
	case !sourceDigestPattern.MatchString(entry.Digest):
		return "its digest is not a sha256 digest"
	case !validTimestamp(entry.ResolvedAt):
		return "its resolvedAt is not a UTC time to the second"
	case entry.Drift != nil && !validDrift(*entry.Drift):
		return "its drift is not valid"
	}
	return ""
}

// validDrift reports whether a drift record is well formed.
func validDrift(drift SourceDrift) bool {
	if !validTimestamp(drift.ObservedAt) {
		return false
	}
	if drift.Status == driftMissing {
		return true
	}
	return drift.Status == driftChanged && sourceDigestPattern.MatchString(drift.Digest) && drift.Title != ""
}

// validTimestamp reports whether a value is a UTC time to the second.
func validTimestamp(value string) bool {
	parsed, err := time.Parse(time.RFC3339, value)
	return err == nil && parsed.UTC().Format(time.RFC3339) == value
}

// writeSourceLock writes the lock deterministically, with two-space
// indentation and a final line feed.
func writeSourceLock(root string, lock SourceLock) error {
	content, err := MarshalDeterministic(lock)
	if err != nil {
		return err
	}
	path := filepath.Join(root, filepath.FromSlash(sourceLockFile))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return writeFileAtomic(path, content)
}

// resolvedContent is what one resolution produced, before Stele records it.
type resolvedContent struct {
	Title   string
	URL     string
	Version string
	Text    string
}

// sourceDigest is the digest of a source's text.
func sourceDigest(text string) string {
	return contentDigest([]byte(text))
}

// sourceExcerpt cuts text to at most sourceExcerptBytes at a UTF-8
// character boundary.
func sourceExcerpt(text string) SourceExcerpt {
	if len(text) <= sourceExcerptBytes {
		return SourceExcerpt{Text: text}
	}
	end := sourceExcerptBytes
	for end > 0 && !utf8.RuneStart(text[end]) {
		end--
	}
	return SourceExcerpt{Text: text[:end], Truncated: true}
}

// lockEntryOf records a resolution as a lock entry.
func lockEntryOf(source sourceConfig, locator string, adapter SourceAdapterIdentity,
	content resolvedContent,
) SourceLockEntry {
	entry := SourceLockEntry{
		Source: source.Name, Locator: locator, Adapter: adapter, Title: content.Title, URL: content.URL,
		Version: content.Version, Digest: sourceDigest(content.Text), ResolvedAt: sourceTimestamp(),
	}
	if source.Excerpt {
		excerpt := sourceExcerpt(content.Text)
		entry.Excerpt = &excerpt
	}
	return entry
}

// driftOf records a changed resolution as drift.
func driftOf(source sourceConfig, content resolvedContent) *SourceDrift {
	drift := &SourceDrift{
		Status: driftChanged, ObservedAt: sourceTimestamp(), Title: content.Title, URL: content.URL,
		Version: content.Version, Digest: sourceDigest(content.Text),
	}
	if source.Excerpt {
		excerpt := sourceExcerpt(content.Text)
		drift.Excerpt = &excerpt
	}
	return drift
}

// excerptMismatch reports whether an entry's whole excerpt does not match
// its digest, which only a hand edit can cause.
func excerptMismatch(entry SourceLockEntry) bool {
	return entry.Excerpt != nil && !entry.Excerpt.Truncated && sourceDigest(entry.Excerpt.Text) != entry.Digest
}
