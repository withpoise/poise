package stele

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const catalogAdapter = `import { appendFileSync, mkdirSync, readFileSync, writeFileSync } from "node:fs";
import { dirname } from "node:path";
const requestPath = process.argv[process.argv.indexOf("--request") + 1];
if (process.env.STELE_UI_REQUEST !== requestPath) process.exit(9);
const request = JSON.parse(readFileSync(requestPath, "utf8"));
appendFileSync("adapter-calls.log", request.operation + " " + requestPath + "\n");
let mode = "ok";
try { mode = readFileSync("adapter-mode.txt", "utf8").trim(); } catch {}
if (mode === "exit3") process.exit(3);
if (mode === "exit5") process.exit(5);
if (mode === "no-output") process.exit(0);
mkdirSync(dirname(request.result), { recursive: true });
writeFileSync(request.result, readFileSync("adapter-catalog.json"));
`

// designCatalogFixture is the checkout project configured with a stand-in adapter
// that answers a catalog request with adapter-catalog.json.
func designCatalogFixture(t *testing.T) string {
	t.Helper()
	root := uiFixture(t)
	writeFixture(t, root, "scripts/catalog-adapter.mjs", catalogAdapter)
	writeFixture(t, root, "stele.config.json", `{"schemaVersion": 1, "adapter": "openspec", "change": "checkout", `+
		`"ui": {"adapter": {"command": ["node", "scripts/catalog-adapter.mjs"]}}}`)
	return root
}

// catalogScreens writes count designed screens as files and returns them.
func catalogScreens(t *testing.T, root string, count int) []UiCatalogScreen {
	t.Helper()
	screens := make([]UiCatalogScreen, 0, count)
	for index := range count {
		content := fmt.Sprintf("design of screen %d", index)
		path := fmt.Sprintf("design/screen-%d.png", index)
		writeFixture(t, root, path, content)
		screens = append(screens, UiCatalogScreen{
			Key: fmt.Sprintf("screen-%d", index), Title: fmt.Sprintf("Screen %d", index), Group: "Group",
			Design: UiCatalogDesign{Locator: path, Digest: uiContentDigest([]byte(content))},
		})
	}
	return screens
}

// writeCatalog sets what the stand-in adapter answers.
func writeCatalog(t *testing.T, root string, catalog UiDesignCatalogV1) {
	t.Helper()
	content, err := json.Marshal(catalog)
	if err != nil {
		t.Fatal(err)
	}
	writeFixture(t, root, "adapter-catalog.json", string(content))
}

func fileCatalog(screens []UiCatalogScreen) UiDesignCatalogV1 {
	return UiDesignCatalogV1{
		SchemaVersion: 1, Provider: "file", ProviderVersion: "1.0.0", Revision: "etag-1", Screens: screens,
	}
}

// runCatalog runs `stele ui catalog`.
func runCatalog(t *testing.T, root string, arguments ...string) (int, string, string) {
	t.Helper()
	return runUI(t, root, append([]string{"catalog"}, arguments...)...)
}

