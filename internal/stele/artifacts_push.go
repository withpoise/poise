package stele

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// The outcomes of an artifact in a push.
const (
	artifactUploaded     = "uploaded"
	artifactPresent      = "present"
	artifactReady        = "ready"
	artifactNotDigested  = "not-digested"
	artifactMissing      = "missing"
	artifactTooLarge     = "too-large"
	artifactChanged      = "changed"
	artifactFailed       = "failed"
	artifactNotAttempted = "not-attempted"
)

var errArtifactStorageMissing = errors.New(
	"artifact storage is not configured; add artifactStorage to stele.config.json")

// artifactLookup reads an environment variable; tests replace it.
var artifactLookup = os.Getenv

// artifactRecord is one local record of an artifact: its path, content
// type, current remote reference, and how to set that reference.
type artifactRecord struct {
	path        string
	contentType string
	remote      *ArtifactRemote
	set         func(*ArtifactRemote)
}

// artifactRecords are the records of every artifact the local record files
// reference, and the files to write back.
type artifactRecords struct {
	byDigest    map[string][]artifactRecord
	notDigested []string
	evidence    *Evidence
	ui          map[string]*UiResultsFile
	inventories map[string]*UiAdapterInventoryV1
	root        string
	evidenceAt  string
}

// collectArtifacts reads the attachments of the evidence file, the media
// references of the UI results and preview results, the thumbnails of the
// stored inventories, and the design files of provider file.
//
// @implements req.artifactstorage.bd85c6dc64cb
func collectArtifacts(root, evidencePath string) artifactRecords {
	records := artifactRecords{
		byDigest: map[string][]artifactRecord{}, ui: map[string]*UiResultsFile{},
		inventories: map[string]*UiAdapterInventoryV1{}, root: root,
		evidenceAt: resolveWithin(root, choose(evidencePath != "", evidencePath, defaultEvidencePath)),
	}
	records.collectEvidence()
	for _, path := range []string{uiResultsPath, uiPreviewResultsPath} {
		records.collectUIResults(path)
	}
	records.collectInventoryThumbnails()
	records.collectDesignImages()
	sort.Strings(records.notDigested)
	return records
}

// collectEvidence adds the attachments of the evidence file.
func (records *artifactRecords) collectEvidence() {
	var evidence Evidence
	if !readJSON(records.evidenceAt, &evidence) {
		return
	}
	records.evidence = &evidence
	for execution := range evidence.Executions {
		for index := range evidence.Executions[execution].Attachments {
			attachment := &evidence.Executions[execution].Attachments[index]
			if attachment.Digest == "" {
				records.notDigested = append(records.notDigested, attachment.Path)
				continue
			}
			records.add(attachment.Digest, artifactRecord{
				path: attachment.Path, contentType: attachment.ContentType, remote: attachment.Remote,
				set: func(remote *ArtifactRemote) { attachment.Remote = remote },
			})
		}
	}
}

// collectUIResults adds the media references of one UI results file.
func (records *artifactRecords) collectUIResults(path string) {
	var file UiResultsFile
	if !readJSON(filepath.Join(records.root, filepath.FromSlash(path)), &file) {
		return
	}
	records.ui[path] = &file
	for index := range file.Captures {
		for _, reference := range file.Captures[index].mediaRoles() {
			if media := reference.media; media != nil {
				records.add(media.Digest, artifactRecord{
					path: media.Ref, contentType: media.MediaType, remote: media.Remote,
					set: func(remote *ArtifactRemote) { media.Remote = remote },
				})
			}
		}
	}
}

func (records *artifactRecords) add(digest string, record artifactRecord) {
	records.byDigest[digest] = append(records.byDigest[digest], record)
}

// contentType is the first recorded content type of a digest, or the
// generic binary type.
func (records artifactRecords) contentType(digest string) string {
	for _, record := range records.byDigest[digest] {
		if record.contentType != "" {
			return record.contentType
		}
	}
	return "application/octet-stream"
}

// write writes back every record file whose records changed, each atomically.
func (records artifactRecords) write(before map[string]string) error {
	files := map[string]any{}
	if records.evidence != nil {
		files[records.evidenceAt] = records.evidence
	}
	for path, file := range records.ui {
		files[filepath.Join(records.root, filepath.FromSlash(path))] = file
	}
	for path, inventory := range records.inventories {
		files[path] = inventory
	}
	for path, value := range files {
		content, _ := MarshalDeterministic(value)
		if string(content) == before[path] {
			continue
		}
		if err := writeJSON(path, value); err != nil {
			return err
		}
	}
	return nil
}

