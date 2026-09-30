package stele

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// recordedCasesPath holds Stele's recorded analyses: conformance cases whose
// expected responses the pinned built-in adapters give, which the build checks
// with `stele language conformance --cases`.
var recordedCasesPath = filepath.Join("..", "..", "fixtures", "language-adapter", "recorded")

// recordedResponse loads the expected response of a recorded case.
func recordedResponse(t *testing.T, id string) LanguageAnalyzeResponse {
	t.Helper()
	loaded, err := loadLanguageCase(filepath.Join(recordedCasesPath, filepath.FromSlash(id)), id)
	if err != nil {
		t.Fatal(err)
	}
	return *loaded.expected
}

// recordedAnchors maps every file of a recorded case to anchors of a family,
// naming the tests of the files in titlePaths by their title path.
func recordedAnchors(t *testing.T, id string, grammar anchorGrammar, titlePaths ...string) []Anchor {
	t.Helper()
	anchors := make([]Anchor, 0)
	for _, result := range recordedResponse(t, id).Files {
		file := anchorFile{path: result.Path, codeAllowed: true, titlePaths: slices.Contains(titlePaths, result.Path)}
		anchors = append(anchors, languageFileAnchors(file, result, grammar)...)
	}
	return anchors
}

// recordedSelectors returns each behavioral anchor's selector and declaration
// line by its evidence ID or identity, "<none>" for an anchor without one.
func recordedSelectors(t *testing.T, id string, titlePaths ...string) map[string]string {
	t.Helper()
	selectors := map[string]string{}
	for _, anchor := range recordedAnchors(t, id, behavioralAnchors, titlePaths...) {
		key := choose(anchor.EvidenceID != "", anchor.EvidenceID, anchor.ID)
		if anchor.Selector == nil {
			selectors[key] = "<none>"
			continue
		}
		selectors[key] = fmt.Sprintf("%s@%d", *anchor.Selector, *anchor.DeclarationLine)
	}
	return selectors
}

func wantRecorded(t *testing.T, got, want map[string]string) {
	t.Helper()
	if len(got) != len(want) {
		t.Errorf("anchors = %v, want %v", got, want)
	}
	for identity, selector := range want {
		if got[identity] != selector {
			t.Errorf("%s = %q, want %q", identity, got[identity], selector)
		}
	}
}

// @verifies scn.verify.36f0ef1f337f.unit
func TestAnchorsBindToAdjacentTypeScriptDeclarations(t *testing.T) {
	wantRecorded(t, recordedSelectors(t, "typescript/declarations"), map[string]string{
		"req.demo.aaaaaaaaaaaa": "store@2",
		"req.demo.bbbbbbbbbbbb": "View@2",
		"req.demo.cccccccccccc": "loadModule@2",
		"scn.demo.dddddddddddd": "stores value@2",
		"scn.demo.eeeeeeeeeeee": "renders view@2",
		"scn.demo.ffffffffffff": "loads module@2",
	})
	for _, anchor := range recordedAnchors(t, "typescript/declarations", behavioralAnchors) {
		if anchor.Kind != choose(strings.HasPrefix(anchor.Path, "tests/"), "test", "code") {
			t.Fatalf("anchor kind = %#v", anchor)
		}
	}
}

// @verifies scn.verify.c853db214ee5.unit
func TestAnchorsBindInJavaScriptSources(t *testing.T) {
	wantRecorded(t, recordedSelectors(t, "javascript/sources"), map[string]string{
		"req.demo.aaaaaaaaaaaa": "addItem@2",
		"scn.demo.bbbbbbbbbbbb": "adds an item@3",
	})
	set := languageSet{byExtension: map[string]*languageAdapter{}}
	adapter := builtInAdapter(builtInLanguageAdapters()["stele-typescript"])
	if err := adapter.narrow(nil); err != nil {
		t.Fatal(err)
	}
	for _, extension := range adapter.extensions {
		set.byExtension[extension] = adapter
	}
	for _, path := range []string{"src/cart.js", "tests/cart.test.mjs", "src/view.jsx", "src/legacy.cjs"} {
		if set.adapterFor(path) != adapter {
			t.Errorf("%s is not routed to the built-in TypeScript adapter", path)
		}
	}
}

