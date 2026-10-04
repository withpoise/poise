package stele

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

func annotationBody(t *testing.T, change string, anchor map[string]any, note, reviewer string) string {
	t.Helper()
	body, err := json.Marshal(map[string]any{"change": change, "anchor": anchor, "note": note, "reviewer": reviewer})
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

func requirementAnchor() map[string]any {
	return map[string]any{
		"kind": "requirement", "id": "req.demo.aaaaaaaaaaaa", "path": annotationSpecPath, "line": 7,
		"quote": "SHALL return the stored value",
	}
}

func noteGet(handler http.Handler, path string) *httptest.ResponseRecorder {
	return hostRecorderRequest(handler, http.MethodGet, path, "")
}

func notePost(handler http.Handler, path, body string) *httptest.ResponseRecorder {
	return hostRecorderRequest(handler, http.MethodPost, path, body)
}

// hostDelete sends an authorized same-origin DELETE.
func hostDelete(handler http.Handler, path string, change func(*http.Request)) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodDelete, "/secret/"+path, nil)
	request.Host, request.RemoteAddr = "127.0.0.1:43210", "127.0.0.1:53000"
	request.Header.Set("Origin", "http://127.0.0.1:43210")
	if change != nil {
		change(request)
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}

// @verifies scn.reviewerannotations.5a585a5efdf3.unit
func TestTheWorkspaceCreatesListsAndDeletesAnAnnotation(t *testing.T) {
	root, _ := annotationFixture(t)
	handler := advisoryWorkspaceHandler(t, root)
	created := hostRecorderRequest(handler, http.MethodPost, "api/annotations",
		annotationBody(t, "example", requirementAnchor(), "Name the stored value", "Ada"))
	var annotation ListedNote
	if created.Code != http.StatusOK || !decodeJSONString(created.Body.String(), &annotation) ||
		annotation.Author != "Ada" || annotation.Current.Status != anchorMatches {
		t.Fatalf("create: %d %s", created.Code, created.Body.String())
	}
	listed := noteGet(handler, "api/annotations?change=example")
	var list NoteList
	if listed.Code != http.StatusOK || !decodeJSONString(listed.Body.String(), &list) || list.SchemaVersion != 1 ||
		len(list.Annotations) != 1 || list.Annotations[0].ID != annotation.ID ||
		list.Annotations[0].Current.Text == "" || list.Notice != noteNotice {
		t.Fatalf("list: %d %s", listed.Code, listed.Body.String())
	}
	if other := noteGet(handler, "api/annotations?change=other"); !strings.Contains(other.Body.String(),
		`"annotations": []`) {
		t.Fatalf("another change's list: %s", other.Body.String())
	}
	if routes := sessionRoutes(t, handler); !slices.Contains(routes, "api/annotations") ||
		!slices.Contains(routes, "api/annotations/clear") {
		t.Fatalf("session routes = %v", routes)
	}
	deleted := hostDelete(handler, "api/annotations?id="+annotation.ID, nil)
	var cleared NotesCleared
	if deleted.Code != http.StatusOK || !decodeJSONString(deleted.Body.String(), &cleared) ||
		!slices.Equal(cleared.Cleared, []string{annotation.ID}) {
		t.Fatalf("delete: %d %s", deleted.Code, deleted.Body.String())
	}
	if again := hostDelete(handler, "api/annotations?id="+annotation.ID, nil); again.Code != http.StatusNotFound {
		t.Fatalf("second delete: %d", again.Code)
	}
	if none := hostDelete(handler, "api/annotations", nil); none.Code != http.StatusBadRequest {
		t.Fatalf("delete without an ID: %d", none.Code)
	}
	if final := noteGet(handler, "api/annotations"); !strings.Contains(final.Body.String(), `"annotations": []`) {
		t.Fatalf("final list: %s", final.Body.String())
	}
	if put := hostRecorderRequest(handler, http.MethodPut, "api/annotations",
		"{}"); put.Code != http.StatusMethodNotAllowed &&
		put.Code != http.StatusForbidden {
		t.Fatalf("PUT: %d", put.Code)
	}
	if get := noteGet(handler, "api/annotations/clear"); get.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET clear: %d", get.Code)
	}
}

