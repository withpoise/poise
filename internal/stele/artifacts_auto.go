package stele

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// artifactWarnings receives the warnings of an automatic upload when the
// caller names no writer, such as the review host's run action.
var artifactWarnings io.Writer = os.Stderr

// artifactAutoUpload is what the automatic upload after a run did: the
// artifacts it selected and those it did not store. It exists only when
// storage is configured and uploads automatically.
type artifactAutoUpload struct {
	required  bool
	selected  int
	notStored int
}

// exitCode turns a successful command's exit code into 1 when storage is
// required and an artifact of its run is not stored.
//
// @implements req.artifactstorage.46d060d68067
func (upload *artifactAutoUpload) exitCode(code int) int {
	if code == 0 && upload != nil && upload.required && upload.notStored > 0 {
		return 1
	}
	return code
}

// uploadRecorded stores the artifacts that the records a run just wrote
// reference, with the rules of `stele artifacts push` for those digests. It
// reports each artifact it did not store, and a total, as warnings; it
// never changes an outcome.
//
// @implements req.artifactstorage.46d060d68067
func uploadRecorded(root, evidencePath string, config *ArtifactStorageConfig, digests []string,
	warnings io.Writer,
) *artifactAutoUpload {
	if config == nil || config.Upload == artifactUploadManual {
		return nil
	}
	selected := make([]string, 0, len(digests))
	for _, digest := range digests {
		if uiDigestPattern.MatchString(digest) {
			selected = append(selected, digest)
		}
	}
	slices.Sort(selected)
	selected = slices.Compact(selected)
	if len(selected) == 0 {
		return nil
	}
	if warnings == nil {
		warnings = artifactWarnings
	}
	upload := &artifactAutoUpload{required: config.Upload == artifactUploadRequired, selected: len(selected)}
	result, err := pushArtifacts(artifactPushRequest{
		root: root, evidencePath: evidencePath, config: config, digests: selected,
	})
	if err != nil {
		upload.notStored = len(selected)
		_, _ = fmt.Fprintf(warnings, "stele: warning: %s\n", err)
	}
	for _, artifact := range result.Artifacts {
		if artifact.Outcome == artifactUploaded || artifact.Outcome == artifactPresent {
			continue
		}
		upload.notStored++
		_, _ = fmt.Fprintf(warnings, "stele: warning: artifact not stored: %s %s %s%s\n", artifact.Outcome,
			artifact.Digest, artifact.Path, choose(artifact.Reason != "", " — "+artifact.Reason, ""))
	}
	if upload.notStored == 0 {
		return upload
	}
	message := fmt.Sprintf("%s not stored in artifact storage; run `stele artifacts push` to retry",
		plural(upload.notStored, "artifact"))
	_, _ = fmt.Fprintf(warnings, "stele: warning: %s\n", message)
	if artifactLookup("GITHUB_ACTIONS") == "true" {
		_, _ = fmt.Fprintln(warnings, workflowCommand("warning", "", 0, "Stele artifact storage", message))
	}
	return upload
}

// attachmentDigests lists the digests of a run's attachments.
func attachmentDigests(executions []TestExecution) []string {
	digests := make([]string, 0)
	for _, execution := range executions {
		for _, attachment := range execution.Attachments {
			digests = append(digests, attachment.Digest)
		}
	}
	return digests
}

// capturedDigests lists the media digests of the captures a UI capture
// requested, as its results file stores them.
func capturedDigests(root string, request UiAdapterRequestV1) []string {
	requested := make(map[string]bool, len(request.Captures))
	for _, capture := range request.Captures {
		requested[capture.ID] = true
	}
	digests := make([]string, 0)
	path := choose(request.Preview, uiPreviewResultsPath, uiResultsPath)
	for _, capture := range readUIResultsFile(diskFiles{}, root, path) {
		for _, reference := range capture.mediaRoles() {
			if requested[capture.Capture] && reference.media != nil {
				digests = append(digests, reference.media.Digest)
			}
		}
	}
	return digests
}

// discoveredDigests lists the thumbnails of the inventories a discovery
// stored and, for scopes of provider file, their design files.
func discoveredDigests(root string, request UiAdapterRequestV1, outcomes []uiOutcome) []string {
	current := make(map[string]bool, len(outcomes))
	for _, outcome := range outcomes {
		current[outcome.ID] = outcome.State == "current"
	}
	digests := make([]string, 0)
	for _, scope := range request.Scopes {
		if current[scope.ID] {
			digests = append(digests, inventoryDigests(root, scope)...)
		}
	}
	return digests
}

// inventoryDigests lists the thumbnails of a scope's stored inventory and,
// for a scope of provider file, its design files.
func inventoryDigests(root string, scope UiRequestScope) []string {
	file := scope.Design.Provider == uiFileProvider
	digests := make([]string, 0)
	if file {
		digests = append(digests, scope.Design.Digest)
	}
	var inventory UiAdapterInventoryV1
	readJSON(filepath.Join(root, filepath.FromSlash(uiInventoryArtifacts), scope.ID+".json"), &inventory)
	for _, member := range inventory.Members {
		for _, cell := range member.Designs {
			if cell.Thumbnail != nil {
				digests = append(digests, cell.Thumbnail.Digest)
			}
			if file && strings.TrimSpace(cell.Locator) != "" {
				digests = append(digests, cell.Digest)
			}
		}
	}
	return digests
}