// @verifies scn.verify.0d43596abe4a.unit
func TestAnchorsIgnoreFilesNoAdapterHandles(t *testing.T) {
	root := fixtureRoot(t)
	writeFixture(t, root, "src/cart.py", "# @implements req.demo.aaaaaaaaaaaa\ndef add():\n    pass\n")
	writeFixture(t, root, "src/notes.txt", "// @implements req.demo.bbbbbbbbbbbb\n")
	scan, err := analyzeLanguages(diskFiles{}, root)
	if err != nil {
		t.Fatal(err)
	}
	if len(scan.behavioral) != 0 || len(scan.adapters) != 0 {
		t.Fatalf("files no adapter handles were read: %#v", scan)
	}
}

// @verifies scn.tsanchors.f4c1eb23c2ab.unit
func TestTestAnchorsBindToExpressionTestCalls(t *testing.T) {
	wantRecorded(t, recordedSelectors(t, "typescript/expression-tests"), map[string]string{
		"scn.demo.aaaaaaaaaaaa": "adds a todo@3",
		"scn.demo.bbbbbbbbbbbb": "removes a todo@5",
		"scn.demo.cccccccccccc": "lists todos@7",
	})
}

// @verifies scn.tsanchors.f5c807c92cad.unit
func TestTestAnchorsLeaveOtherExpressionsUnresolved(t *testing.T) {
	wantRecorded(t, recordedSelectors(t, "typescript/other-expressions"), map[string]string{
		"scn.demo.aaaaaaaaaaaa": "<none>",
		"scn.demo.bbbbbbbbbbbb": "<none>",
	})
}

// @verifies scn.tsanchors.e3be49f14532.unit
func TestAnchorsIgnoreTypeScriptStringLiterals(t *testing.T) {
	wantRecorded(t, recordedSelectors(t, "typescript/string-literals"), map[string]string{
		"req.demo.888888888888": "after@9",
	})
}

// @verifies scn.tsanchors.e6114f49ffdc.unit
func TestAnchorsInEveryTypeScriptCommentForm(t *testing.T) {
	got := recordedSelectors(t, "typescript/comment-forms")
	for _, identity := range []string{"req.demo.111111111111", "req.demo.222222222222"} {
		if _, found := got[identity]; !found {
			t.Errorf("%s has no anchor in %v", identity, got)
		}
	}
	if got["req.demo.333333333333"] != "store@7" || got["req.demo.444444444444"] != "Box@9" || len(got) != 4 {
		t.Fatalf("anchors = %v", got)
	}
}

// @verifies scn.tsanchors.d9c63d091a3e.unit
func TestAnchorsBindToConstantDeclarations(t *testing.T) {
	wantRecorded(t, recordedSelectors(t, "typescript/constants"), map[string]string{
		"req.demo.000000000001": "WatchlistButton@3",
		"req.demo.000000000002": "getWatchlist@7",
		"req.demo.000000000003": "Route@11",
		"req.demo.000000000004": "watchlistSchema@15",
		"req.demo.000000000006": "Store@19",
		"req.demo.000000000007": "Watchlist@21",
		"req.demo.000000000008": "Listing@23",
		"req.demo.000000000009": "Status@25",
		"req.demo.00000000000a": "counter@27",
		"req.demo.00000000000b": "listings@29",
		"req.demo.00000000000c": "Paths@31",
	})
}

// @verifies scn.tsanchors.46ad1ddc24c1.unit
func TestAnchorsQualifyMembersAndNestedFunctions(t *testing.T) {
	wantRecorded(t, recordedSelectors(t, "typescript/members"), map[string]string{
		"req.demo.000000000001": "Cart.add@3",
		"req.demo.000000000002": "App.validate@9",
		"req.demo.000000000003": "routes.checkout@16",
		"req.demo.000000000004": "default@2",
		"req.demo.000000000005": "Named@2",
	})
}

