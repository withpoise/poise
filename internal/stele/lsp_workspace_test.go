package stele

import (
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// stubbedLanguageProject is change "example" whose adapter for one language
// is the generic stub, logging its requests.
func stubbedLanguageProject(t *testing.T, mode, name, language string) (string, string) {
	t.Helper()
	root := languagesFixture(t)
	command, log := configureLanguageStub(t, mode, name, language)
	languagesConfig(t, root, map[string]any{name: map[string]any{"command": command}})
	return root, log
}

// @verifies scn.languageadapters.ffeb29026d1f.unit
func TestLSPAnalyzesAnUnsavedEditThroughItsAdapter(t *testing.T) {
	root, log := stubbedLanguageProject(t, "generic", "stele-go", "go")
	saved := "package cart\n\nfunc Add() {}\n"
	writeFixture(t, root, "internal/cart/cart.go", saved)
	client := openLSP(t, root, lspCapabilities())
	uri := fileURI(filepath.Join(root, "internal/cart/cart.go"))
	client.notify("textDocument/didOpen", map[string]any{"textDocument": map[string]any{
		"uri": uri, "languageId": "go", "version": 1, "text": saved,
	}})
	edited := strings.Replace(saved, "\n\nfunc", "\n\n// @implements "+"req.demo.aaaaaaaaaaaa\nfunc", 1)
	client.notify("textDocument/didChange", map[string]any{
		"textDocument":   map[string]any{"uri": uri, "version": 2},
		"contentChanges": []map[string]string{{"text": edited}},
	})
	if _, text := hoverAt(t, client, root, "internal/cart/cart.go", 2, 20); !strings.Contains(text, "Demo") {
		t.Fatalf("hover on the unsaved anchor = %q", text)
	}
	requests := loggedLanguageRequests(t, log)
	last := requests[len(requests)-1]
	if len(last.Files) != 1 || last.Files[0].Path != "internal/cart/cart.go" || last.Files[0].Content == nil ||
		*last.Files[0].Content != edited {
		t.Fatalf("the unsaved text was not sent: %#v", last)
	}
}

// @verifies scn.languageadapters.14b2db005f4a.unit
func TestLSPAnalyzesOnlyChangedFiles(t *testing.T) {
	root, log := stubbedLanguageProject(t, "generic", "stele-typescript", "typescript")
	for _, name := range []string{"a", "b", "c"} {
		writeFixture(t, root, "src/"+name+".ts", "function "+strings.ToUpper(name)+"() {}\n")
	}
	files := newLSPFiles(root)
	for _, name := range []string{"a", "b", "c"} {
		files.overlays["src/"+name+".ts"] = []byte("function " + strings.ToUpper(name) + "() {}\n")
	}
	if _, err := buildLSPProject(files); err != nil {
		t.Fatal(err)
	}
	files.overlays["src/b.ts"] = []byte("// @implements req.demo.aaaaaaaaaaaa\nfunction B() {}\n")
	incremental, err := buildLSPProject(files)
	if err != nil {
		t.Fatal(err)
	}
	requests := loggedLanguageRequests(t, log)
	last := requests[len(requests)-1]
	if len(last.Files) != 1 || last.Files[0].Path != "src/b.ts" {
		t.Fatalf("the unchanged files were analyzed again: %#v", last)
	}
	fresh := newLSPFiles(root)
	fresh.overlays = files.overlays
	full, err := buildLSPProject(fresh)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(incremental.index, full.index) || !reflect.DeepEqual(incremental.findings, full.findings) {
		t.Fatal("the incremental build differs from a full rebuild")
	}
	if len(files.analyses) != 3 {
		t.Fatalf("kept analyses = %d", len(files.analyses))
	}
}

// @verifies scn.languageadapters.de5c86886dfa.unit
func TestLSPKeepsServingWhileADocumentDoesNotParse(t *testing.T) {
	root, _ := stubbedLanguageProject(t, "syntax", "stele-go", "go")
	writeFixture(t, root, "internal/cart/cart.go", goCartSource)
	writeFixture(t, root, "internal/cart/broken.go", "package cart\n")
	client := openLSP(t, root, lspCapabilities())
	uri := fileURI(filepath.Join(root, "internal/cart/broken.go"))
	client.notify("textDocument/didOpen", map[string]any{"textDocument": map[string]any{
		"uri": uri, "languageId": "go", "version": 1, "text": "package cart\nSYNTAX\n",
	}})
	diagnostics, _ := published(t, client, root, "internal/cart/broken.go")
	errors := withCode(diagnostics, "LANGUAGE_FILE_ERROR")
	if len(errors) != 1 || errors[0].Range.Start.Line != 1 ||
		!strings.Contains(errors[0].Message, "unexpected SYNTAX") {
		t.Fatalf("diagnostics = %#v", diagnostics)
	}
	if _, text := hoverAt(t, client, root, "internal/cart/cart.go", 2, 20); !strings.Contains(text, "Demo") {
		t.Fatalf("hover in another file = %q", text)
	}
	if !slices.ContainsFunc(diagnostics, func(item lspDiagnostic) bool { return item.Source == "stele" }) {
		t.Fatalf("diagnostics = %#v", diagnostics)
	}
}
