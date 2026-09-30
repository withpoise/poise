package stele

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// historyFixture is a project with two archived changes that touched the
// demo capability.
func historyFixture(t *testing.T) string {
	t.Helper()
	root := reviewFixture(t)
	older := "openspec/changes/archive/2026-08-01-first/"
	writeFixture(t, root, older+"proposal.md", "## Why\n\nFirst.\n")
	writeFixture(t, root, older+"specs/demo/spec.md", "## ADDED Requirements\n")
	newer := "openspec/changes/archive/2026-09-10-second/"
	writeFixture(t, root, newer+"proposal.md", "## Why\n\nSecond.\n")
	writeFixture(t, root, newer+"tasks.md", "- [x] 1.1 Done\n")
	writeFixture(t, root, newer+"linkage-plan.json", "{\"schemaVersion\":2}\n")
	writeFixture(t, root, newer+"approval-log.json", "\x00binary")
	writeFixture(t, root, newer+"specs/demo/spec.md", "## MODIFIED Requirements\n")
	writeFixture(t, root, newer+"specs/other/spec.md", "## ADDED Requirements\n")
	outside := filepath.Join(t.TempDir(), "design.md")
	writeFixture(t, filepath.Dir(outside), "design.md", "outside\n")
	if err := os.Symlink(outside, filepath.Join(root, filepath.FromSlash(newer+"design.md"))); err != nil {
		t.Fatal(err)
	}
	writeFixture(t, root, "openspec/specs/current/spec.md", "# Current\n")
	return root
}

// @verifies scn.workspacehost.003b1bf74191.unit
func TestWorkspaceHostReadsAnArchivedChangesDocuments(t *testing.T) {
	root := historyFixture(t)
	_, page := diskWorkspaceHost(t, root)
	for _, id := range []string{"second", "2026-09-10-second"} {
		status, body := hostGet(t, page, "api/history?change="+id)
		var documents workspaceArchivedDocuments
		if status != http.StatusOK || json.Unmarshal(body, &documents) != nil {
			t.Fatalf("%s: %d %s", id, status, body)
		}
		keys := make([]string, 0, len(documents.Documents))
		for key := range documents.Documents {
			keys = append(keys, key)
		}
		slices.Sort(keys)
		if documents.ArchivedAs != "2026-09-10-second" || documents.Date != "2026-09-10" ||
			!slices.Equal(keys, []string{"linkagePlan", "proposal", "tasks"}) ||
			documents.Documents["proposal"] != "## Why\n\nSecond.\n" || len(documents.Specs) != 2 ||
			documents.Specs[0] != (workspaceArchivedSpec{
				Capability: "demo", Path: "specs/demo/spec.md", Content: "## MODIFIED Requirements\n",
			}) || documents.Specs[1].Capability != "other" {
			t.Fatalf("%s: %s", id, body)
		}
	}
	for _, path := range []string{"api/history?change=missing", "api/history", "api/history?change="} {
		if status, body := hostGet(t, page, path); status != http.StatusNotFound ||
			workspaceErrorCode(t, body) != "unavailable" {
			t.Fatalf("%s: %d %s", path, status, body)
		}
	}
	if status, _ := hostPost(t, page, "api/history", map[string]any{}); status != http.StatusMethodNotAllowed {
		t.Fatalf("POST history: %d", status)
	}
}

// @verifies scn.workspacehost.b86b486ab214.unit
func TestWorkspaceHostNavigatesFromACapabilityToItsHistory(t *testing.T) {
	root := historyFixture(t)
	_, page := diskWorkspaceHost(t, root)
	status, body := hostGet(t, page, "api/history?capability=demo")
	var history workspaceCapabilityHistory
	if status != http.StatusOK || json.Unmarshal(body, &history) != nil || history.Capability != "demo" ||
		len(history.Changes) != 2 || history.Changes[0].ArchivedAs != "2026-09-10-second" ||
		history.Changes[1].ArchivedAs != "2026-08-01-first" || history.Changes[1].Date != "2026-08-01" {
		t.Fatalf("demo history: %d %s", status, body)
	}
	status, body = hostGet(t, page, "api/history?capability=current")
	if status != http.StatusOK || json.Unmarshal(body, &history) != nil || len(history.Changes) != 0 ||
		history.Changes == nil {
		t.Fatalf("current capability history: %d %s", status, body)
	}
	for _, capability := range []string{"missing", "../current", ""} {
		if status, body := hostGet(t, page, "api/history?capability="+capability); status != http.StatusNotFound ||
			workspaceErrorCode(t, body) != "unavailable" {
			t.Fatalf("%q: %d %s", capability, status, body)
		}
	}
}
