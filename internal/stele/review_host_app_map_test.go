package stele

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
)

// appMapTemplate is the ride-hail fixture project prepared once per test
// run: the generator's commands take seconds, and no test changes it.
var appMapTemplate struct {
	once      sync.Once
	directory string
	err       error
}

// removeAppMapTemplate deletes the prepared project when the tests end.
func removeAppMapTemplate() {
	if appMapTemplate.directory != "" {
		_ = os.RemoveAll(appMapTemplate.directory)
	}
}

// prepareAppMapTemplate prepares the ride-hail fixture project as the
// fixture generator does: copied, with its scripted `stele ui` commands run
// through the project's own adapter, so its captures, thumbnails, and catalog
// are stored.
func prepareAppMapTemplate(t *testing.T) {
	t.Helper()
	appMapTemplate.once.Do(func() {
		appMapTemplate.directory, appMapTemplate.err = os.MkdirTemp("", "stele-app-map-template-")
		if appMapTemplate.err != nil {
			return
		}
		source := filepath.Join("..", "..", "fixtures", "app-map", "v1")
		appMapTemplate.err = copyDirectory(filepath.Join(source, "projects", "ride-hail"), appMapTemplate.directory)
		if appMapTemplate.err != nil {
			return
		}
		var script struct {
			Projects []struct {
				Copy []struct {
					From string `json:"from"`
					To   string `json:"to"`
				} `json:"copy"`
				UI []struct {
					Arguments []string `json:"args"`
					Exit      int      `json:"exit"`
				} `json:"ui"`
			} `json:"projects"`
		}
		content, err := os.ReadFile(filepath.Join(source, "fixture.json"))
		if err == nil {
			err = json.Unmarshal(content, &script)
		}
		for _, file := range script.Projects[0].Copy {
			if err == nil {
				err = copyOneFile(filepath.Join(appMapTemplate.directory, file.From),
					filepath.Join(appMapTemplate.directory, file.To))
			}
		}
		for _, command := range script.Projects[0].UI {
			var output bytes.Buffer
			arguments := append(append([]string{"ui"}, command.Arguments...), "--root", appMapTemplate.directory)
			if code := Run(arguments, &output, &output); err == nil && code != command.Exit {
				err = fmt.Errorf("stele %v = %d, want %d\n%s", command.Arguments, code, command.Exit, output.String())
			}
		}
		appMapTemplate.err = err
	})
	if appMapTemplate.err != nil {
		t.Fatal(appMapTemplate.err)
	}
}

// materializedAppMap is a copy of the prepared ride-hail fixture project,
// with its captures, thumbnails, and catalog stored. It returns the root.
func materializedAppMap(t *testing.T) string {
	t.Helper()
	prepareAppMapTemplate(t)
	root := t.TempDir()
	if err := copyDirectory(appMapTemplate.directory, root); err != nil {
		t.Fatal(err)
	}
	return root
}

