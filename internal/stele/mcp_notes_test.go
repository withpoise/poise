package stele

import (
	"slices"
	"strings"
	"testing"
)

// @verifies scn.reviewerannotations.fbf7af32d745.unit
func TestMCPListsTheOpenNotesWithTheirCurrentText(t *testing.T) {
	root, ids := annotationsFixture(t)
	_, session := mcpRealBackend(t, root)
	var list NoteList
	mcpDecode(t, callMCPTool(t, session, "stele_list_annotations", map[string]any{"change": "example"}), &list)
	if len(list.Annotations) != 2 || list.Annotations[0].ID != ids[0] || list.Annotations[1].ID != ids[1] {
		t.Fatalf("list = %#v", list)
	}
	changed, matching := list.Annotations[0], list.Annotations[1]
	if changed.Anchor.Quote != "a value is stored" || changed.Current.Status != anchorChanged ||
		changed.Current.Fallback != anchorScenario || !strings.Contains(changed.Current.Text, "x is stored") ||
		matching.Current.Status != anchorMatches || matching.Current.Text != "- **WHEN** x is stored" {
		t.Fatalf("changed = %#v, matching = %#v", changed, matching)
	}
	var everything NoteList
	mcpDecode(t, callMCPTool(t, session, "stele_list_annotations", map[string]any{}), &everything)
	if len(everything.Annotations) != 3 {
		t.Fatalf("all = %d", len(everything.Annotations))
	}
}

// @verifies scn.reviewerannotations.495ca8b3ba78.unit
func TestMCPClearsTheNotesAnAgentAddressed(t *testing.T) {
	root, ids := annotationsFixture(t)
	_, session := mcpRealBackend(t, root)
	var cleared NotesCleared
	mcpDecode(t, callMCPTool(t, session, "stele_clear_annotations", map[string]any{"ids": []string{ids[0]}}), &cleared)
	if !slices.Equal(cleared.Cleared, []string{ids[0]}) {
		t.Fatalf("cleared = %#v", cleared)
	}
	refused := callMCPTool(t, session, "stele_clear_annotations", map[string]any{"ids": []string{"ann-nothing"}})
	if !refused.IsError || !strings.Contains(mcpResultText(t, refused), "ann-nothing") {
		t.Fatalf("unknown ID = %#v", refused)
	}
	mcpDecode(t, callMCPTool(t, session, "stele_clear_annotations", map[string]any{"change": "example"}), &cleared)
	if !slices.Equal(cleared.Cleared, []string{ids[1]}) || len(mustListAnnotations(t, root, "")) != 1 {
		t.Fatalf("by change = %#v", cleared)
	}
	if neither := callMCPTool(t, session, "stele_clear_annotations", map[string]any{}); !neither.IsError {
		t.Fatal("a clearing without a selector was accepted")
	}
	tools, err := session.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range tools.Tools {
		if strings.Contains(tool.Name, "annotation") && tool.Name != "stele_list_annotations" &&
			tool.Name != "stele_clear_annotations" {
			t.Errorf("unexpected tool %s", tool.Name)
		}
	}
}
