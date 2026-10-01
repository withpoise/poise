package stele

import (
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
		".", "alpha", "ops planned", "platform planned", "platform/billing planned",
		"platform/billing/invoices planned",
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