// @verifies scn.tsanchors.f389d6548fcf.unit
func TestAnchorsLeaveStatementsUnresolved(t *testing.T) {
	wantRecorded(t, recordedSelectors(t, "typescript/statements"), map[string]string{
		"req.demo.000000000001": "<none>",
		"req.demo.000000000002": "<none>",
	})
}

// @verifies scn.tsanchors.8b541d74e7dc.unit
func TestAnchorsSkipLongComments(t *testing.T) {
	wantRecorded(t, recordedSelectors(t, "typescript/long-comments"), map[string]string{
		"req.demo.000000000001": "addToWatchlist@14",
		"req.demo.000000000003": "clear@18",
	})
}

// @verifies scn.tsanchors.2ff9c29045b7.unit
func TestAnchorsStopAfterBlankLines(t *testing.T) {
	wantRecorded(t, recordedSelectors(t, "typescript/blank-lines"), map[string]string{
		"req.demo.000000000001": "<none>",
		"req.demo.000000000002": "near@18",
	})
}

// @verifies scn.tsanchors.7e8598c30bdc.unit
func TestTestAnchorsReadWrappedTitles(t *testing.T) {
	wantRecorded(t, recordedSelectors(t, "typescript/wrapped-titles"), map[string]string{
		"scn.demo.000000000001": "adds a listing to the watchlist@3",
		"scn.demo.000000000002": "removes a listing@8",
	})
}

// @verifies scn.tsanchors.c07beb72adc3.unit
func TestTestAnchorsReadWrappedDescribeBlocks(t *testing.T) {
	wantRecorded(t, recordedSelectors(t, "typescript/wrapped-describe", "tests/unit/watchlist.test.ts"),
		map[string]string{
			"scn.demo.000000000001": "Watchlist adds a listing@6",
			"scn.demo.000000000002": "after the block@13",
		})
}

