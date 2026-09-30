package stele

import (
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
)

// archivedChangePattern is an archive folder: its date and change identity.
var archivedChangePattern = regexp.MustCompile(`^(\d{4}-\d{2}-\d{2})-([A-Za-z0-9][A-Za-z0-9._-]*)$`)

// workspaceChanges is the change list of a workspace host.
type workspaceChanges struct {
	Revision string                   `json:"revision,omitempty"`
	Dirty    bool                     `json:"dirty"`
	Changes  []workspaceActiveChange  `json:"changes"`
	Archived []workspaceArchiveChange `json:"archived"`
}

// workspaceActiveChange is one active change with its stage and tasks.
type workspaceActiveChange struct {
	ID       string       `json:"id"`
	Stage    string       `json:"stage"`
	Tasks    ProjectTasks `json:"tasks"`
	Archived bool         `json:"archived"`
}

// workspaceArchiveChange is one archived change: its identity, archive
// folder, date, and the capabilities its delta specifications name.
type workspaceArchiveChange struct {
	ID           string   `json:"id"`
	ArchivedAs   string   `json:"archivedAs"`
	Date         string   `json:"date"`
	Capabilities []string `json:"capabilities"`
}

// changes lists the project's active changes from the project snapshot and
// its archived changes, newest first.
//
// @implements req.workspacehost.3914c0e1ddec
func (host *reviewHostHandler) changes(response http.ResponseWriter, request *http.Request) {
	if !host.allowGet(response, request) {
		return
	}
	project, err := host.config.backend.GetProject(request.Context(), mcpProjectInput{Outline: true})
	if err != nil {
		writeWorkspaceError(response, http.StatusBadRequest, "failed", err.Error())
		return
	}
	result := workspaceChanges{
		Revision: project.Revision, Dirty: project.Repository.Dirty,
		Changes: make([]workspaceActiveChange, 0, len(project.Changes)), Archived: archivedChanges(host.config.root),
	}
	for _, change := range project.Changes {
		active := workspaceActiveChange{ID: change.ID, Stage: change.Stage}
		if change.Basis != nil {
			active.Tasks = change.Basis.Tasks
		}
		result.Changes = append(result.Changes, active)
	}
	sort.Slice(result.Changes, func(left, right int) bool { return result.Changes[left].ID < result.Changes[right].ID })
	writeHostJSON(response, result)
}

// archivedChanges lists the folders under openspec/changes/archive, newest
// first and by identity within a date, without following symbolic links.
func archivedChanges(root string) []workspaceArchiveChange {
	archive := filepath.Join(root, "openspec", "changes", "archive")
	entries, _ := os.ReadDir(archive) // A project without an archive has no archived changes.
	changes := make([]workspaceArchiveChange, 0, len(entries))
	for _, entry := range entries {
		match := archivedChangePattern.FindStringSubmatch(entry.Name())
		if match == nil || !entry.IsDir() {
			continue
		}
		changes = append(changes, workspaceArchiveChange{
			ID: match[2], ArchivedAs: entry.Name(), Date: match[1],
			Capabilities: archivedCapabilities(filepath.Join(archive, entry.Name())),
		})
	}
	sort.SliceStable(changes, func(left, right int) bool {
		if changes[left].Date != changes[right].Date {
			return changes[left].Date > changes[right].Date
		}
		return changes[left].ID < changes[right].ID
	})
	return changes
}

// archivedCapabilities are the capabilities with a delta specification in
// an archive folder.
func archivedCapabilities(folder string) []string {
	entries, _ := os.ReadDir(filepath.Join(folder, "specs")) // A change without delta specifications names none.
	capabilities := make([]string, 0, len(entries))
	for _, entry := range entries {
		info, err := os.Lstat(filepath.Join(folder, "specs", entry.Name(), "spec.md"))
		if entry.IsDir() && err == nil && info.Mode().IsRegular() {
			capabilities = append(capabilities, entry.Name())
		}
	}
	return capabilities
}
