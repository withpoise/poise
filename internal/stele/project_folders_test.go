package stele

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"unicode/utf8"
)

// @verifies scn.projectsnapshot.b82cb6dcf197.unit
func TestProjectSnapshotListsCapabilityFolders(t *testing.T) {
	plain := mustProject(t, bookFixture(t), ProjectRequest{})
	if len(plain.Folders) != 0 {
		t.Fatalf("folders without READMEs = %#v", plain.Folders)
	}
	snapshot := mustProject(t, discoveryFixture(t), ProjectRequest{})
	got := make([]string, 0, len(snapshot.Folders))
	for _, folder := range snapshot.Folders {
		if folder.Readme.Markdown != readmeText || folder.Readme.Digest != contentDigest([]byte(readmeText)) ||
			folder.Readme.Truncated {
			t.Fatalf("folder %s readme = %#v", folder.Path, folder.Readme)
		}
		got = append(got, folder.Path+map[bool]string{true: " planned", false: ""}[folder.Planned])
	}
	want := []string{
		".", "alpha", "ops planned", "platform planned", "platform/orders planned",
		"platform/orders/shipments planned",
	}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("folders = %v", got)
	}
	if ids := capabilityIDs(snapshot); strings.Join(ids, ",") != "alpha,beta" ||
		snapshot.AttentionTotal != plain.AttentionTotal || len(snapshot.Changes) != len(plain.Changes) ||
		snapshot.Changes[0].Stage != plain.Changes[0].Stage ||
		projectCapability(t, snapshot, "alpha").Counts != projectCapability(t, plain, "alpha").Counts {
		t.Fatalf("folders changed the book: %#v", snapshot)
	}
}

// unreadableFiles fails to read one file.
type unreadableFiles struct {
	repoFiles
	path string
}

func (files unreadableFiles) readFile(path string) ([]byte, error) {
	if strings.HasSuffix(path, files.path) {
		return nil, errors.New("unreadable")
	}
	return files.repoFiles.readFile(path)
}

// @verifies scn.projectsnapshot.69379e6fefb6.unit
func TestProjectReadmeIsBounded(t *testing.T) {
	content := []byte(strings.Repeat("a", projectReadmeLimit-1) + "é and more")
	readme := projectReadme(content)
	if !readme.Truncated || len(readme.Markdown) != projectReadmeLimit-1 || !utf8.ValidString(readme.Markdown) ||
		readme.Digest != contentDigest(content) {
		t.Fatalf("readme = %d bytes, truncated %v, digest %s", len(readme.Markdown), readme.Truncated, readme.Digest)
	}
	exact := projectReadme([]byte(strings.Repeat("b", projectReadmeLimit)))
	if exact.Truncated || len(exact.Markdown) != projectReadmeLimit {
		t.Fatalf("a README at the limit was cut: %d", len(exact.Markdown))
	}
	root := discoveryFixture(t)
	folders := projectFolders(unreadableFiles{diskFiles{}, "ops/README.md"}, root)
	for _, folder := range folders {
		if folder.Path == "ops" {
			t.Fatal("an unreadable README was listed")
		}
	}
}

// @verifies scn.projectsnapshot.f7062a5a724c.unit
func TestProjectFoldersAreDigestedAndPaged(t *testing.T) {
	root := discoveryFixture(t)
	before := mustProject(t, root, ProjectRequest{})
	writeFixture(t, root, "openspec/specs/ops/README.md", readmeText+"\nMore planning.\n")
	complete := mustProject(t, root, ProjectRequest{})
	if complete.Digest == before.Digest {
		t.Fatal("a README edit left the digest unchanged")
	}
	outline := mustProject(t, root, ProjectRequest{Outline: true})
	page := mustProject(t, root, ProjectRequest{Capabilities: []string{"alpha"}})
	if outline.Digest != complete.Digest || page.Digest != complete.Digest {
		t.Fatalf("digests differ: %s %s %s", complete.Digest, outline.Digest, page.Digest)
	}
	for _, paged := range []ProjectSnapshotV1{outline, page} {
		if len(paged.Folders) != len(complete.Folders) {
			t.Fatalf("paged folders = %#v", paged.Folders)
		}
		for index, folder := range paged.Folders {
			full := complete.Folders[index]
			if folder.Readme.Markdown != "" || folder.Path != full.Path || folder.Planned != full.Planned ||
				folder.Readme.Digest != full.Readme.Digest {
				t.Fatalf("paged folder = %#v", folder)
			}
		}
	}
}