// snapshot is the serialized record files, to tell which ones changed.
func (records artifactRecords) snapshot() map[string]string {
	files := map[string]string{}
	if records.evidence != nil {
		content, _ := MarshalDeterministic(records.evidence)
		files[records.evidenceAt] = string(content)
	}
	for path, file := range records.ui {
		content, _ := MarshalDeterministic(file)
		files[filepath.Join(records.root, filepath.FromSlash(path))] = string(content)
	}
	for path, inventory := range records.inventories {
		content, _ := MarshalDeterministic(inventory)
		files[path] = string(content)
	}
	return files
}

// ArtifactOutcome is what a push did with one artifact.
type ArtifactOutcome struct {
	Digest   string `json:"digest,omitempty"`
	Key      string `json:"key,omitempty"`
	Path     string `json:"path"`
	Outcome  string `json:"outcome"`
	Status   int    `json:"status,omitempty"`
	Code     string `json:"code,omitempty"`
	Attempts int    `json:"attempts,omitempty"`
	Reason   string `json:"reason,omitempty"`
	// size is the checked local file's byte size.
	size int64
}

// ArtifactPushResult is the result of `stele artifacts push`.
type ArtifactPushResult struct {
	Endpoint string `json:"endpoint"`
	Bucket   string `json:"bucket"`
	Prefix   string `json:"prefix,omitempty"`
	DryRun   bool   `json:"dryRun"`
	// Compatibility is the form the run's uploads ended in, conditional or
	// plain, and FellBack whether the service rejected the conditional form.
	Compatibility string            `json:"compatibility,omitempty"`
	FellBack      bool              `json:"fellBack,omitempty"`
	Artifacts     []ArtifactOutcome `json:"artifacts"`
	Totals        map[string]int    `json:"totals"`
}

// artifactPushRequest selects what a push handles and how.
type artifactPushRequest struct {
	root, evidencePath string
	config             *ArtifactStorageConfig
	digests            []string
	dryRun             bool
}

// pushArtifacts uploads every selected artifact once, by content, and
// records where each is stored. It checks every local file first, never
// overwrites or deletes an object, and stops after an access denial.
//
// @implements req.artifactstorage.bd85c6dc64cb
// @implements req.artifactstorage.894887971121
func pushArtifacts(request artifactPushRequest) (ArtifactPushResult, error) {
	config := request.config
	result := ArtifactPushResult{
		Endpoint: config.Endpoint, Bucket: config.Bucket, Prefix: config.Prefix, DryRun: request.dryRun,
		Artifacts: []ArtifactOutcome{}, Totals: map[string]int{},
	}
	records := collectArtifacts(request.root, request.evidencePath)
	for _, digest := range request.digests {
		if _, known := records.byDigest[digest]; !known {
			return result, fmt.Errorf("%s: no local record references this artifact", digest)
		}
	}
	var store artifactStore
	if !request.dryRun {
		credentials, err := readArtifactCredentials(artifactLookup)
		if err != nil {
			return result, err
		}
		store = artifactStore{config: config, signer: sigv4Signer{credentials: credentials, region: config.Region}}
	}
	if len(request.digests) == 0 {
		for _, path := range records.notDigested {
			result.Artifacts = append(result.Artifacts, ArtifactOutcome{Path: path, Outcome: artifactNotDigested})
		}
	}
	before := records.snapshot()
	stopped := false
	form := newArtifactForm(config)
	for _, digest := range sortedDigests(records, request.digests) {
		var outcome ArtifactOutcome
		outcome, stopped = pushArtifact(request, store, form, records, digest, stopped)
		result.Artifacts = append(result.Artifacts, outcome)
	}
	for _, artifact := range result.Artifacts {
		result.Totals[artifact.Outcome]++
	}
	if request.dryRun {
		return result, nil
	}
	result.Compatibility, result.FellBack = choose(form.plain, "plain", "conditional"), form.fellBack
	return result, records.write(before)
}

// pushArtifact checks and stores one digest, unless an earlier denial
// stopped the run, and records where it is stored. It returns the outcome
// and whether the run is now stopped.
func pushArtifact(request artifactPushRequest, store artifactStore, form *artifactForm, records artifactRecords,
	digest string, stopped bool,
) (ArtifactOutcome, bool) {
	config := request.config
	outcome := checkArtifact(request.root, config, digest, records.byDigest[digest])
	switch {
	case outcome.Outcome != artifactReady || request.dryRun:
	case stopped:
		outcome.Outcome = artifactNotAttempted
	default:
		path := filepath.Join(request.root, filepath.FromSlash(outcome.Path))
		stopped = storeArtifact(store, form, &outcome, path, records.contentType(digest))
	}
	if outcome.Outcome == artifactUploaded || outcome.Outcome == artifactPresent {
		remote := &ArtifactRemote{Endpoint: config.Endpoint, Bucket: config.Bucket, Key: outcome.Key}
		for _, record := range records.byDigest[digest] {
			if record.set != nil {
				record.set(remote)
			}
		}
	}
	return outcome, stopped
}