// @verifies scn.appmap.4b7ed431e9a1.unit
func TestWorkspaceHostServesTheAppMapAndItsMedia(t *testing.T) {
	root := materializedAppMap(t)
	_, page := diskWorkspaceHost(t, root)
	status, body := hostGet(t, page, "api/session")
	var session workspaceSession
	if status != http.StatusOK || json.Unmarshal(body, &session) != nil || !slices.Contains(session.Routes,
		"api/app-map") {
		t.Fatalf("session = %d %s", status, body)
	}
	status, body = hostGet(t, page, "api/app-map")
	appMap, err := ComposeAppMap(root, AppMapRequest{})
	if err != nil {
		t.Fatal(err)
	}
	canonical, _ := CanonicalAppMapJSON(appMap)
	if status != http.StatusOK || !bytes.Equal(body, canonical) {
		t.Fatalf("api/app-map = %d\n%s", status, body)
	}
	// The thumbnail of a planned screen is served by digest through the map scope.
	var thumbnail *AppMapMedia
	for _, screen := range appMap.Screens {
		if screen.Key == "rider-accessibility-needs" {
			thumbnail = screen.Design.Thumbnail
		}
	}
	if thumbnail == nil {
		t.Fatalf("the planned screen has no thumbnail: %v", screenKeys(appMap))
	}
	hex := strings.TrimPrefix(thumbnail.Digest, "sha256:")
	response, content := hostMediaRequest(t, page, "media/"+hex+"?map", "")
	want, err := os.ReadFile(filepath.Join(root, "design", "rider-accessibility-needs-light.png"))
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusOK || response.Header.Get("Content-Type") != "image/png" ||
		!bytes.Equal(content, want) {
		t.Fatalf("thumbnail = %d %s (%d bytes)", response.StatusCode, response.Header.Get("Content-Type"), len(content))
	}
	if status, body := hostGet(t, page, "api/media/"+hex+"?map"); status != http.StatusOK ||
		!strings.Contains(string(body), "sha256:"+hex) {
		t.Fatalf("media status = %d %s", status, body)
	}
	// A digest the map does not reference is not found, and so is a request
	// that names no scope.
	missing := strings.Repeat("ab", 32)
	for _, path := range []string{"media/" + missing + "?map", "api/media/" + missing + "?map", "media/" + hex} {
		if status, _ := hostGet(t, page, path); status != http.StatusNotFound {
			t.Fatalf("%s = %d", path, status)
		}
	}
	// A request that changes state is not accepted.
	if status, _ := hostPost(t, page, "api/app-map", map[string]any{}); status != http.StatusMethodNotAllowed {
		t.Fatalf("POST api/app-map = %d", status)
	}
	if status, _ := hostPost(t, page, "media/"+hex+"?map", map[string]any{}); status == http.StatusOK {
		t.Fatalf("POST media = %d", status)
	}
}

func TestWorkspaceHostServesEveryMediaKindOfTheAppMap(t *testing.T) {
	root := materializedAppMap(t)
	_, page := diskWorkspaceHost(t, root)
	appMap, err := ComposeAppMap(root, AppMapRequest{})
	if err != nil {
		t.Fatal(err)
	}
	refs := appMapMediaRefs(appMap)
	kinds := map[string]bool{}
	for _, ref := range refs {
		kinds[ref.media.MediaType+"/"+ref.kind] = true
		hex := strings.TrimPrefix(ref.media.Digest, "sha256:")
		if response, _ := hostMediaRequest(t, page, "media/"+hex+"?map", ""); response.StatusCode != http.StatusOK {
			t.Fatalf("%s %s = %d", ref.kind, ref.media.Ref, response.StatusCode)
		}
	}
	for _, want := range []string{"image/png/ui"} {
		if !kinds[want] {
			t.Fatalf("the map references no %s: %v", want, kinds)
		}
	}
	// A catalog thumbnail, which no project scope owns, is served as well.
	for _, screen := range appMap.Screens {
		if screen.Status == appMapUnspecified && (screen.Design.Thumbnail == nil ||
			screen.Design.Thumbnail.Scope != nil) {
			t.Fatalf("unspecified screen = %#v", screen.Design)
		}
	}
}

func TestWorkspaceHostRefusesTheAppMapWhenItCannotBeComposed(t *testing.T) {
	root := copyAppMapFixture(t)
	backend, page := diskWorkspaceHost(t, root)
	writeFixture(t, root, "stele.config.json", `{"adapter": "unknown-backend"}`)
	status, body := hostGet(t, page, "api/app-map")
	if status != http.StatusBadRequest || !strings.Contains(string(body), `"bad_request"`) {
		t.Fatalf("api/app-map = %d %s", status, body)
	}
	if _, err := backend.appMapMedia(t.Context(), "sha256:"+strings.Repeat("0", 64)); err == nil {
		t.Fatal("media of an unreadable project was found")
	}
	cancelled, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := backend.appMapMedia(cancelled, "sha256:"+strings.Repeat("0", 64)); err == nil {
		t.Fatal("a cancelled lookup was answered")
	}
}

// copyOneFile copies a file, creating the directory of the target.
func copyOneFile(source, target string) error {
	content, err := os.ReadFile(source)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	return os.WriteFile(target, content, 0o644)
}

