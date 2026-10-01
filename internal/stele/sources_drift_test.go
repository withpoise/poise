package stele

import (
	"strings"
	"testing"
	"time"
)

// driftProject writes a project with a notion command source served by the
// stub and a legacy Git source, referencing two pages and two ranges.
func driftProject(t *testing.T, texts map[string]string) (root, legacy string, command []string) {
	t.Helper()
	command, _ = useSourceStub(t, "replay", texts)
	legacy, revision := gitSourceRepository(t, map[string]string{"rent.rb": "one\ntwo\nthree\nfour\n"})
	root = fixtureRoot(t)
	sourceConfigJSON(t, root, map[string]any{
		"notion": map[string]any{"adapter": "command", "command": command},
		"legacy": map[string]any{"adapter": "git", "repository": relativeTo(t, root, legacy), "revision": revision},
	}, "")
	writeFixture(t, root, "openspec/changes/split/proposal.md", sourceProposal("- Source: notion prd notion:prd",
		"- Source: notion gone notion:gone"))
	writeFixture(t, root, "openspec/changes/split/specs/rent/spec.md", sourceSpecV2(
		[]string{"<!-- source: legacy rent.rb#L1-L2 legacy:rent.rb#L1-L2 -->"},
		[]string{"<!-- source: legacy rent.rb#L3 legacy:rent.rb#L3 -->"}))
	return root, legacy, command
}

// @verifies scn.specsources.01f177490a60.integration
func TestRefreshRecordsDriftWhenSourcesChange(t *testing.T) {
	root, legacy, _ := driftProject(t, map[string]string{"prd": "Split equally.", "gone": "Old page."})
	config := readTestFile(t, root, "stele.config.json")
	fixedSourceClock(t, "2026-10-01T09:00:00Z")
	if code, stdout, stderr := runSources(t, "", "resolve", "--root", root); code != 0 {
		t.Fatalf("resolve = %d, %q, %q", code, stdout, stderr)
	}
	specification := readTestFile(t, root, "openspec/changes/split/specs/rent/spec.md")
	proposal := readTestFile(t, root, "openspec/changes/split/proposal.md")
	moved := commitSourceFiles(t, legacy, map[string]string{"rent.rb": "one\ntwo\nTHREE\nfour\n"})
	old := readLock(t, root).Entries[0].Version
	writeFixture(t, root, "stele.config.json", strings.Replace(config, old, moved, 1))
	useSourceStub(t, "replay", map[string]string{"prd": "Split by income.", "gone": "!not-found"})
	fixedSourceClock(t, "2026-10-03T07:00:00Z")
	code, stdout, _ := runSources(t, "", "refresh", "--root", root, "--json")
	result := sourceResultJSON(t, stdout)
	if code != 1 || len(result.Drifted) != 3 || len(result.Updated) != 1 || result.Passed {
		t.Fatalf("refresh = %d, %#v", code, result)
	}
	lock := readLock(t, root)
	page := lockEntry(t, lock, "notion", "prd")
	if page.Digest != sourceDigest("Split equally.") || page.Drift == nil || page.Drift.Status != driftChanged ||
		page.Drift.Digest != sourceDigest("Split by income.") || page.Drift.Excerpt.Text != "Split by income." ||
		page.Drift.ObservedAt != "2026-10-03T07:00:00Z" {
		t.Fatalf("page entry = %#v", page)
	}
	if gone := lockEntry(t, lock, "notion", "gone"); gone.Drift == nil || gone.Drift.Status != driftMissing {
		t.Fatalf("gone entry = %#v", gone)
	}
	changed := lockEntry(t, lock, "legacy", "rent.rb#L3")
	if changed.Version != old || changed.Drift == nil || changed.Drift.Version != moved {
		t.Fatalf("changed range = %#v", changed)
	}
	if unchanged := lockEntry(t, lock, "legacy", "rent.rb#L1-L2"); unchanged.Version != moved ||
		unchanged.Drift != nil {
		t.Fatalf("unchanged range = %#v", unchanged)
	}
	if readTestFile(t, root, "openspec/changes/split/specs/rent/spec.md") != specification ||
		readTestFile(t, root, "openspec/changes/split/proposal.md") != proposal {
		t.Fatal("refresh edited a specification or proposal")
	}
	found := changeSourceFindings(t, root)
	if len(found) != 3 || found[0].Code != "SOURCE_DRIFT" || found[0].Severity != "warning" ||
		found[1].Code != "SOURCE_DRIFT" || found[2].Code != "SOURCE_DRIFT" ||
		!strings.Contains(found[0].Message+found[1].Message+found[2].Message, "stele sources accept") {
		t.Fatalf("findings = %#v", found)
	}
	before := readTestFile(t, root, sourceLockFile)
	fixedSourceClock(t, "2026-10-04T07:00:00Z")
	if code, _, _ := runSources(t, "", "refresh", "--root", root); code != 1 || readTestFile(t, root,
		sourceLockFile) != before {
		t.Fatal("refreshing the same drift again must keep the earlier observation")
	}
}