// projectFolder returns the folder of a snapshot with a path.
func projectFolder(t *testing.T, snapshot ProjectSnapshotV1, path string) ProjectFolder {
	t.Helper()
	for _, folder := range snapshot.Folders {
		if folder.Path == path {
			return folder
		}
	}
	t.Fatalf("no folder %s in %#v", path, snapshot.Folders)
	return ProjectFolder{}
}

// @verifies scn.projectsnapshot.b1480c31f02e.unit
func TestFolderPurposeIsOnEveryPage(t *testing.T) {
	root := bookFixture(t)
	writeFixture(t, root, "openspec/specs/domain/loyalty/reward-types/README.md",
		"# domain/loyalty/reward-types\n\n> Placeholder. Not specified yet.\n\n<!-- generated\n  by the plan -->\n"+
			"Admin-managed catalogue: code, name, discount or free shipping,   \n"+
			"  default expiry and minimum order.\n\n"+
			"## Sources\n\n- `BOOK-001` — Create/edit/retire reward types without code.\n")
	writeFixture(t, root, "openspec/specs/alpha/README.md", "# Alpha\r\n\r\nThe alpha folder's own summary.\r\n")
	complete := mustProject(t, root, ProjectRequest{})
	outline := mustProject(t, root, ProjectRequest{Outline: true})
	page := mustProject(t, root, ProjectRequest{Capabilities: []string{"alpha"}})
	want := "Admin-managed catalogue: code, name, discount or free shipping,\ndefault expiry and minimum order."
	for _, snapshot := range []ProjectSnapshotV1{complete, outline, page} {
		planned := projectFolder(t, snapshot, "domain/loyalty/reward-types")
		alpha := projectFolder(t, snapshot, "alpha")
		if planned.Purpose != want || planned.PurposeTruncated || alpha.Purpose != "The alpha folder's own summary." {
			t.Fatalf("purposes = %q, %q", planned.Purpose, alpha.Purpose)
		}
		if snapshot.Digest != complete.Digest {
			t.Fatal("pages must share the digest of the complete snapshot")
		}
		before := projectCapability(t, mustProject(t, bookFixture(t), ProjectRequest{}), "alpha")
		if capability := projectCapability(t, snapshot, "alpha"); capability.Purpose == alpha.Purpose ||
			capability.Purpose != before.Purpose {
			t.Fatalf("the capability's purpose changed: %q", capability.Purpose)
		}
	}
	if outline.Folders[0].Readme.Markdown != "" {
		t.Fatal("the outline must leave out README text")
	}
}

// @verifies scn.projectsnapshot.996527ecb230.unit
func TestReadmesWithoutAParagraphHaveNoPurpose(t *testing.T) {
	for name, content := range map[string]string{
		"heading and list": "# Deals\n\n- one\n- two\n",
		"fence and table":  "```text\nA sentence in code.\n```\n\n| a | b |\n|---|---|\n",
		"tilde fence":      "~~~~\nA sentence.\n~~~\nstill code\n",
		"setext":           "Deals\n=======\n",
		"setext dashes":    "Deals\n---\n",
		"indented":         "    A sentence indented by four spaces.\n",
		"tab":              "\tA sentence after a tab.\n",
		"comment":          "<!--\nA sentence in a comment.\n-->\n",
		"open comment":     "<!-- never closed\nA sentence.\n",
		"open fence":       "```\nA sentence.\n",
		"thematic break":   "* * *\n",
		"ordered list":     "1. one\n2) two\n",
		"quote":            "> quoted\nlazy continuation\n",
		"html":             "<div>\nA sentence.\n</div>\n",
		"empty":            "",
	} {
		if purpose := readmePurpose(content); purpose != "" {
			t.Errorf("%s: purpose = %q", name, purpose)
		}
	}
	last := "A last line\nwithout a line feed"
	if purpose := readmePurpose("# T\n\n" + last); purpose != last {
		t.Errorf("the end of the file ends a paragraph: %q", purpose)
	}
	if purpose := readmePurpose("# T\nText under a heading.\n## Next\n"); purpose != "Text under a heading." {
		t.Errorf("a heading ends a paragraph: %q", purpose)
	}
	if purpose := readmePurpose("```\ncode\n```\nAfter the fence.\n<!-- note -->\n"); purpose != "After the fence." {
		t.Errorf("a fence and a comment end a paragraph: %q", purpose)
	}
	root := bookFixture(t)
	writeFixture(t, root, "openspec/specs/ops/README.md", "# Ops\n\n- one\n\n```\nA sentence.\n```\n")
	folder := projectFolder(t, mustProject(t, root, ProjectRequest{}), "ops")
	encoded, err := json.Marshal(folder)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), "purpose") {
		t.Fatalf("folder = %s", encoded)
	}
}

