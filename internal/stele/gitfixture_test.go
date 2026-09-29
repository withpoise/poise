package stele

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// withoutGitVariables returns environment without any GIT_ variable. Git
// exports GIT_DIR, GIT_INDEX_FILE, and others to its hooks, and a linked
// worktree's hook points them at the repository being committed to, so any Git
// command that inherits them works on that repository whatever its directory.
func withoutGitVariables(environment []string) []string {
	kept := make([]string, 0, len(environment))
	for _, variable := range environment {
		if name, _, _ := strings.Cut(variable, "="); !strings.HasPrefix(name, "GIT_") {
			kept = append(kept, variable)
		}
	}
	return kept
}

// unsetGitVariables removes every GIT_ variable from the test process, so
// neither a fixture's Git nor the Stele code under test can reach the
// repository that runs the tests.
func unsetGitVariables() {
	for _, variable := range os.Environ() {
		if name, _, _ := strings.Cut(variable, "="); strings.HasPrefix(name, "GIT_") {
			if err := os.Unsetenv(name); err != nil {
				panic(err)
			}
		}
	}
}

// fixtureGitEnvironment is the environment of Git in the fixture repository
// root: no inherited GIT_ variable, Git pinned to root's own directory and work
// tree, a fixed identity, and no global or system configuration, so a
// developer's hooks, templates, and signing never apply.
func fixtureGitEnvironment(root string) []string {
	return append(withoutGitVariables(os.Environ()),
		"GIT_DIR="+filepath.Join(root, ".git"), "GIT_WORK_TREE="+root,
		"GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL="+os.DevNull,
		"GIT_AUTHOR_NAME=Stele", "GIT_AUTHOR_EMAIL=stele@example.com",
		"GIT_COMMITTER_NAME=Stele", "GIT_COMMITTER_EMAIL=stele@example.com",
	)
}

// fixtureGit runs git with arguments in the fixture repository root, which
// the first call creates with "init", and returns its standard output.
func fixtureGit(t *testing.T, root string, arguments ...string) string {
	t.Helper()
	command := exec.Command("git", append([]string{"-C", root}, arguments...)...)
	command.Env = fixtureGitEnvironment(root)
	var stderr bytes.Buffer
	command.Stderr = &stderr
	output, err := command.Output()
	if err != nil {
		t.Fatalf("git %v: %v\n%s%s", arguments, err, output, stderr.Bytes())
	}
	return string(output)
}