// @verifies scn.appmap.9e122eca13b4.integration
func TestUICatalogStoresTheDesignCatalog(t *testing.T) {
	root := designCatalogFixture(t)
	writeCatalog(t, root, fileCatalog(catalogScreens(t, root, 5)))
	code, stdout, stderr := runCatalog(t, root)
	if code != 0 || !strings.Contains(stdout,
		"✓ current      5 designed screens stored in artifacts/ui/catalog/catalog.json") {
		t.Fatalf("ui catalog = %d\n%s%s", code, stdout, stderr)
	}
	var stored UiDesignCatalogV1
	mustJSONUnmarshal(t, readTestFile(t, root, uiCatalogPath), &stored)
	if stored.Provider != "file" || len(stored.Screens) != 5 || stored.Screens[0].Key != "screen-0" {
		t.Fatalf("stored catalog = %#v", stored)
	}
	var record UiCatalogRefreshRecord
	mustJSONUnmarshal(t, readTestFile(t, root, uiCatalogRefresh), &record)
	if record.Status != "current" || record.Reason != "" {
		t.Fatalf("refresh record = %#v", record)
	}
	// The request names the distinct design sources and the safe outputs.
	var request UiAdapterRequestV1
	mustJSONUnmarshal(t, readTestFile(t, root, strings.TrimPrefix(lineAfter(stdout, "Request: "), "")), &request)
	if request.Operation != "catalog" || len(request.Scopes) != 0 ||
		len(request.Sources) != 1 || request.Sources[0] != (UiCatalogSource{Provider: "file", Locator: uiDesignPath}) ||
		!strings.HasPrefix(request.Result, uiCatalogResults+"/") || !strings.HasPrefix(request.OutputDir,
		uiCatalogMediaDir+"/") {
		t.Fatalf("request = %#v", request)
	}
	// The next app map reports the catalog and its five unspecified screens.
	appMap, err := ComposeAppMap(root, AppMapRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if appMap.Catalog.State != "stored" || appMap.Catalog.Provider != "file" || appMap.Catalog.Screens != 5 ||
		appMap.Catalog.Revision != "etag-1" || appMap.Catalog.Refresh == nil ||
		appMap.Catalog.Refresh.Status != "current" ||
		appMap.Counts.Unspecified != 5 {
		t.Fatalf("map catalog = %#v counts %#v", appMap.Catalog, appMap.Counts)
	}
	// --json prints the result, and a repeat replaces the stored catalog.
	writeCatalog(t, root, fileCatalog(catalogScreens(t, root, 2)))
	code, stdout, _ = runCatalog(t, root, "--json")
	var result uiCatalogResult
	mustJSONUnmarshal(t, stdout, &result)
	if code != 0 || result.Screens != 2 || result.Refresh.Status != "current" {
		t.Fatalf("--json = %d %#v", code, result)
	}
}

// @verifies scn.appmap.560919ffffd4.integration
func TestUICatalogKeepsThePreviousCatalogWhenTheAdapterCannotList(t *testing.T) {
	root := designCatalogFixture(t)
	writeCatalog(t, root, fileCatalog(catalogScreens(t, root, 5)))
	if code, stdout, stderr := runCatalog(t, root); code != 0 {
		t.Fatalf("first catalog = %d\n%s%s", code, stdout, stderr)
	}
	stored := readTestFile(t, root, uiCatalogPath)
	writeFixture(t, root, "adapter-mode.txt", "exit3")
	code, stdout, _ := runCatalog(t, root)
	if code != 1 || !strings.Contains(stdout, "unavailable") ||
		!strings.Contains(stdout, "the adapter reported its provider unavailable (exit code 3)") ||
		!strings.Contains(stdout, "5 designed screens in the stored catalog") {
		t.Fatalf("unavailable catalog = %d\n%s", code, stdout)
	}
	if readTestFile(t, root, uiCatalogPath) != stored {
		t.Fatal("an unavailable adapter replaced the stored catalog")
	}
	var record UiCatalogRefreshRecord
	mustJSONUnmarshal(t, readTestFile(t, root, uiCatalogRefresh), &record)
	if record.Status != "unavailable" {
		t.Fatalf("refresh record = %#v", record)
	}
	appMap, err := ComposeAppMap(root, AppMapRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if appMap.Catalog.State != "stored" || appMap.Catalog.Screens != 5 ||
		appMap.Catalog.Refresh.Status != "unavailable" {
		t.Fatalf("map catalog = %#v", appMap.Catalog)
	}
}

func TestUICatalogRecordsEveryKindOfFailedRefresh(t *testing.T) {
	root := designCatalogFixture(t)
	good := catalogScreens(t, root, 2)
	for _, test := range []struct {
		name   string
		mode   string
		edit   func(*UiDesignCatalogV1)
		raw    string
		status string
		want   string
	}{
		{"no output", "no-output", nil, "", "unavailable", "the adapter wrote no catalog"},
		{"other exit code", "exit5", nil, "", "unavailable", "the adapter exited with code 5 and wrote no catalog"},
		{"malformed JSON", "ok", nil, "{", "invalid", "the catalog is invalid: unexpected EOF"},
		{"unknown field", "ok", nil, `{"schemaVersion": 1, "extra": true}`, "invalid", "unknown field"},
		{
			"schema version", "ok", func(c *UiDesignCatalogV1) { c.SchemaVersion = 2 }, "", "invalid",
			"schemaVersion 2 is not supported",
		},
		{
			"no provider", "ok", func(c *UiDesignCatalogV1) { c.Provider = "" }, "", "invalid",
			"the catalog must name its provider and provider version",
		},
		{"too many screens", "ok", func(c *UiDesignCatalogV1) {
			c.Screens = make([]UiCatalogScreen, uiCatalogMaxScreens+1)
		}, "", "invalid", "5001 screens exceed the limit of 5000"},
		{
			"bad key", "ok", func(c *UiDesignCatalogV1) { c.Screens[0].Key = "Screen One" }, "", "invalid",
			"screen Screen One: key must use lowercase letters, digits, and hyphens",
		},
		{
			"missing key", "ok", func(c *UiDesignCatalogV1) { c.Screens[1].Key = "" }, "", "invalid",
			"screen 2: key must use",
		},
		{
			"duplicate key", "ok", func(c *UiDesignCatalogV1) { c.Screens[1].Key = c.Screens[0].Key }, "", "invalid",
			"screen screen-0: duplicate screen key",
		},
		{
			"empty title", "ok", func(c *UiDesignCatalogV1) { c.Screens[0].Title = " " }, "", "invalid",
			"screen screen-0: title is empty",
		},
		{
			"empty locator", "ok", func(c *UiDesignCatalogV1) { c.Screens[0].Design.Locator = "" }, "", "invalid",
			"screen screen-0: design.locator is empty",
		},
		{
			"bad digest", "ok", func(c *UiDesignCatalogV1) { c.Screens[0].Design.Digest = "md5:1" }, "", "invalid",
			"screen screen-0: design.digest must be sha256",
		},
		{
			"bad elements", "ok",
			func(c *UiDesignCatalogV1) { c.Screens[0].Elements = map[string]int{"button": -1} }, "",
			"invalid", "screen screen-0: field elements counts -1 button",
		},
		{
			"changed file", "ok", func(c *UiDesignCatalogV1) { c.Screens[0].Design.Digest = digestOf("other") }, "",
			"invalid", "screen screen-0: design.locator design/screen-0.png does not match its digest",
		},
		{
			"unsafe file", "ok", func(c *UiDesignCatalogV1) { c.Screens[0].Design.Locator = "../outside.png" }, "",
			"invalid", "UI_REFERENCE_UNSAFE: screen screen-0: design.locator ../outside.png is unsafe",
		},
		{"remote thumbnail", "ok", func(c *UiDesignCatalogV1) {
			c.Screens[0].Thumbnail = &UiMediaRef{
				Ref: "artifacts/ui/catalog/media/x.png", Digest: digestOf("x"), MediaType: "image/png", Bytes: 1,
				Width: 1, Height: 1, Remote: &ArtifactRemote{Endpoint: "e", Bucket: "b", Key: "k"},
			}
		}, "", "invalid", "design.thumbnail carries remote, which only Stele writes"},
	} {
		t.Run(test.name, func(t *testing.T) {
			writeFixture(t, root, "adapter-mode.txt", test.mode)
			catalog := fileCatalog(append([]UiCatalogScreen{}, good...))
			if test.edit != nil {
				test.edit(&catalog)
			}
			writeCatalog(t, root, catalog)
			if test.raw != "" {
				writeFixture(t, root, "adapter-catalog.json", test.raw)
			}
			code, stdout, _ := runCatalog(t, root)
			if code != 1 || !strings.Contains(stdout, test.status) || !strings.Contains(stdout, test.want) {
				t.Fatalf("catalog = %d, want %s %q\n%s", code, test.status, test.want, stdout)
			}
			var record UiCatalogRefreshRecord
			mustJSONUnmarshal(t, readTestFile(t, root, uiCatalogRefresh), &record)
			if record.Status != test.status {
				t.Fatalf("refresh record = %#v", record)
			}
			if _, err := os.Stat(filepath.Join(root, uiCatalogPath)); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("a failed refresh stored a catalog: %v", err)
			}
		})
	}
}

func TestUICatalogReportsAnUnconfiguredOrUnstartableAdapter(t *testing.T) {
	root := designCatalogFixture(t)
	writeFixture(t, root, "stele.config.json", `{"schemaVersion": 1, "adapter": "openspec", "change": "checkout"}`)
	code, stdout, _ := runCatalog(t, root)
	if code != 1 || !strings.Contains(stdout, "no ui.adapter.command is configured in stele.config.json") {
		t.Fatalf("no adapter = %d\n%s", code, stdout)
	}
	writeFixture(t, root, "stele.config.json", `{"schemaVersion": 1, "adapter": "openspec", "change": "checkout", `+
		`"ui": {"adapter": {"command": ["node", "scripts/catalog-adapter.mjs"]}}}`)
	original := startUIAdapter
	t.Cleanup(func() { startUIAdapter = original })
	startUIAdapter = func(uiProcess) (int, error) { return 0, errors.New("no such program") }
	code, stdout, _ = runCatalog(t, root)
	if code != 1 || !strings.Contains(stdout, "the adapter command node could not be started: no such program") {
		t.Fatalf("unstartable adapter = %d\n%s", code, stdout)
	}
}

func TestUICatalogWithoutDesignSourcesHasNothingToCatalog(t *testing.T) {
	root := evidenceFixture(t)
	if code, stdout, _ := runCatalog(t, root); code != 0 ||
		!strings.Contains(stdout, "No UI scope names a design source; there is nothing to catalog.") {
		t.Fatalf("no sources = %d\n%s", code, stdout)
	}
	if code, stdout, _ := runCatalog(t, root, "--json"); code != 0 || !strings.Contains(stdout, `"uiPlan": false`) {
		t.Fatalf("no sources --json = %d\n%s", code, stdout)
	}
}

func TestUICatalogRefusesOptionsOfAScopedCommand(t *testing.T) {
	root := designCatalogFixture(t)
	for _, arguments := range [][]string{{"--change", "checkout"}, {uiFlowScope}, {"--specs"}} {
		code, stdout, stderr := runCatalog(t, root, arguments...)
		if code != 2 || stdout != "" || stderr == "" {
			t.Fatalf("%v = %d %q %q", arguments, code, stdout, stderr)
		}
	}
}

func TestUICatalogCommandFailsWhenTheProjectCannotBeRead(t *testing.T) {
	root := designCatalogFixture(t)
	original := absolutePath
	t.Cleanup(func() { absolutePath = original })
	absolutePath = func(string) (string, error) { return "", errors.New("absolute failed") }
	var stdout, stderr bytes.Buffer
	if code := uiCatalogCommand(options{root: root}, &stdout, &stderr); code != 2 ||
		!strings.Contains(stderr.String(), "absolute failed") {
		t.Fatalf("unreadable project = %d %q", code, stderr.String())
	}
}