// sortedDigests lists the selected digests, or every digest, in order.
func sortedDigests(records artifactRecords, selected []string) []string {
	digests := make([]string, 0, len(records.byDigest))
	for digest := range records.byDigest {
		if len(selected) == 0 || contains(selected, digest) {
			digests = append(digests, digest)
		}
	}
	sort.Strings(digests)
	return digests
}

// checkArtifact checks a digest's local files before any request: the first
// record path whose file exists within the bound and matches the digest is
// ready; otherwise the first path's problem is the outcome.
//
// @implements req.artifactstorage.bd85c6dc64cb
func checkArtifact(root string, config *ArtifactStorageConfig, digest string,
	records []artifactRecord,
) ArtifactOutcome {
	paths := make([]string, 0, len(records))
	for _, record := range records {
		if !contains(paths, record.path) {
			paths = append(paths, record.path)
		}
	}
	sort.Strings(paths)
	outcome := ArtifactOutcome{Digest: digest, Key: config.objectKey(digest), Path: paths[0]}
	if !uiDigestPattern.MatchString(digest) {
		outcome.Outcome = artifactNotDigested
		return outcome
	}
	for index, path := range paths {
		checked, size := localArtifactOutcome(root, path, digest, config.MaxObjectBytes)
		if index == 0 || checked == artifactReady {
			outcome.Path, outcome.Outcome, outcome.size = path, checked, size
		}
		if checked == artifactReady {
			break
		}
	}
	return outcome
}

// localArtifactOutcome reads at most max plus one byte of a contained file
// and compares its digest.
func localArtifactOutcome(root, path, digest string, limit int64) (string, int64) {
	absolute, problem := containedPath(root, path)
	if problem != "" {
		return artifactMissing, 0
	}
	file, err := os.Open(absolute)
	if err != nil {
		return artifactMissing, 0
	}
	defer func() { _ = file.Close() }()
	hash := sha256.New()
	read, err := io.Copy(hash, io.LimitReader(file, limit+1))
	switch {
	case err != nil:
		return artifactMissing, 0
	case read > limit:
		return artifactTooLarge, read
	case "sha256:"+hex.EncodeToString(hash.Sum(nil)) != digest:
		return artifactChanged, read
	}
	return artifactReady, read
}

// artifactForm is how the PUTs of a push look: conditional, with
// If-None-Match and the checksum header, until a fallback, or plain.
type artifactForm struct {
	compatibility   string
	plain, fellBack bool
}

// newArtifactForm starts a push in the configured form.
func newArtifactForm(config *ArtifactStorageConfig) *artifactForm {
	return &artifactForm{compatibility: config.Compatibility, plain: config.Compatibility == artifactCompatiblePlain}
}

// storeArtifact checks for the object and uploads it when absent. It returns
// whether the service denied access, which stops the run. With auto
// compatibility, a conditional PUT the service rejects as unsupported is
// followed by one fresh HEAD and, while the key is still absent, one plain
// PUT; the rest of the run is plain.
//
// @implements req.artifactstorage.bd85c6dc64cb
func storeArtifact(store artifactStore, form *artifactForm, outcome *ArtifactOutcome, path,
	contentType string,
) bool {
	answer := store.exists(outcome.Key)
	if answer.status == http.StatusNotFound {
		answer = uploadAbsent(store, form, outcome, path, contentType)
	}
	if answer.status >= 200 && answer.status < 300 {
		outcome.Outcome, outcome.Attempts = choose(answer.created, artifactUploaded, artifactPresent), answer.attempts
		return false
	}
	outcome.Outcome, outcome.Status, outcome.Code = artifactFailed, answer.status, answer.code
	outcome.Attempts, outcome.Reason = answer.attempts, answer.problem()
	return answer.denied()
}

