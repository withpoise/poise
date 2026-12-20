//go:build integration

package tests

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Package access crosses from withpoise repositories to a user-owned scope.
// Exercise the actual shell guard without credentials or network access.
func TestReleaseRequiresTheUserOwnedRegistryToken(t *testing.T) {
	root := testRepositoryRoot(t)
	content := readText(t, filepath.Join(root, ".github", "workflows", "release.yml"))
	job := block(content, "  publish:")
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
}

func TestChecksInstallLockedArchivesWithoutPackageCredentials(t *testing.T) {
	root := testRepositoryRoot(t)
	for file, jobs := range map[string][]string{
		"ci.yml":   {"lint", "verify", "self-verify", "check-changes"},
		"docs.yml": {"build"},
	} {
		content := readText(t, filepath.Join(root, ".github", "workflows", file))
		if strings.Contains(content, "STELE_PACKAGES_TOKEN") || strings.Contains(content, "NODE_AUTH_TOKEN") {
			t.Errorf("%s must not receive package credentials", file)
		}
		for _, name := range jobs {
			t.Run(file+"/"+name, func(t *testing.T) {
				for _, step := range jobSteps(block(content, "  "+name+":")) {
					if !containsLine(step, "run: bash scripts/install-ci.sh") {
						continue
					}
					if !containsLine(step, "GH_TOKEN: ${{ github.token }}") ||
						strings.Contains(step, "if:") || strings.Contains(step, continueOnErr) {
						t.Fatal("install must use the repository token and fail on errors")
					}
					return
				}
				t.Fatal("missing locked install")
			})
		}
	}
}
