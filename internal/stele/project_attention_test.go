package stele

import (
	"fmt"
	"slices"
	"testing"
)

// @verifies scn.projectsnapshot.ec49e6855279.unit
func TestProjectAttentionIsOrderedAcrossTheProject(t *testing.T) {
	specs := ReviewScope{Kind: "specs", ID: "specs"}
	collected := []ProjectAttentionItem{
		{Scope: specs, Class: attentionMissing, Code: "evidence-missing", Target: ReviewTarget{Kind: "scenario"}},
		{Scope: specs, Class: attentionFailure, Code: "execution-failed", Target: ReviewTarget{Kind: "evidence"}},
	}
	collected = append(collected, changeAttention(ReviewScope{Kind: "change", ID: "alpha"}, ProjectStageBasis{
		PlanApproval: ProjectPlanApproval{Status: "approved", Approved: 1, Total: 1},
		Verdicts:     ReportVerdicts{Execution: "stale"}, HumanReview: "not-reviewed",
	})...)
	collected = append(collected, changeAttention(ReviewScope{Kind: "change", ID: "bravo"}, ProjectStageBasis{
		PlanApproval: ProjectPlanApproval{Status: "unapproved", Total: 1},
		Verdicts:     ReportVerdicts{Execution: "not-run"}, HumanReview: "not-reviewed",
	})...)
	ordered, total := orderProjectAttention(collected)
	codes := make([]string, 0, len(ordered))
	for _, item := range ordered {
		codes = append(codes, item.Scope.ID+":"+item.Code)
		if item.Class == "" || (item.Scope.Kind == "change" && item.Reason == "") {
			t.Fatalf("item without class or reason: %#v", item)
		}
	}
	want := []string{
		"specs:execution-failed", "alpha:evidence-stale", "specs:evidence-missing", "bravo:plan-unapproved",
	}
	if !slices.Equal(codes, want) || total != 4 {
		t.Fatalf("attention = %q (%d), want %q", codes, total, want)
	}
}

// @verifies scn.projectsnapshot.c012ff27443e.unit
func TestProjectAttentionIsCappedWithItsTotal(t *testing.T) {
	items := make([]ProjectAttentionItem, 0, 130)
	for position := range 130 {
		class := attentionMissing
		if position >= 65 {
			class = attentionFailure
		}
		items = append(items, ProjectAttentionItem{Class: class, Code: fmt.Sprintf("item-%03d", position)})
	}
	ordered, total := orderProjectAttention(items)
	if total != 130 || len(ordered) != projectAttentionLimit || ordered[0].Code != "item-065" ||
		ordered[64].Code != "item-129" || ordered[65].Code != "item-000" {
		t.Fatalf("capped attention = %d of %d, first %q", len(ordered), total, ordered[0].Code)
	}
	if empty, none := orderProjectAttention(nil); empty == nil || none != 0 {
		t.Fatalf("empty attention = %#v %d", empty, none)
	}
}

func TestChangeAttentionCoversEveryCondition(t *testing.T) {
	scope := ReviewScope{Kind: "change", ID: "alpha"}
	cases := map[string]ProjectStageBasis{
		"evidence-failed":     {Verdicts: ReportVerdicts{Execution: "failed"}},
		"plan-approval-stale": {PlanApproval: ProjectPlanApproval{Stale: 1, Total: 1}},
		"human-review-stale":  {HumanReview: "stale"},
		"changes-requested":   {HumanReview: "changes-requested"},
	}
	for code, basis := range cases {
		items := changeAttention(scope, basis)
		if len(items) != 1 || items[0].Code != code || items[0].Target != (ReviewTarget{Kind: "change", ID: "alpha"}) {
			t.Errorf("%s items = %#v", code, items)
		}
	}
}
