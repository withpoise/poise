//go:build integration

package tests

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Package access crosses from stele-build repositories to a user-owned scope.
// Exercise the actual shell guard without credentials or network access.
func TestPackageWorkflowsRequireTheUserOwnedRegistryToken(t *testing.T) {
	root := testRepositoryRoot(t)
	for _, workflow := range []struct {
		file string
		jobs []string
	}{
		{"ci.yml", []string{"lint", "verify", "self-verify", "check-changes"}},
		{"release.yml", []string{"publish"}},
		{"docs.yml", []string{"build"}},
	} {
		content := readText(t, filepath.Join(root, ".github", "workflows", workflow.file))
		for _, name := range workflow.jobs {
			t.Run(workflow.file+"/"+name, func(t *testing.T) {
				job := block(content, "  "+name+":")
				header, _, _ := strings.Cut(job, "    steps:")
				if !containsLine(header, publishToken) {
					t.Fatal("job does not supply STELE_PACKAGES_TOKEN to npm subprocesses")
				}
				steps := jobSteps(job)
				if len(steps) == 0 || !strings.Contains(steps[0], "name: Require GitHub Packages token") ||
					strings.Contains(steps[0], "if:") || strings.Contains(steps[0], continueOnErr) {
					t.Fatal("package-token check must run unconditionally before checkout and installs")
				}
				_, script, found := strings.Cut(steps[0], "run: |\n")
				if !found {
					t.Fatal("missing package-token shell guard")
				}
				for _, token := range []string{"", "fixture-package-token"} {
					command := exec.Command("bash", "-c", script)
					command.Env = []string{"NODE_AUTH_TOKEN=" + token}
					output, err := command.CombinedOutput()
					if token == "" {
						if err == nil || !strings.Contains(string(output), "STELE_PACKAGES_TOKEN is required") {
							t.Fatalf("empty token must fail clearly: %v, %s", err, output)
						}
					} else if err != nil || len(output) != 0 {
						t.Fatalf("set token must pass silently: %v", err)
					}
				}
			})
		}
	}
}
