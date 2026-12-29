package main

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/stele-build/stele/internal/poise"
)

func TestLanguageResponse(t *testing.T) {
	var a analysis
	data := `{"protocolVersion":1,"files":[{"path":"price.kt","declarations":[{"name":"Price.round","line":1}],
 "tests":[{"kind":"suite","line":1},{"kind":"test","titlePath":[{"title":"Suite"},{"title":"rounds"}],"line":2}],
 "annotations":[{"tag":"verifies","text":"ignored"}]}]}`
	if err := json.Unmarshal([]byte(data), &a); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{"price.kt": "a\nb"}
	rows, err := a.candidates(files)
	if err != nil || len(rows) != 2 || rows[1].Name != "Suite.rounds" || rows[0].Name != "Price.round" {
		t.Fatal(rows, err)
	}
	if _, err := a.candidates(map[string]string{"other.kt": "a\nb"}); err == nil {
		t.Fatal("foreign source accepted")
	}
	a.Files[0].Tests[1].Line = 3
	if _, err := a.candidates(files); err == nil {
		t.Fatal("invalid source location")
	}
	t.Setenv("POISE_LANGUAGES", "")
	if _, err := languages(".")(".kt", files); !errors.Is(err, poise.ErrLanguageUnavailable) {
		t.Fatal(err)
	}
	t.Setenv("POISE_LANGUAGES", `{".kt":["./project-script"]}`)
	if _, err := languages(".")(".kt", files); err == nil {
		t.Fatal("relative executable accepted")
	}
}