// relativeTo is target relative to base.
func relativeTo(t *testing.T, base, target string) string {
	t.Helper()
	return strings.Repeat("../", strings.Count(strings.TrimPrefix(base, commonPrefix(base, target)), "/")+1) +
		strings.TrimPrefix(target, commonPrefix(base, target))
}

// commonPrefix is the longest common directory prefix of two paths.
func commonPrefix(left, right string) string {
	prefix := ""
	leftParts, rightParts := strings.Split(left, "/"), strings.Split(right, "/")
	for index := 0; index < len(leftParts) && index < len(rightParts) &&
		leftParts[index] == rightParts[index]; index++ {
		prefix += leftParts[index] + "/"
	}
	return prefix
}

// @verifies scn.specsources.0cd756a757a6.unit
func TestAcceptDriftAfterCheckingTheSpecification(t *testing.T) {
	command, _ := useSourceStub(t, "replay", map[string]string{"3f2a9c": "Old.", "gone": "Old.", "same": "Same."})
	root := commandSourceProject(t, command, "3f2a9c", "gone", "same")
	sourceConfigJSON(t, root, map[string]any{"notion": map[string]any{"adapter": "command", "command": command}}, "")
	writeFixture(t, root, "openspec/changes/split/proposal.md", sourceProposal("- Source: notion 3f2a9c notion:3f2a9c",
		"- Source: notion gone notion:gone", "- Source: notion same notion:same"))
	if code, _, _ := runSources(t, "", "resolve", "--root", root); code != 0 {
		t.Fatal("resolve failed")
	}
	useSourceStub(t, "replay", map[string]string{"3f2a9c": "New.", "gone": "!not-found", "same": "Same."})
	fixedSourceClock(t, "2026-10-03T07:00:00Z")
	if code, _, _ := runSources(t, "", "refresh", "--root", root); code != 1 {
		t.Fatal("refresh must report drift")
	}
	code, stdout, stderr := runSources(t, "", "accept", "notion", "3f2a9c", "--root", root)
	if code != 0 || !strings.Contains(stdout, "updated: notion 3f2a9c") {
		t.Fatalf("accept = %d, %q, %q", code, stdout, stderr)
	}
	accepted := lockEntry(t, readLock(t, root), "notion", "3f2a9c")
	if accepted.Drift != nil || accepted.Digest != sourceDigest("New.") || accepted.Excerpt.Text != "New." ||
		accepted.ResolvedAt != "2026-10-03T07:00:00Z" || accepted.Title != "Page 3f2a9c" {
		t.Fatalf("accepted entry = %#v", accepted)
	}
	for _, item := range []struct{ locator, problem string }{
		{"gone", "no longer exists"}, {"same", "no drift"}, {"unknown", "no entry"},
	} {
		before := readTestFile(t, root, sourceLockFile)
		code, _, stderr := runSources(t, "", "accept", "notion", item.locator, "--root", root)
		if code != 2 || !strings.Contains(stderr, item.problem) || readTestFile(t, root, sourceLockFile) != before {
			t.Errorf("accept %s = %d, %q", item.locator, code, stderr)
		}
	}
	for _, item := range changeSourceFindings(t, root) {
		if strings.Contains(item.Message, "3f2a9c") {
			t.Fatalf("an accepted entry still reports %#v", item)
		}
	}
}

// @verifies scn.specsources.789808b1fac0.unit
func TestRefreshLeavesTheLockUnchangedWhenNothingDrifted(t *testing.T) {
	command, _ := useSourceStub(t, "replay", map[string]string{"alpha": "a", "beta": "b"})
	root := commandSourceProject(t, command, "alpha", "beta")
	if code, _, _ := runSources(t, "", "resolve", "--root", root); code != 0 {
		t.Fatal("resolve failed")
	}
	before := readTestFile(t, root, sourceLockFile)
	fixedSourceClock(t, "2030-01-01T00:00:00Z")
	code, stdout, _ := runSources(t, "", "refresh", "--root", root)
	if code != 0 || readTestFile(t, root, sourceLockFile) != before || !strings.Contains(stdout,
		"✓ stele sources refresh") {
		t.Fatalf("refresh = %d, %q", code, stdout)
	}
}