// @verifies scn.tsanchors.9d13fb101ff4.unit
func TestTestAnchorsReadQuotedTitles(t *testing.T) {
	wantRecorded(t, recordedSelectors(t, "typescript/quoted-titles", "tests/unit/watchlist.test.ts"),
		map[string]string{
			"scn.demo.000000000001": "shows the resident's contract@3",
			"scn.demo.000000000002": "shows the 'draft' badge@5",
			"scn.demo.000000000003": "quotes \"double\" and 'single' `tick`@7",
			"scn.demo.000000000004": "lists the member's listings@9",
			"scn.demo.000000000005": "escapes \\ a backslash, a \"quote\", and a\ttab@14",
			"scn.demo.000000000006": "<none>",
			"scn.demo.00000000000a": "the member's watchlist shows \"saved\" listings@4",
			"scn.demo.00000000000b": "<none>",
		})
	for escaped, name := range map[string]string{
		`the resident's \# 2 \\ back`: `the resident's # 2 \ back`,
		`plain`:                       `plain`,
		`trailing \`:                  `trailing \`,
		`other \n escape`:             `other \n escape`,
	} {
		if got := unescapeTAPName(escaped); got != name {
			t.Errorf("unescapeTAPName(%q) = %q, want %q", escaped, got, name)
		}
	}
}

// @verifies scn.tsanchors.e865b460e65c.unit
func TestTestAnchorsReadEscapedAndConstantTitles(t *testing.T) {
	wantRecorded(t, recordedSelectors(t, "typescript/escaped-titles"), map[string]string{
		"scn.demo.000000000001": "café menu@4",
		"scn.demo.000000000002": "lists todos@6",
		"scn.demo.000000000003": "hex A escape@8",
	})
}

// @verifies scn.tsanchors.273bfac7ed26.unit
func TestStackedTypeScriptFlowsBindToOneDeclaration(t *testing.T) {
	anchors := recordedAnchors(t, "typescript/stacked-flows", behavioralAnchors)
	want := []flowAnchor{
		{id: "req.checkout.123456789abc", step: 2, description: "Reserve inventory"},
		{id: "req.payment.abcdef012345", step: 1, description: "Authorize the card"},
	}
	if got := flowAnchors(anchors); !slices.Equal(got, want) {
		t.Fatalf("anchors =\n%#v\nwant\n%#v", got, want)
	}
	for _, anchor := range anchors {
		if pointerValue(anchor.Selector) != "checkout" || *anchor.DeclarationLine != 3 {
			t.Fatalf("stacked anchor = %#v", anchor)
		}
	}
}

// @verifies scn.tsanchors.f39ae9632175.unit
func TestDescribedAnchorTextInStringsIsIgnored(t *testing.T) {
	anchors := recordedAnchors(t, "typescript/described-strings", behavioralAnchors)
	if len(anchors) != 1 || anchors[0].Description != "In a comment" || anchors[0].Line != 4 ||
		pointerValue(anchors[0].Selector) != "described" {
		t.Fatalf("anchors = %#v", anchors)
	}
}

// @verifies scn.languageadapters.6220e425f50a.unit
func TestTestSelectorsAreComposedPerRunner(t *testing.T) {
	got := recordedSelectors(t, "typescript/title-paths",
		"tests/unit/cart.test.ts", "tests/e2e/checkout.spec.ts", "tests/unit/rows.test.ts")
	wantRecorded(t, got, map[string]string{
		"scn.demo.000000000001": "stands alone@3",
		"scn.demo.000000000002": "Checkout Cart adds an item@7",
		"scn.demo.000000000003": "Checkout Cart removes an item@9",
		"scn.demo.000000000004": "Checkout pays@12",
		"scn.demo.000000000011": "Checkout@3",
		"scn.demo.000000000012": "Checkout Payment@5",
		"scn.demo.000000000013": "Checkout Payment pays @fast@8",
		"scn.demo.000000000014": "<none>",
		"scn.demo.000000000021": "<none>",
		"scn.demo.000000000022": "<none>",
		"scn.demo.000000000023": "after the blocks@11",
		"scn.demo.000000000031": "<none>",
		"scn.demo.000000000032": "adds an item@5",
	})
	goSelectors := recordedSelectors(t, "go/tests")
	if goSelectors["scn.demo.aaaaaaaaaaaa"] != "TestSave@6" {
		t.Fatalf("Go test selector = %v", goSelectors)
	}
}

// @verifies scn.testrunners.e73d7c7f602e.unit
func TestTitlePathsNameNestedTests(t *testing.T) {
	got := recordedSelectors(t, "typescript/title-paths", "tests/unit/cart.test.ts")
	if got["scn.demo.000000000002"] != "Checkout Cart adds an item@7" ||
		got["scn.demo.000000000001"] != "stands alone@3" {
		t.Fatalf("selectors = %v", got)
	}
}

// @verifies scn.testrunners.fdbb5ad11325.unit
func TestTitlePathsAnchorDescribeBlocks(t *testing.T) {
	got := recordedSelectors(t, "typescript/title-paths", "tests/e2e/checkout.spec.ts")
	if got["scn.demo.000000000011"] != "Checkout@3" || got["scn.demo.000000000012"] != "Checkout Payment@5" {
		t.Fatalf("selectors = %v", got)
	}
}

// @verifies scn.testrunners.3928e42140d3.unit
func TestTitlePathsLeaveInexactBlocksUnresolved(t *testing.T) {
	got := recordedSelectors(t, "typescript/title-paths", "tests/unit/rows.test.ts")
	if got["scn.demo.000000000021"] != "<none>" || got["scn.demo.000000000022"] != "<none>" ||
		got["scn.demo.000000000023"] != "after the blocks@11" {
		t.Fatalf("selectors = %v", got)
	}
}

// @verifies scn.testrunners.891bc7efce2d.unit
func TestNodeTestFilesKeepTheirTitles(t *testing.T) {
	got := recordedSelectors(t, "typescript/title-paths")
	if got["scn.demo.000000000032"] != "adds an item@5" || got["scn.demo.000000000031"] != "<none>" {
		t.Fatalf("selectors = %v", got)
	}
}

// @verifies scn.gosupport.7798d2c7e562.unit
func TestAnchorsBindToGoFunctionsMethodsAndTypes(t *testing.T) {
	wantRecorded(t, recordedSelectors(t, "go/declarations"), map[string]string{
		"req.demo.111111111111": "Store@6",
		"req.demo.222222222222": "Store.Save@9",
		"req.demo.333333333333": "Load@12",
		"req.demo.444444444444": "Plain.Name@15",
		"req.demo.555555555555": "Plain.Paren@20",
		"req.demo.666666666666": "Pair.Keys@23",
		"req.demo.777777777777": "Multi@31",
		"req.demo.aaaaaaaaaaaa": "Serve@4",
		"req.demo.bbbbbbbbbbbb": "main@4",
	})
}

// @verifies scn.gosupport.b462eec88fa7.unit
func TestAnchorsBindToGoVariablesConstantsAndGroups(t *testing.T) {
	wantRecorded(t, recordedSelectors(t, "go/grouped"), map[string]string{
		"req.demo.000000000001": "DefaultCart@4",
		"req.demo.000000000002": "Limit@7",
		"req.demo.000000000003": "Store@10",
		"req.demo.000000000004": "Beta@17",
		"req.demo.000000000005": "<none>",
	})
}

// @verifies scn.gosupport.43ffb660c8c2.unit
func TestGoAnchorsSkipCommentLines(t *testing.T) {
	wantRecorded(t, recordedSelectors(t, "go/comment-lines"), map[string]string{
		"req.demo.000000000001": "Add@14",
	})
}

// @verifies scn.gosupport.9bd4f6844031.unit
func TestAnchorsBindToGoTestFunctions(t *testing.T) {
	got := recordedSelectors(t, "go/tests")
	wantRecorded(t, got, map[string]string{
		"scn.demo.aaaaaaaaaaaa":      "TestSave@6",
		"scn.demo.bbbbbbbbbbbb":      "Test@10",
		"scn.demo.cccccccccccc.unit": "Test@10",
		"scn.demo.dddddddddddd":      "<none>",
		"scn.demo.eeeeeeeeeeee":      "<none>",
		"scn.demo.ffffffffffff":      "<none>",
		"scn.demo.111111111111":      "<none>",
		"scn.demo.222222222222":      "<none>",
		"scn.demo.444444444444":      "<none>",
		"scn.demo.555555555555":      "<none>",
		"scn.demo.666666666666":      "<none>",
		"scn.demo.777777777777":      "<none>",
		"scn.demo.888888888888":      "<none>",
		"scn.demo.999999999999":      "<none>",
	})
	for _, anchor := range recordedAnchors(t, "go/tests", behavioralAnchors) {
		if anchor.Kind != "test" {
			t.Fatalf("test file anchor = %#v", anchor)
		}
	}
}

// @verifies scn.gosupport.e5be73998aa9.unit
func TestAnchorsBindToGoTestsWithAnAliasedTestingImport(t *testing.T) {
	wantRecorded(t, recordedSelectors(t, "go/aliased-testing"), map[string]string{
		"scn.demo.000000000001": "TestName@6",
	})
}

// @verifies scn.gosupport.351e919a25ad.unit
func TestAnchorsIgnoreGoStringLiterals(t *testing.T) {
	wantRecorded(t, recordedSelectors(t, "go/strings"), map[string]string{
		"req.demo.333333333333": "Real@11",
	})
}

// @verifies scn.gosupport.29a77eab096c.unit
func TestUnattachedGoAnchorsAreReported(t *testing.T) {
	anchors := recordedAnchors(t, "go/unattached", behavioralAnchors)
	wantRecorded(t, recordedSelectors(t, "go/unattached"), map[string]string{
		"req.demo.111111111111": "<none>",
		"req.demo.333333333333": "<none>",
	})
	known := map[string]bool{"req.demo.111111111111": true, "req.demo.333333333333": true}
	diagnostics := anchorDiagnostics("implementation", anchors, known, known)
	if len(diagnostics) != 2 || !hasDiagnostic(diagnostics, "ANCHOR_TARGET_MISSING") {
		t.Fatalf("diagnostics = %#v", diagnostics)
	}
}

// @verifies scn.gosupport.8954a51cba0f.unit
func TestAGoFileThatDoesNotParseStopsVerification(t *testing.T) {
	result := recordedResponse(t, "go/syntax-error").Files[0]
	scan := languageScan{}
	err := scan.add(anchorFile{path: result.Path}, result, &languageAdapter{
		identity: LanguageAdapterIdentity{Name: "stele-go", Version: "0.1.0"},
	}, false)
	if err == nil || !strings.Contains(err.Error(), "internal/broken/broken.go:3") ||
		!strings.Contains(err.Error(), "stele-go") {
		t.Fatalf("error = %v", err)
	}
	var stderr strings.Builder
	if code := writeCommandError(&stderr, err); code != 2 || !strings.Contains(stderr.String(), "broken.go") {
		t.Fatalf("exit = %d, %q", code, stderr.String())
	}
}

// @verifies scn.languageadapters.ce70589417a3.unit
func TestATypeScriptFileThatDoesNotParseStopsVerification(t *testing.T) {
	result := recordedResponse(t, "typescript/syntax-error").Files[0]
	scan := languageScan{}
	err := scan.add(anchorFile{path: result.Path}, result, &languageAdapter{
		identity: LanguageAdapterIdentity{Name: "stele-typescript", Version: "0.1.0"},
	}, false)
	line := fmt.Sprintf("src/broken.ts:%d", result.Error.Line)
	if err == nil || !strings.Contains(err.Error(), line) || !strings.Contains(err.Error(), result.Error.Message) ||
		!strings.Contains(err.Error(), "stele-typescript") {
		t.Fatalf("error = %v", err)
	}
}

// @verifies scn.gosupport.ed75084ae8b6.unit
func TestAGoImplementationFlowBindsToItsFunction(t *testing.T) {
	anchors := recordedAnchors(t, "go/flow", behavioralAnchors)
	want := []flowAnchor{
		{id: "req.checkout.123456789abc", step: 2, description: "Reserve inventory"},
		{id: "req.payment.abcdef012345", step: 1, description: "Authorize the card"},
		{id: "req.checkout.123456789abc", step: 3, description: "Confirm the order"},
	}
	if got := flowAnchors(anchors); !slices.Equal(got, want) {
		t.Fatalf("anchors =\n%#v\nwant\n%#v", got, want)
	}
	for index, selector := range []string{"Checkout", "Checkout", "Confirm"} {
		if pointerValue(anchors[index].Selector) != selector {
			t.Fatalf("anchor %d = %#v, want %s", index, anchors[index], selector)
		}
	}
}

// @verifies scn.gosupport.11e895ce1f18.unit
func TestADescribedGoEvidenceAnchorBindsToItsTest(t *testing.T) {
	anchors := recordedAnchors(t, "go/described-evidence", behavioralAnchors)
	if len(anchors) != 1 {
		t.Fatalf("anchors = %#v", anchors)
	}
	anchor := anchors[0]
	if anchor.ID != "scn.checkout.abcdef012345" || anchor.EvidenceID != "scn.checkout.abcdef012345.ios.unit.2" ||
		anchor.Target != "ios" || anchor.Level != "unit" || anchor.Step != nil ||
		anchor.Description != "Covers the declined-card case" || anchor.Kind != "test" ||
		pointerValue(anchor.Selector) != "TestDeclinedCard" {
		t.Fatalf("evidence anchor = %#v", anchor)
	}
}

func TestCodeFilesBelowTestsContributeNoAnchors(t *testing.T) {
	result := recordedResponse(t, "typescript/declarations").Files[0]
	if anchors := languageFileAnchors(anchorFile{path: result.Path}, result, behavioralAnchors); len(anchors) != 0 {
		t.Fatalf("anchors = %#v", anchors)
	}
}

// stubbedBuiltIns replaces both built-in adapters with the generic stub,
// logging their requests to one file.
func stubbedBuiltIns(t *testing.T, root, mode string) string {
	t.Helper()
	command, log := configureLanguageStub(t, mode, "", "")
	languagesConfig(t, root, map[string]any{
		"stele-go": map[string]any{"command": append(slices.Clone(command), "stub=stele-go:go")},
		"stele-typescript": map[string]any{
			"command": append(slices.Clone(command), "stub=stele-typescript:typescript"),
		},
	})
	return log
}

// @verifies scn.languageadapters.ef43545fbba3.unit
func TestEachAdapterReceivesOneRequest(t *testing.T) {
	root := languagesFixture(t)
	log := stubbedBuiltIns(t, root, "generic")
	writeFixture(t, root, "internal/cart/cart.go", goCartSource)
	writeFixture(t, root, "internal/cart/cart_test.go", "package cart\n\n// @verifies scn.demo.bbbbbbbbbbbb\n"+
		"func TestAdd(t *testing.T) {}\n")
	writeFixture(t, root, "src/cart.ts", "// @implements req.demo.aaaaaaaaaaaa\nfunction total() {}\n")
	writeFixture(t, root, "src/checkout.tsx", "// @presents ui.checkout.0a1b2c3d4e5f\nfunction CheckoutPage() {}\n")
	writeFixture(t, root, "tests/checkout.test.ts", "// @captures ui.checkout.0a1b2c3d4e5f\ntest(\"TestCheckout\")\n"+
		"// @verifies scn.demo.bbbbbbbbbbbb\ntest(\"TestTotals\")\n")
	code, _, stderr := runCommand(t, "verify", "--root", root, "--change", "example", "--stage", "implementation")
	if code == 2 {
		t.Fatalf("verify = %d, %q", code, stderr)
	}
	requests := loggedLanguageRequests(t, log)
	files := map[string][]string{}
	for _, request := range requests {
		if !slices.Equal(request.Tags, []string{"captures", "implements", "presents", "verifies"}) {
			t.Fatalf("tags = %v", request.Tags)
		}
		for _, file := range request.Files {
			extension := strings.TrimPrefix(filepath.Ext(file.Path), ".")
			files[extension] = append(files[extension], file.Path)
		}
	}
	if len(requests) != 2 || len(files["go"]) != 2 || len(files["ts"])+len(files["tsx"]) != 3 {
		t.Fatalf("requests = %#v", requests)
	}
	scan, err := analyzeLanguages(diskFiles{}, root)
	if err != nil {
		t.Fatal(err)
	}
	if len(loggedLanguageRequests(t, log)) != 2 {
		t.Fatal("an unchanged project was analyzed again in the same process")
	}
	selectors := make([]string, 0)
	for _, anchor := range slices.Concat(scan.behavioral, scan.ui) {
		selectors = append(selectors, anchor.Annotation+" "+pointerValue(anchor.Selector))
	}
	slices.Sort(selectors)
	if !slices.Equal(selectors, []string{
		"captures TestCheckout", "implements Add", "implements total",
		"presents CheckoutPage", "verifies TestAdd", "verifies TestTotals",
	}) {
		t.Fatalf("anchors = %v", selectors)
	}
}

// @verifies scn.languageadapters.d3f293f438c0.unit
func TestAnInvalidAdapterResponseStopsTheCommand(t *testing.T) {
	root := languagesFixture(t)
	stubbedBuiltIns(t, root, "drop")
	writeFixture(t, root, "internal/cart/a.go", "package cart\n")
	writeFixture(t, root, "internal/cart/b.go", "package cart\n")
	code, _, stderr := runCommand(t, "verify", "--root", root, "--change", "example")
	if code != 2 || !strings.Contains(stderr, "stele-go") || !strings.Contains(stderr, "internal/cart/b.go") ||
		!strings.Contains(stderr, "invalid analysis") {
		t.Fatalf("verify = %d, %q", code, stderr)
	}
}

func TestAFailingAdapterStopsTheCommand(t *testing.T) {
	root := languagesFixture(t)
	stubbedBuiltIns(t, root, "fail")
	writeFixture(t, root, "internal/cart/a.go", "package cart\n")
	code, _, stderr := runCommand(t, "verify", "--root", root, "--change", "example")
	if code != 2 || !strings.Contains(stderr, "the language adapter stele-go 0.0.1 failed") ||
		!strings.Contains(stderr, "the stub adapter failed") {
		t.Fatalf("verify = %d, %q", code, stderr)
	}
}
