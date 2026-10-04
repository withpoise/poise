package stele

import (
	"os"
	"testing"
)

// TestMain clears the GitHub Actions environment, so tests that do not set it
// themselves behave the same locally and in CI, and failing fixtures print no
// annotations into this repository's job log. It also clears every GIT_
// variable, so a run from a Git hook never reaches the hook's repository.
//
// With STELE_TEST_LANGUAGE_ADAPTER set, the test binary is a language adapter
// instead; see language_adapter_stub_test.go. With STELE_TEST_SOURCE_ADAPTER
// set, it is a source adapter; see sources_helpers_test.go.
func TestMain(m *testing.M) {
	if mode := os.Getenv(languageStubModeVariable); mode != "" {
		os.Exit(runLanguageStub(mode, os.Stdin, os.Stdout, os.Stderr))
	}
	if mode := os.Getenv(sourceStubModeVariable); mode != "" {
		os.Exit(runSourceStub(mode, os.Stdin, os.Stdout, os.Stderr))
	}
	for _, name := range []string{"GITHUB_ACTIONS", "GITHUB_WORKSPACE", "GITHUB_STEP_SUMMARY"} {
		if err := os.Unsetenv(name); err != nil {
			panic(err)
		}
	}
	unsetGitVariables()
	// A decision records Git's name and email only when a test stubs them, so
	// no test reads the machine's Git configuration.
	gitUserEmail = func(string) string { return "" }
	gitUserName = func(string) string { return "" }
	cache, err := os.MkdirTemp("", "stele-language-cache-")
	if err != nil {
		panic(err)
	}
	languageCacheDirectory = func() string { return cache }
	code := m.Run()
	removeAppMapTemplate()
	_ = os.RemoveAll(cache) // The run's result is known; cleanup is best-effort.
	os.Exit(code)
}