// @verifies scn.projectsnapshot.1754d32b8bdd.unit
func TestLongPurposeIsBounded(t *testing.T) {
	content := "# Long\n\n" + strings.Repeat("a", projectPurposeLimit-1) + "é" + strings.Repeat("b", 475) + "\n"
	root := bookFixture(t)
	writeFixture(t, root, "openspec/specs/long/README.md", content)
	folder := projectFolder(t, mustProject(t, root, ProjectRequest{Outline: true}), "long")
	if !folder.PurposeTruncated || len(folder.Purpose) != projectPurposeLimit-1 || !utf8.ValidString(folder.Purpose) ||
		folder.Readme.Digest != contentDigest([]byte(content)) {
		t.Fatalf("purpose = %d bytes, truncated %v", len(folder.Purpose), folder.PurposeTruncated)
	}
}

// @verifies scn.projectsnapshot.eb9008c47518.unit
func TestFoldersNameTheChangesThatFillThemIn(t *testing.T) {
	root := bookFixture(t)
	for _, folder := range []string{"domain/deals", "domain/deals/offer-kinds", "domain/deals/discounts"} {
		writeFixture(t, root, "openspec/specs/"+folder+"/README.md", "# "+folder+"\n\nPlanned.\n")
	}
	writeFixture(t, root, "openspec/specs/README.md", "# Specifications\n")
	writeFixture(t, root, "openspec/specs/alpha/README.md", "# Alpha\n")
	addition := func(capability, id string) string {
		return deltaLinkSpec("ADDED", linkRequirement("Plan "+capability, id, "plan "+capability))
	}
	writeFixture(t, root, "openspec/changes/deals/specs/domain/deals/offer-kinds/spec.md",
		addition("domain/deals/offer-kinds", "req.domaindealsofferkinds.111111111111"))
	writeFixture(t, root, "openspec/changes/pricing/specs/domain/deals/offer-kinds/spec.md",
		addition("domain/deals/offer-kinds", "req.domaindealsofferkinds.222222222222"))
	writeFixture(t, root, "openspec/changes/pricing/specs/alpha/spec.md",
		addition("alpha", "req.alpha.333333333333"))
	plain := mustProject(t, bookFixture(t), ProjectRequest{})
	complete := mustProject(t, root, ProjectRequest{})
	outline := mustProject(t, root, ProjectRequest{Outline: true})
	for _, snapshot := range []ProjectSnapshotV1{complete, outline} {
		stage := func(id string) string { return projectStage(t, snapshot, id) }
		got := map[string]string{}
		for _, folder := range snapshot.Folders {
			got[folder.Path] = mustJSON(t, folder.Changes) + " " + map[bool]string{true: "planned"}[folder.Planned]
		}
		want := map[string]string{
			".": "null ",
			"alpha": `[{"changeId":"grow","stage":"` + stage("grow") + `"},` +
				`{"changeId":"pricing","stage":"` + stage("pricing") + `"}] `,
			"domain/deals":           "null planned",
			"domain/deals/discounts": "null planned",
			"domain/deals/offer-kinds": `[{"changeId":"deals","stage":"` + stage("deals") + `"},` +
				`{"changeId":"pricing","stage":"` + stage("pricing") + `"}] planned`,
		}
		for path, value := range want {
			if got[path] != value {
				t.Fatalf("%s = %s, want %s", path, got[path], value)
			}
		}
	}
	if outline.Digest != complete.Digest || len(complete.Capabilities) != len(plain.Capabilities) ||
		complete.AttentionTotal == 0 && plain.AttentionTotal != 0 {
		t.Fatal("folder changes must not change the book or the digest across pages")
	}
}