func TestAppMapMediaRefsCoverEveryKindOfReference(t *testing.T) {
	media := func(name string) AppMapMedia { return AppMapMedia{UiMediaRef: *stubImage(name)} }
	thumbnail := func(name string) *AppMapMedia { m := media(name); return &m }
	comparison := AppMapDesignComparison{
		Base:     &AppMapDesignSide{Thumbnail: thumbnail("base")},
		Proposed: &AppMapDesignSide{Thumbnail: thumbnail("proposed")},
	}
	appMap := ProjectAppMapV1{
		Screens: []AppMapScreen{{
			Design:           AppMapDesign{Thumbnail: thumbnail("thumbnail")},
			Capture:          AppMapCapture{Image: &AppMapCaptureImage{Role: "expected", Media: media("expected")}},
			RecordedCaptures: []AppMapRecordedCapture{{Image: media("recorded")}},
		}},
		Components: []AppMapComponent{{Design: AppMapDesign{Thumbnail: thumbnail("component")}}},
		Flows:      []AppMapFlow{{Recordings: []AppMapRecording{{Media: thumbnail("recording")}, {}}}},
		Overlays: []AppMapOverlay{{Screens: []AppMapOverlayScreen{{
			Design:   comparison,
			States:   []AppMapStateComparison{{Design: comparison}, {Design: AppMapDesignComparison{}}},
			Capture:  &AppMapCapture{Image: &AppMapCaptureImage{Role: "actual", Media: media("actual")}},
			Captures: []AppMapRecordedCapture{{Image: media("overlay-recorded")}},
		}, {Design: AppMapDesignComparison{Proposed: &AppMapDesignSide{}}}, {Capture: &AppMapCapture{}}}}},
	}
	digests := map[string]string{}
	for _, ref := range appMapMediaRefs(appMap) {
		digests[ref.media.Digest] = ref.kind
	}
	for _, name := range []string{
		"thumbnail", "expected", "recorded", "component", "recording", "base", "proposed",
		"actual",
		"overlay-recorded",
	} {
		if _, found := digests[stubImage(name).Digest]; !found {
			t.Fatalf("the refs lack %s: %v", name, digests)
		}
	}
	if digests[stubImage("expected").Digest] != reviewMediaExpected ||
		digests[stubImage("actual").Digest] != reviewMediaUI {
		t.Fatalf("kinds = %v", digests)
	}
}

func TestTheMediaOfEachTargetSideOfAScreenIsReferenced(t *testing.T) {
	scopeA, scopeB := targetScope("ui.rider.0a1b2c3d4e5f", "flow", "a"), targetScope("ui.rider.1b2c3d4e5f6a", "flow",
		"b")
	designed := func(name string) UiInventoryMember {
		return withDesign(targetMemberOf("k", "k", 1), "light", "design/"+name+".png", "", stubImage(name))
	}
	capture := func(scope UiScope, name string) uiCaptureState {
		return stubCapture(scope, "m-k", "light", "render", "passed", resultWith(func(entry *UiResultEntry) {
			entry.Actual = stubImage(name)
		}))
	}
	stateA := stubState(scopeA, stubInventory(scopeA, designed("thumb-a")), stubInventory(scopeA, designed("thumb-a")),
		"approved", capture(scopeA, "capture-a"))
	stateB := stubState(scopeB, stubInventory(scopeB, designed("thumb-b")), stubInventory(scopeB, designed("thumb-b")),
		"approved", capture(scopeB, "capture-b"))
	image := func(name string) RecordImage {
		return RecordImage{
			Ref: "artifacts/ui/records/" + name + ".png", Digest: digestOf(name),
			MediaType: "image/png", Bytes: 5,
		}
	}
	appMap := composeTargets(t, []appMapScope{specsOf(stateA, stateB)}, map[string]recordLoad{
		"a": targetRecordOf(t, "a", screenEntry("k", "K"), recordCapture{
			Kind: "capture", Screen: "k", Revision: "1",
			Variant: "light", Image: image("record-a"),
		}),
		"b": targetRecordOf(t, "b", screenEntry("k", "K"), recordCapture{
			Kind: "capture", Screen: "k", Revision: "2",
			Variant: "light", Image: image("record-b"),
		}),
	}, "a", "b")
	digests := map[string]bool{}
	for _, ref := range appMapMediaRefs(appMap) {
		digests[ref.media.Digest] = true
	}
	for _, name := range []string{"thumb-a", "thumb-b", "capture-a", "capture-b", "record-a", "record-b"} {
		if !digests[digestOf(name)] {
			t.Fatalf("the map does not reference %s: %v", name, digests)
		}
	}
}