// @verifies scn.reviewerannotations.22cae7d14676.unit
func TestAnAnnotationThroughTheRemoteWorkspaceNamesItsAuthor(t *testing.T) {
	root, _ := annotationFixture(t)
	backend, err := newDiskMCPReviewBackend(root)
	if err != nil {
		t.Fatal(err)
	}
	handler := remoteWorkspaceHandler(backend, backend.root)
	body := map[string]any{"change": "example", "anchor": requirementAnchor(), "note": "Name the stored value"}
	response := remoteRequest(handler, http.MethodPost, "api/annotations", body, nil)
	var created ListedNote
	if response.Code != http.StatusOK || !decodeJSONString(response.Body.String(), &created) ||
		created.Author != "jensvansteen" {
		t.Fatalf("remote create: %d %s", response.Code, response.Body.String())
	}
	impostor := map[string]any{"change": "example", "anchor": requirementAnchor(), "note": "Hi", "reviewer": "Mallory"}
	if refused := remoteRequest(handler, http.MethodPost, "api/annotations", impostor,
		nil); refused.Code != http.StatusForbidden {
		t.Fatalf("another reviewer's name: %d %s", refused.Code, refused.Body.String())
	}
	unlisted := func(request *http.Request) { request.Header.Set(tailscaleLoginHeader, "someone@example.com") }
	if refused := remoteRequest(handler, http.MethodPost, "api/annotations", body,
		unlisted); refused.Code != http.StatusForbidden {
		t.Fatalf("unlisted create: %d %s", refused.Code, refused.Body.String())
	}
	sameOrigin := func(request *http.Request) {
		unlisted(request)
		request.Header.Set("Origin", testRemoteOrigin)
	}
	if refused := remoteRequest(handler, http.MethodDelete, "api/annotations?id="+created.ID, nil,
		sameOrigin); refused.Code != http.StatusForbidden {
		t.Fatalf("unlisted delete: %d %s", refused.Code, refused.Body.String())
	}
	clearBody := map[string]any{"change": "example"}
	if refused := remoteRequest(handler, http.MethodPost, "api/annotations/clear", clearBody,
		unlisted); refused.Code != http.StatusForbidden {
		t.Fatalf("unlisted clear: %d %s", refused.Code, refused.Body.String())
	}
	if got := mustListAnnotations(t, root, ""); len(got) != 1 {
		t.Fatalf("an unlisted login changed the store: %v", got)
	}
	listed := remoteRequest(handler, http.MethodGet, "api/annotations", nil, nil)
	if listed.Code != http.StatusOK || !strings.Contains(listed.Body.String(), created.ID) {
		t.Fatalf("remote list: %d %s", listed.Code, listed.Body.String())
	}
}

// @verifies scn.reviewerannotations.c090af1c316a.unit
func TestTheWorkspaceClearsAChangesAnnotationsOrChosenOnes(t *testing.T) {
	root, _ := annotationFixture(t)
	handler := advisoryWorkspaceHandler(t, root)
	create := func(change string) string {
		var created ListedNote
		response := notePost(handler, "api/annotations", annotationBody(t, change, requirementAnchor(), "Note", "Ada"))
		if response.Code != http.StatusOK || !decodeJSONString(response.Body.String(), &created) {
			t.Fatalf("create: %d %s", response.Code, response.Body.String())
		}
		return created.ID
	}
	first, second, third := create("example"), create("example"), create("")
	clearBy := func(body string) (int, NotesCleared) {
		response := notePost(handler, "api/annotations/clear", body)
		var cleared NotesCleared
		decodeJSONString(response.Body.String(), &cleared)
		return response.Code, cleared
	}
	if code, cleared := clearBy(`{"ids":["` + first + `"]}`); code != http.StatusOK ||
		!slices.Equal(cleared.Cleared, []string{first}) {
		t.Fatalf("by ID: %d %v", code, cleared)
	}
	if code, cleared := clearBy(`{"change":"example"}`); code != http.StatusOK ||
		!slices.Equal(cleared.Cleared, []string{second}) ||
		!slices.Equal(annotationIDs(mustListAnnotations(t, root, "")), []string{third}) {
		t.Fatalf("by change: %d %v", code, cleared)
	}
	for _, body := range []string{
		`{"change":"example","ids":["` + third + `"]}`, `{}`, `{"ids":["nothing"]}`,
		`{"surprise":1}`,
	} {
		if code, _ := clearBy(body); code != http.StatusBadRequest && code != http.StatusNotFound {
			t.Errorf("%s: %d", body, code)
		}
	}
	if code, _ := clearBy(`{"ids":["nothing"]}`); code != http.StatusNotFound {
		t.Fatalf("unknown ID: %d", code)
	}
	if len(mustListAnnotations(t, root, "")) != 1 {
		t.Fatal("a refused clearing removed something")
	}
}

