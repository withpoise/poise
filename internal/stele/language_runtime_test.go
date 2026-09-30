package stele

import (
	"bytes"
	"compress/gzip"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
)

// pathWithNode links Node.js into a directory and returns the directory as a
// PATH, so a test that restricts PATH keeps the built-in TypeScript adapter.
func pathWithNode(t *testing.T, directory string) string {
	t.Helper()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(node, filepath.Join(directory, "node")); err != nil {
		t.Fatal(err)
	}
	return directory
}

// builtInGo is the pinned Go adapter of this platform.
func builtInGo(t *testing.T) builtInLanguageAdapter {
	t.Helper()
	adapter, found := builtInLanguageAdapters()["stele-go"]
	if !found {
		t.Fatal("no built-in Go adapter for " + languagePlatform)
	}
	return adapter
}

// isolatedLanguageCache gives the test its own extraction cache.
func isolatedLanguageCache(t *testing.T) string {
	t.Helper()
	cache := t.TempDir()
	original := languageCacheDirectory
	t.Cleanup(func() { languageCacheDirectory = original })
	languageCacheDirectory = func() string { return cache }
	return cache
}

// @verifies scn.languageadapters.f1563d135390.unit
func TestAChangedCachedAdapterIsReplaced(t *testing.T) {
	cache := isolatedLanguageCache(t)
	adapter := builtInGo(t)
	executable, err := adapter.extract()
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Dir(executable) != filepath.Join(cache, adapter.executable.Sha256) {
		t.Fatalf("extracted to %s", executable)
	}
	for _, notice := range adapter.notices {
		if _, err := os.Stat(filepath.Join(filepath.Dir(executable), filepath.Base(notice.Path))); err != nil {
			t.Fatalf("notice %s was not extracted: %v", notice.Path, err)
		}
	}
	if err := os.WriteFile(executable, []byte("#!/bin/sh\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	root := fixtureRoot(t)
	writeFixture(t, root, "internal/cart/cart.go", "package cart\n\n// @implements req.demo.aaaaaaaaaaaa\n"+
		"func Add() {}\n")
	anchors, err := ScanAnchors(root)
	if err != nil || len(anchors) != 1 || pointerValue(anchors[0].Selector) != "Add" {
		t.Fatalf("anchors = %#v, %v", anchors, err)
	}
	content, err := os.ReadFile(executable)
	if err != nil || sha256Hex(content) != adapter.executable.Sha256 {
		t.Fatal("the changed adapter was not replaced")
	}
}

// @verifies scn.languageadapters.1582bdb9d6ee.unit
func TestAMissingNodeIsNamed(t *testing.T) {
	root := languagesFixture(t)
	writeFixture(t, root, "src/cart.ts", "// @implements req.demo.aaaaaaaaaaaa\nexport function add() {}\n")
	t.Setenv("PATH", fixtureRoot(t))
	code, _, stderr := runCommand(t, "verify", "--root", root, "--change", "example")
	if code != 2 || !strings.Contains(stderr, "stele-typescript") || !strings.Contains(stderr, "Node.js >=24") {
		t.Fatalf("verify = %d, %q", code, stderr)
	}
	goOnly := languagesFixture(t)
	writeFixture(t, goOnly, "internal/cart/cart.go", "package cart\n\n// @implements req.demo.aaaaaaaaaaaa\n"+
		"func Add() {}\n")
	if code, _, stderr := runCommand(t, "verify", "--root", goOnly, "--change", "example"); code == 2 {
		t.Fatalf("a Go-only project = %d, %q", code, stderr)
	}
}

func TestBuiltInAdaptersNeedTheirEmbeddedFiles(t *testing.T) {
	isolatedLanguageCache(t)
	original := languageFiles
	t.Cleanup(func() { languageFiles = original })
	adapter := builtInGo(t)
	for _, item := range []struct {
		files   fs.FS
		problem string
	}{
		{fstest.MapFS{}, "built without its language adapters"},
		{fstest.MapFS{embeddedPath(adapter.executable): {Data: []byte("not gzip")}}, adapter.executable.Path},
		{fstest.MapFS{embeddedPath(adapter.executable): {Data: gzipped(t, []byte("other"))}}, "does not match"},
	} {
		languageFiles = item.files
		if _, err := adapter.extract(); err == nil || !strings.Contains(err.Error(), item.problem) {
			t.Fatalf("extract from %v = %v", item.files, err)
		}
		languageAdapter := builtInAdapter(adapter)
		if _, err := languageAdapter.start(); err == nil {
			t.Fatal("started without the embedded files")
		}
	}
}

func TestExtractionFallsBackAndReportsWriteErrors(t *testing.T) {
	adapter := builtInGo(t)
	blocked := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(blocked, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	original := languageCacheDirectory
	t.Cleanup(func() { languageCacheDirectory = original })
	languageCacheDirectory = func() string { return filepath.Join(blocked, "cache") }
	if executable, err := adapter.extract(); err != nil || !strings.HasPrefix(executable, os.TempDir()) {
		t.Fatalf("fallback extraction = %s, %v", executable, err)
	}
	cache := t.TempDir()
	languageCacheDirectory = func() string { return cache }
	directory := filepath.Join(cache, adapter.executable.Sha256)
	if err := os.MkdirAll(directory, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(directory, 0o755) })
	if _, err := adapter.extract(); err == nil {
		t.Fatal("extracted into a read-only directory")
	}
	if err := os.Chmod(directory, 0o755); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(directory, filepath.Base(adapter.executable.Path))
	if err := os.MkdirAll(filepath.Join(target, "busy"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := adapter.extract(); err == nil {
		t.Fatal("replaced a directory")
	}
}

func TestDefaultLanguageCacheDirectory(t *testing.T) {
	t.Setenv("HOME", "")
	t.Setenv("XDG_CACHE_HOME", "")
	if directory := defaultLanguageCacheDirectory(); directory != filepath.Join(os.TempDir(), "stele-languages") {
		t.Fatalf("without a user cache = %s", directory)
	}
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", filepath.Join(os.Getenv("HOME"), "cache"))
	directory := defaultLanguageCacheDirectory()
	if !strings.HasSuffix(directory, filepath.Join("stele", "languages")) {
		t.Fatalf("with a user cache = %s", directory)
	}
}

func embeddedPath(file languageManifestFile) string {
	return path.Join(languageStagingPath, file.Platform, file.Sha256+".gz")
}

func gzipped(t *testing.T, content []byte) []byte {
	t.Helper()
	var buffer bytes.Buffer
	writer := gzip.NewWriter(&buffer)
	if _, err := writer.Write(content); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

func TestLanguageResolutionReportsItsProblems(t *testing.T) {
	root := fixtureRoot(t)
	writeFixture(t, root, "stele.config.json", `{"languages":{"stele-go":{"shell":true}}}`)
	if _, err := resolveLanguageAdapters(diskFiles{}, root); err == nil {
		t.Fatal("an invalid languages object resolved")
	}
	if _, err := ComputeInputDigest(root); err == nil {
		t.Fatal("an input digest without the language adapters")
	}
	original := languagePinData
	t.Cleanup(func() { languagePinData = original })
	languagePinData = []byte("{")
	defer func() {
		if recover() == nil {
			t.Fatal("an invalid committed pin was decoded")
		}
	}()
	pinnedLanguages()
}

func TestExtractionReportsABlockedAdapterDirectory(t *testing.T) {
	cache := isolatedLanguageCache(t)
	adapter := builtInGo(t)
	if err := os.WriteFile(filepath.Join(cache, adapter.executable.Sha256), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := adapter.extract(); err == nil || !strings.Contains(err.Error(), "extract the stele-go") {
		t.Fatalf("extract = %v", err)
	}
}

func TestAnalysisReportsFilesItCannotRead(t *testing.T) {
	root := fixtureRoot(t)
	writeFixture(t, root, "internal/cart/cart.go", goCartSource)
	path := filepath.Join(root, "internal/cart/cart.go")
	if err := os.Chmod(path, 0o000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(path, 0o644) })
	if _, err := analyzeLanguages(diskFiles{}, root); err == nil {
		t.Fatal("an unreadable file was analyzed")
	}
	files := newLSPFiles(root)
	if _, err := analyzeLanguages(files.view(true), root); err == nil {
		t.Fatal("an unreadable file was analyzed in the language server")
	}
	if err := os.Chmod(path, 0o644); err != nil {
		t.Fatal(err)
	}
	stubbedBuiltIns(t, root, "fail")
	if _, err := analyzeLanguages(newLSPFiles(root).view(true), root); err == nil ||
		!strings.Contains(err.Error(), "failed") {
		t.Fatalf("a failing adapter in the language server = %v", err)
	}
}

func TestAnalysisWithoutEmbeddedAdaptersNamesTheBuild(t *testing.T) {
	isolatedLanguageCache(t)
	original := languageFiles
	t.Cleanup(func() { languageFiles = original })
	languageFiles = fstest.MapFS{}
	root := fixtureRoot(t)
	writeFixture(t, root, "internal/cart/cart.go", goCartSource)
	if _, err := analyzeLanguages(diskFiles{}, root); err == nil ||
		!strings.Contains(err.Error(), "built without its language adapters") {
		t.Fatalf("analysis = %v", err)
	}
}