// uploadAbsent sends the PUT of an artifact whose key a HEAD did not find,
// in the run's form, and falls back from a rejected conditional form under
// auto compatibility. A 412 means another job stored it.
func uploadAbsent(store artifactStore, form *artifactForm, outcome *ArtifactOutcome, path,
	contentType string,
) storeAnswer {
	put := func(conditional bool) func() (*http.Request, error) {
		return store.putRequest(outcome.Key, path, outcome.Digest, contentType, outcome.size, conditional)
	}
	answer := store.send(put(!form.plain))
	if !form.plain && answer.rejectsConditional() && form.compatibility != artifactCompatibleStrict {
		form.plain, form.fellBack = true, true
		answer = store.once(func() (*http.Request, error) {
			return store.request(http.MethodHead, outcome.Key, nil, nil, 0, sha256Empty)
		})
		if answer.status != http.StatusNotFound {
			return answer
		}
		answer = store.once(put(false))
	}
	answer.created = answer.status >= 200 && answer.status < 300
	if answer.status == http.StatusPreconditionFailed {
		answer.status = http.StatusOK
	}
	return answer
}

// artifactOutcomeMarks are the terminal marks of push outcomes.
var artifactOutcomeMarks = map[string]string{
	artifactUploaded: markPass, artifactPresent: markPass, artifactReady: "○",
}

// renderArtifactPush prints one line per artifact and the totals.
func renderArtifactPush(writer io.Writer, result ArtifactPushResult) {
	var out strings.Builder
	location := strings.Join(nonEmptyStrings(result.Bucket, result.Prefix), "/")
	fmt.Fprintf(&out, "stele %s · artifacts push%s · %s %s\n", Version, choose(result.DryRun, " --dry-run", ""),
		result.Endpoint, location)
	if len(result.Artifacts) == 0 {
		out.WriteString("  No local record references an artifact.\n")
	}
	for _, artifact := range result.Artifacts {
		mark := artifactOutcomeMarks[artifact.Outcome]
		if mark == "" {
			mark = markFail
		}
		line := fmt.Sprintf("  %s %-14s %s  %s", mark, artifact.Outcome, choose(artifact.Digest != "",
			artifact.Digest, "(no digest)"), artifact.Path)
		if result.DryRun && artifact.Key != "" {
			line += "  → " + artifact.Key
		}
		if artifact.Reason != "" {
			line += fmt.Sprintf(" — %s after %d attempt%s", artifact.Reason, artifact.Attempts,
				choose(artifact.Attempts == 1, "", "s"))
		}
		out.WriteString(line + "\n")
	}
	outcomes := make([]string, 0, len(result.Totals))
	for outcome := range result.Totals {
		outcomes = append(outcomes, outcome)
	}
	sort.Strings(outcomes)
	totals := make([]string, 0, len(outcomes))
	for _, outcome := range outcomes {
		totals = append(totals, fmt.Sprintf("%d %s", result.Totals[outcome], outcome))
	}
	if len(totals) > 0 {
		fmt.Fprintf(&out, "Artifacts: %s\n", strings.Join(totals, " · "))
	}
	if result.FellBack {
		out.WriteString("Storage rejected conditional uploads; the rest of the run used HEAD, then PUT without " +
			"If-None-Match and x-amz-checksum-sha256.\n")
	}
	_, _ = io.WriteString(writer, out.String())
}

// nonEmptyStrings drops empty values.
func nonEmptyStrings(values ...string) []string {
	kept := make([]string, 0, len(values))
	for _, value := range values {
		if value != "" {
			kept = append(kept, value)
		}
	}
	return kept
}

// pushSucceeded tells whether every artifact is stored, or ready in a dry
// run.
func pushSucceeded(result ArtifactPushResult) bool {
	for _, artifact := range result.Artifacts {
		stored := artifact.Outcome == artifactUploaded || artifact.Outcome == artifactPresent
		if !stored && (!result.DryRun || artifact.Outcome != artifactReady) {
			return false
		}
	}
	return true
}

// digestAttachments records the digest and size of each attachment file as
// the run left it. An attachment that cannot be read keeps no digest, and
// no outcome changes.
//
// @implements req.artifactstorage.99ed6626e40e
func digestAttachments(root string, executions []TestExecution) {
	for execution := range executions {
		for index := range executions[execution].Attachments {
			attachment := &executions[execution].Attachments[index]
			absolute, problem := containedPath(root, attachment.Path)
			file, err := os.Open(absolute)
			if problem != "" || err != nil {
				continue
			}
			hash := sha256.New()
			read, err := io.Copy(hash, file)
			_ = file.Close()
			if err == nil {
				attachment.Digest = "sha256:" + hex.EncodeToString(hash.Sum(nil))
				attachment.Bytes = read
			}
		}
	}
}
