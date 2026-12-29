package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stele-build/stele/internal/poise"
)

func TestOnlyNamedGoTests(t *testing.T) {
	t.Chdir(t.TempDir())
	base, err := exec.Command("go", "env", "GOROOT").Output()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", filepath.Join(strings.TrimSpace(string(base)), "bin"))
	t.Setenv("CGO_ENABLED", "0")
	t.Setenv("GOWORK", "off")
	files := map[string]string{
		"go.mod": "module demo\n\ngo 1.24\n",
		"demo_test.go": `package demo
import "testing"
func TestPass(t *testing.T){}
func TestFail(t *testing.T){ t.Fatal("deliberate failure") }
`,
	}
	for name, data := range files {
		if err := os.WriteFile(name, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	req := `{"schema":1,"checks":[{"key":"demo/one","test":{"runner":"go","path":"demo_test.go","name":"TestPass"}}],
 "journeys":[{"key":"demo/two","test":{"runner":"go","path":"demo_test.go","name":"TestFail"}}]}`
	var out bytes.Buffer
	if err := run(strings.NewReader(req), &out); err != nil {
		t.Fatal(err)
	}
	var response poise.Response
	if err := json.Unmarshal(out.Bytes(), &response); err != nil || len(response.Runs) != 2 {
		t.Fatal(err, response)
	}
	if !*response.Runs[0].Passed || *response.Runs[1].Passed {
		t.Fatal(out.String())
	}
	if err := run(strings.NewReader(strings.Replace(req, "TestPass", "TestMissing", 1)), &out); err == nil {
		t.Fatal("accepted missing Go selector")
	}
}
