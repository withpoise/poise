package stele

import (
	"net/http"
	"os"
	"path/filepath"
)

// archivedDocumentFiles are the documents of an archived change the history
// route serves, by their key in the response.
var archivedDocumentFiles = [][2]string{
	{"proposal", "proposal.md"},
	{"design", "design.md"},
	{"tasks", "tasks.md"},
	{"linkagePlan", "linkage-plan.json"},
	{"approvalLog", "approval-log.json"},
}

// workspaceArchivedDocuments is an archived change with its documents.
type workspaceArchivedDocuments struct {
	workspaceArchiveChange
	Documents map[string]string       `json:"documents"`
	Specs     []workspaceArchivedSpec `json:"specs"`
}

// workspaceArchivedSpec is one delta specification of an archived change.
type workspaceArchivedSpec struct {
	Capability string `json:"capability"`
	Path       string `json:"path"`
	Content    string `json:"content"`
}

// workspaceCapabilityHistory lists the archived changes that touched a
// capability, newest first.
type workspaceCapabilityHistory struct {
	Capability string                   `json:"capability"`
	Changes    []workspaceArchiveChange `json:"changes"`
}

// history serves an archived change's documents, or the archived changes
// that touched a capability.
//
// @implements req.workspacehost.606788b976be
func (host *reviewHostHandler) history(response http.ResponseWriter, request *http.Request) {
	if !host.allowGet(response, request) {
		return
	}
	query := request.URL.Query()
	archived := archivedChanges(host.config.root)
	if query.Has("capability") {
		capability := query.Get("capability")
		result := workspaceCapabilityHistory{Capability: capability, Changes: []workspaceArchiveChange{}}
		for _, change := range archived {
			if contains(change.Capabilities, capability) {
				result.Changes = append(result.Changes, change)
			}
		}
		if len(result.Changes) == 0 && !currentCapability(host.config.root, capability) {
			writeWorkspaceError(response, http.StatusNotFound, "unavailable", "No such capability.")
			return
		}
		writeHostJSON(response, result)
		return
	}
	id := query.Get("change")
	for _, change := range archived {
		if id != "" && (change.ArchivedAs == id || change.ID == id) {
			writeHostJSON(response, archivedDocuments(host.config.root, change))
			return
		}
	}
	writeWorkspaceError(response, http.StatusNotFound, "unavailable", "No such archived change.")
}

// currentCapability reports whether a capability is a current
// specification.
func currentCapability(root, capability string) bool {
	if !workspaceChangePattern.MatchString(capability) {
		return false
	}
	info, err := os.Lstat(filepath.Join(root, "openspec", "specs", capability, "spec.md"))
	return err == nil && info.Mode().IsRegular()
}

// archivedDocuments reads an archived change's documents and delta
// specifications that exist, inside its folder.
func archivedDocuments(root string, change workspaceArchiveChange) workspaceArchivedDocuments {
	folder := "openspec/changes/archive/" + change.ArchivedAs + "/"
	result := workspaceArchivedDocuments{
		workspaceArchiveChange: change, Documents: map[string]string{}, Specs: []workspaceArchivedSpec{},
	}
	for _, document := range archivedDocumentFiles {
		if content, ok := readArchivedFile(root, folder+document[1]); ok {
			result.Documents[document[0]] = content
		}
	}
	for _, capability := range change.Capabilities {
		path := "specs/" + capability + "/spec.md"
		if content, ok := readArchivedFile(root, folder+path); ok {
			result.Specs = append(result.Specs, workspaceArchivedSpec{
				Capability: capability, Path: path, Content: content,
			})
		}
	}
	return result
}

// readArchivedFile reads a regular text file of at most 1 MiB that is no
// symbolic link.
func readArchivedFile(root, reference string) (string, bool) {
	info, err := os.Lstat(filepath.Join(root, filepath.FromSlash(reference)))
	if err != nil || !info.Mode().IsRegular() {
		return "", false
	}
	content, problem, err := readContained(root, reference, hostSourceLimit)
	if problem != "" || err != nil || !hostText(content) {
		return "", false
	}
	return string(content), true
}