// @verifies scn.reviewerannotations.367f8602cc92.unit
func TestTheWorkspaceRefusesAnnotationChangesFromAnotherSite(t *testing.T) {
	root, _ := annotationFixture(t)
	handler := advisoryWorkspaceHandler(t, root)
	created := mustAnnotate(t, NoteCreation{
		Root: root, Change: "example", Author: "Ada", Note: "Note",
		Anchor: NoteAnchor{Kind: anchorText, Path: annotationSpecPath},
	})
	foreign := func(request *http.Request) { request.Header.Set("Origin", "http://evil.example") }
	noOrigin := func(request *http.Request) { request.Header.Del("Origin") }
	crossSite := func(request *http.Request) { request.Header.Set("Sec-Fetch-Site", "cross-site") }
	for name, change := range map[string]func(*http.Request){
		"foreign": foreign, "none": noOrigin,
		"cross-site": crossSite,
	} {
		if response := hostDelete(handler, "api/annotations?id="+created.ID,
			change); response.Code != http.StatusForbidden {
			t.Errorf("DELETE %s: %d", name, response.Code)
		}
	}
	post := func(path, body, origin, contentType string) int {
		request := httptest.NewRequest(http.MethodPost, "/secret/"+path, bytes.NewReader([]byte(body)))
		request.Host, request.RemoteAddr = "127.0.0.1:43210", "127.0.0.1:53000"
		request.Header.Set("Origin", origin)
		request.Header.Set("Content-Type", contentType)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		return response.Code
	}
	clearBody := `{"ids":["` + created.ID + `"]}`
	createBody := annotationBody(t, "example", requirementAnchor(), "Note", "Ada")
	for _, test := range []struct{ path, body, origin, contentType string }{
		{"api/annotations/clear", clearBody, "http://evil.example", "application/json"},
		{"api/annotations/clear", clearBody, "http://127.0.0.1:43210", "text/plain"},
		{"api/annotations", createBody, "http://evil.example", "application/json"},
		{"api/annotations", createBody, "http://127.0.0.1:43210", "text/plain"},
	} {
		if code := post(test.path, test.body, test.origin, test.contentType); code == http.StatusOK {
			t.Errorf("%#v was accepted", test)
		}
	}
	if got := mustListAnnotations(t, root, ""); len(got) != 1 {
		t.Fatalf("a foreign request changed the store: %v", got)
	}
	if response := hostDelete(handler, "api/annotations?id="+created.ID, nil); response.Code != http.StatusOK {
		t.Fatalf("a same-origin delete: %d", response.Code)
	}
}

// @verifies scn.reviewerannotations.90466ea98869.unit
func TestTheWorkspaceRefusesAnAnnotationThatNamesNothingReal(t *testing.T) {
	root, store := annotationFixture(t)
	handler := advisoryWorkspaceHandler(t, root)
	unknown := map[string]any{"kind": "scenario", "id": "scn.demo.zzzzzzzzzzzz", "path": annotationSpecPath}
	outside := map[string]any{"kind": "text", "path": "../notes.md"}
	for _, anchor := range []map[string]any{unknown, outside} {
		response := notePost(handler, "api/annotations", annotationBody(t, "example", anchor, "Note", "Ada"))
		if response.Code != http.StatusBadRequest || !strings.Contains(response.Body.String(), "bad_request") {
			t.Errorf("%v: %d %s", anchor, response.Code, response.Body.String())
		}
	}
	if bad := notePost(handler, "api/annotations", `{"surprise":true}`); bad.Code != http.StatusBadRequest {
		t.Fatalf("an unknown field: %d", bad.Code)
	}
	if entries := mustListAnnotations(t, root, ""); len(entries) != 0 {
		t.Fatalf("stored %v below %s", entries, store)
	}
}

func TestTheWorkspaceReportsAStoreThatCannotBeUsed(t *testing.T) {
	root, _ := annotationFixture(t)
	handler := advisoryWorkspaceHandler(t, root)
	noteDirectory = func() (string, error) { return "", errMCPNoProject }
	if response := noteGet(handler, "api/annotations"); response.Code != http.StatusInternalServerError {
		t.Fatalf("list: %d %s", response.Code, response.Body.String())
	}
}