func TestRefreshCoversEveryKindOfSource(t *testing.T) {
	command, _ := useSourceStub(t, "replay", map[string]string{"alpha": "a"})
	root := commandSourceProject(t, command, "alpha")
	sourceConfigJSON(t, root, map[string]any{
		"docs":  map[string]any{"adapter": "command", "command": command},
		"notes": map[string]any{"adapter": "recorded"},
		"down":  map[string]any{"adapter": "command", "command": []string{"down"}},
	}, "")
	writeFixture(t, root, "openspec/changes/split/proposal.md", sourceProposal("- Source: docs alpha docs:alpha",
		"- Source: notes n1 notes:n1", "- Source: down d1 down:d1"))
	if code, _, _ := runSources(t, recordedPage, "record", "notes", "n1", "--root", root); code != 0 {
		t.Fatal("record failed")
	}
	if code, _, _ := runSources(t, recordedPage, "record", "down", "d1", "--root", root); code != 0 {
		t.Fatal("record failed")
	}
	if code, _, _ := runSources(t, "", "resolve", "--root", root); code != 0 {
		t.Fatal("resolve failed")
	}
	original := runSourceAdapter
	t.Cleanup(func() { runSourceAdapter = original })
	runSourceAdapter = func(directory string, command []string, input []byte, timeout time.Duration) (languageExchange,
		error,
	) {
		if command[0] == "down" {
			return languageExchange{exitCode: 1}, nil
		}
		return original(directory, command, input, timeout)
	}
	code, stdout, _ := runSources(t, "", "refresh", "--root", root, "--json")
	result := sourceResultJSON(t, stdout)
	if code != 1 || len(result.NeedsRecord) != 1 || len(result.Unresolved) != 1 ||
		result.Unresolved[0].Source != "down" {
		t.Fatalf("refresh = %d, %#v", code, result)
	}
	code, stdout, _ = runSources(t, "", "refresh", "--source", "docs", "--root", root, "--json")
	if result := sourceResultJSON(t, stdout); code != 0 || len(result.NeedsRecord) != 0 {
		t.Fatalf("refresh --source docs = %d, %#v", code, result)
	}
	if code, _, stderr := runSources(t, "", "refresh", "--source", "jira", "--root", root); code != 2 ||
		!strings.Contains(stderr, "not declared") {
		t.Fatalf("refresh of an undeclared source = %d, %q", code, stderr)
	}
	// Recording the recorded text again clears nothing; recording other text records drift.
	code, stdout, _ = runSources(t, `{"title":"t","text":"other"}`, "record", "notes", "n1", "--root", root, "--json")
	if result := sourceResultJSON(t, stdout); code != 1 || len(result.Drifted) != 1 {
		t.Fatalf("record of other text = %d, %#v", code, result)
	}
	code, _, _ = runSources(t, recordedPage, "record", "notes", "n1", "--root", root)
	if entry := lockEntry(t, readLock(t, root), "notes", "n1"); code != 0 || entry.Drift != nil {
		t.Fatalf("recording the recorded text again must clear the drift: %d %#v", code, entry)
	}
}

func TestRefreshMovesUnreadableGitRanges(t *testing.T) {
	root, legacy, _ := driftProject(t, map[string]string{"prd": "p", "gone": "g"})
	config := readTestFile(t, root, "stele.config.json")
	if code, _, _ := runSources(t, "", "resolve", "--root", root); code != 0 {
		t.Fatal("resolve failed")
	}
	old := readLock(t, root).Entries[0].Version
	moved := commitSourceFiles(t, legacy, map[string]string{"rent.rb": "one\n"})
	writeFixture(t, root, "stele.config.json", strings.Replace(config, old, moved, 1))
	code, stdout, _ := runSources(t, "", "refresh", "--source", "legacy", "--root", root, "--json")
	result := sourceResultJSON(t, stdout)
	if code != 1 || len(result.Drifted) != 2 {
		t.Fatalf("refresh = %d, %#v", code, result)
	}
	if entry := lockEntry(t, readLock(t, root), "legacy", "rent.rb#L3"); entry.Drift == nil ||
		entry.Drift.Status != driftMissing || !strings.Contains(entry.Drift.Message, "fewer than 3") {
		t.Fatalf("entry = %#v", entry)
	}
}
