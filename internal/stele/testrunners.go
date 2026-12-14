package stele

import (
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// Test runner names a runners entry of stele.config.json may use.
const (
	nodeRunner       = "node"
	vitestRunner     = "vitest"
	playwrightRunner = "playwright"
	jestRunner       = "jest"
	swiftRunner      = "swift"
	xcodebuildRunner = "xcodebuild"
	gradleRunner     = "gradle"
)

// Working directory modes of a runners entry.
const (
	runnerCwdRoot    = "root"
	runnerCwdPackage = "package"
	// runnerCwdProject is the xcodebuild default: the folder of the entry's
	// project or workspace, or the root without one. It is not configurable.
	runnerCwdProject = "project"
)

// TestRunnerConfig is one entry of the runners array of stele.config.json:
// which runner executes the test files its globs match, and how.
type TestRunnerConfig struct {
	Runner  string          `json:"runner"`
	Match   []string        `json:"match"`
	Command []string        `json:"command,omitempty"`
	Cwd     string          `json:"cwd,omitempty"`
	Batch   runnerBatchMode `json:"batch,omitempty"`
	Markers []string        `json:"markers,omitempty"`
	// Env adds environment variables to the runner's processes.
	Env map[string]string `json:"env,omitempty"`
	// Exclusive keeps the entry's batches from running at the same time as
	// any other exclusive batch.
	Exclusive bool `json:"exclusive,omitempty"`
	// Target is the test target of every file a swift or xcodebuild entry
	// matches; Scheme, Destination, Project, and Workspace configure an
	// xcodebuild entry.
	Target      *string `json:"target,omitempty"`
	Scheme      *string `json:"scheme,omitempty"`
	Destination *string `json:"destination,omitempty"`
	Project     *string `json:"project,omitempty"`
	Workspace   *string `json:"workspace,omitempty"`
	// Task is the Gradle task that runs every file a gradle entry matches.
	Task *string `json:"task,omitempty"`
}

// environmentNamePattern is the form of an environment variable name.
var environmentNamePattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// testRunnerEntry is a validated runners entry with its compiled globs.
type testRunnerEntry struct {
	config   TestRunnerConfig
	patterns []*regexp.Regexp
	// index is the entry's position in the runners array.
	index int
}

// testRunners is the validated, ordered runner registry of a project. A nil
// registry means the project configures no runners.
type testRunners struct {
	entries []testRunnerEntry
}

// runnerDefaults are the command, working directory, markers, and supported
// test file extensions of each runner.
var runnerDefaults = map[string]struct {
	command    []string
	cwd        string
	markers    []string
	extensions []string
}{
	nodeRunner: {
		command:    []string{"node", "--test"},
		cwd:        runnerCwdRoot,
		markers:    []string{"package.json"},
		extensions: []string{".mts", ".ts"},
	},
	vitestRunner: {
		command:    []string{"npx", "vitest", "run"},
		cwd:        runnerCwdPackage,
		markers:    append(append(configFileNames("vitest"), configFileNames("vite")...), "package.json"),
		extensions: []string{".mts", ".ts", ".tsx"},
	},
	jestRunner: {
		command:    []string{"npx", "jest"},
		cwd:        runnerCwdPackage,
		markers:    append(append(configFileNames("jest"), "jest.config.json"), "package.json"),
		extensions: []string{".mts", ".ts", ".tsx"},
	},
	playwrightRunner: {
		command:    []string{"npx", "playwright", "test"},
		cwd:        runnerCwdPackage,
		markers:    configFileNames("playwright"),
		extensions: []string{".mts", ".ts", ".tsx"},
	},
	swiftRunner: {
		command:    []string{"swift", "test"},
		cwd:        runnerCwdPackage,
		markers:    []string{"Package.swift"},
		extensions: []string{".swift"},
	},
	xcodebuildRunner: {
		command:    []string{"xcodebuild", "test"},
		cwd:        runnerCwdProject,
		extensions: []string{".swift"},
	},
	gradleRunner: {
		command:    []string{"./gradlew"},
		cwd:        runnerCwdPackage,
		markers:    gradleSettingsFiles,
		extensions: []string{".kt"},
	},
}

// configFileNames lists the configuration file names of a tool.
func configFileNames(tool string) []string {
	names := make([]string, 0, 6)
	for _, extension := range []string{"ts", "mts", "cts", "js", "mjs", "cjs"} {
		names = append(names, tool+".config."+extension)
	}
	return names
}

// parseTestRunners strictly decodes the runners array of stele.config.json.
// Any problem names the entry, so every command stops before verifying.
//
// @implements req.testrunners.2aaaee13ec07
func parseTestRunners(raw json.RawMessage) (*testRunners, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	var entries []json.RawMessage
	if err := json.Unmarshal(raw, &entries); err != nil {
		return nil, runnersConfigError("runners must be an array of runner entries")
	}
	runners := &testRunners{}
	for index, entry := range entries {
		config, problem := decodeTestRunner(entry)
		patterns := make([]*regexp.Regexp, 0, len(config.Match))
		for _, pattern := range config.Match {
			if problem != "" {
				break
			}
			var compiled []*regexp.Regexp
			compiled, problem = compileRunnerGlob(pattern)
			patterns = append(patterns, compiled...)
		}
		if problem != "" {
			return nil, runnersConfigError(fmt.Sprintf("runners[%d]: %s", index, problem))
		}
		runners.entries = append(runners.entries, testRunnerEntry{config: config, patterns: patterns, index: index})
	}
	return runners, nil
}

func runnersConfigError(problem string) error {
	return fmt.Errorf("invalid runners in stele.config.json: %s", problem)
}

// decodeTestRunner reads one entry, rejecting unknown keys and invalid values.
func decodeTestRunner(raw json.RawMessage) (TestRunnerConfig, string) {
	var config TestRunnerConfig
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&config); err != nil {
		return config, strings.TrimPrefix(err.Error(), "json: ")
	}
	return config, testRunnerProblem(config)
}

// testRunnerProblem explains why a decoded entry is invalid, or returns "".
func testRunnerProblem(config TestRunnerConfig) string {
	if _, supported := runnerDefaults[config.Runner]; !supported {
		return fmt.Sprintf("unsupported runner %q; supported runners: gradle, jest, node, playwright, swift, "+
			"vitest, xcodebuild", config.Runner)
	}
	if problem := cmp.Or(swiftRunnerProblem(config), gradleRunnerProblem(config)); problem != "" {
		return problem
	}
	switch {
	case config.Batch != "" && config.Runner != playwrightRunner &&
		config.Runner != vitestRunner && config.Runner != jestRunner:
		return `batch is supported only for playwright, vitest, and jest`
	case len(config.Match) == 0:
		return "match must list at least one glob pattern"
	case config.Command != nil && (len(config.Command) == 0 || strings.TrimSpace(config.Command[0]) == ""):
		return "command must list the program and its arguments"
	case config.Markers != nil && config.Cwd != runnerCwdPackage:
		return `markers need "cwd": "package"`
	case config.Markers != nil && len(config.Markers) == 0:
		return "markers must list at least one file name"
	}
	for _, name := range slices.Sorted(maps.Keys(config.Env)) {
		if !environmentNamePattern.MatchString(name) || strings.HasPrefix(name, "STELE_") {
			return fmt.Sprintf("env name %q must be a letter or underscore followed by letters, digits, or "+
				"underscores, and must not start with STELE_", name)
		}
	}
	for _, marker := range config.Markers {
		if marker == "" || strings.ContainsAny(marker, `/\`) {
			return fmt.Sprintf("marker %q must be a file name", marker)
		}
	}
	if config.Cwd == "" || config.Cwd == runnerCwdRoot || config.Cwd == runnerCwdPackage {
		return ""
	}
	cleaned := path.Clean(config.Cwd)
	if strings.HasPrefix(config.Cwd, "/") || strings.Contains(config.Cwd, `\`) || cleaned == ".." ||
		strings.HasPrefix(cleaned, "../") {
		return fmt.Sprintf("cwd %q must be root, package, or a directory relative to the project root", config.Cwd)
	}
	return ""
}

// bracePattern finds the first {a,b} alternation of a glob.
var bracePattern = regexp.MustCompile(`\{([^{}]*)\}`)

// compileRunnerGlob compiles a match glob: the target path syntax, where `*`
// matches within a segment and `**` any number of segments, extended with
// `{a,b}` alternatives.
func compileRunnerGlob(pattern string) ([]*regexp.Regexp, string) {
	expanded := expandBraces(pattern)
	patterns := make([]*regexp.Regexp, 0, len(expanded))
	for _, alternative := range expanded {
		compiled, err := compileTargetGlob(alternative)
		if err != nil {
			return nil, fmt.Sprintf("invalid match pattern %q: %s", pattern,
				strings.TrimPrefix(err.Error(), fmt.Sprintf("invalid path pattern %q: ", alternative)))
		}
		patterns = append(patterns, compiled)
	}
	return patterns, ""
}

// expandBraces expands every {a,b} alternation of a glob, left to right.
func expandBraces(pattern string) []string {
	location := bracePattern.FindStringSubmatchIndex(pattern)
	if location == nil {
		return []string{pattern}
	}
	prefix, suffix := pattern[:location[0]], pattern[location[1]:]
	expanded := make([]string, 0)
	for alternative := range strings.SplitSeq(pattern[location[2]:location[3]], ",") {
		expanded = append(expanded, expandBraces(prefix+alternative+suffix)...)
	}
	return expanded
}

// entryFor returns the first entry whose globs match a repository path, or
// nil.
//
// @implements req.testrunners.8872cbba3ee9 Pick the first entry that matches the file
func (runners *testRunners) entryFor(file string) *testRunnerEntry {
	if runners == nil {
		return nil
	}
	for index := range runners.entries {
		for _, pattern := range runners.entries[index].patterns {
			if pattern.MatchString(file) {
				return &runners.entries[index]
			}
		}
	}
	return nil
}

// titlePaths reports whether the test anchors of a repository path are named
// by their title path: files of a Vitest, Jest, or Playwright entry.
func (runners *testRunners) titlePaths(file string) bool {
	entry := runners.entryFor(file)
	return entry != nil && entry.config.Runner != nodeRunner && !swiftEntry(entry) && !gradleEntry(entry)
}

// scanRoots returns the folders below which the entries' globs lie: the
// literal part of every expanded pattern before its first wildcard segment.
func (runners *testRunners) scanRoots() []string {
	if runners == nil {
		return nil
	}
	roots := make([]string, 0)
	for _, entry := range runners.entries {
		for _, pattern := range entry.config.Match {
			for _, alternative := range expandBraces(pattern) {
				roots = append(roots, literalGlobRoot(alternative))
			}
		}
	}
	slices.Sort(roots)
	return slices.Compact(roots)
}

// literalGlobRoot is the folder of a glob before its first wildcard segment,
// or "." when the glob starts with one.
func literalGlobRoot(pattern string) string {
	literal := make([]string, 0)
	segments := strings.Split(pattern, "/")
	for index, segment := range segments {
		if strings.Contains(segment, "*") || index == len(segments)-1 {
			break
		}
		literal = append(literal, segment)
	}
	return choose(len(literal) == 0, ".", path.Join(literal...))
}

// configuredTestRunners reads the runner registry of a project through its
// files. A project without runners, or with an unreadable configuration, has
// none; commands report configuration problems before they scan.
func configuredTestRunners(repo repoFiles, root string) *testRunners {
	config, err := readConfigFrom(repo, root)
	if err != nil {
		return nil
	}
	runners, _ := parseTestRunners(config.Runners)
	return runners
}

// runnerOutputDirectories are the test output folders below a runner folder
// that are neither scanned for anchors nor part of the input digest.
var runnerOutputDirectories = []string{"test-results", "playwright-report", "blob-report", "coverage"}

// runnerFolderFiles lists the accepted files below a runner folder of the
// project at root, without the files of its test output folders and of nested
// Stele projects.
//
// @implements req.testrunners.fc38ab4709cc
func runnerFolderFiles(repo repoFiles, root, directory string, accept func(string) bool) []string {
	return projectWalk(repo, root, directory, func(file string) bool {
		relative, _ := relativePath(directory, file)
		for segment := range strings.SplitSeq(filepath.ToSlash(filepath.Dir(relative)), "/") {
			if slices.Contains(runnerOutputDirectories, segment) {
				return false
			}
		}
		return accept(file)
	})
}

// planConfiguredTest returns the batch of a test file that a runners entry
// matches, or the test's settled result when the runner cannot run the file.
//
// @implements req.testrunners.8872cbba3ee9 Resolve the runner's command and working directory
func planConfiguredTest(root string, entry *testRunnerEntry, file string) (testBatch, exactResult, bool) {
	defaults := runnerDefaults[entry.config.Runner]
	if !slices.Contains(defaults.extensions, filepath.Ext(file)) {
		return testBatch{}, exactResult{err: fmt.Errorf(
			"%w %q; the %s runner supports %s", errUnsupportedTestExtension, filepath.Ext(file),
			entry.config.Runner, strings.Join(defaults.extensions, ", "))}, false
	}
	command := defaults.command
	if entry.config.Command != nil {
		command = entry.config.Command
	}
	if swiftEntry(entry) {
		return planSwiftTest(root, entry, file, command), exactResult{}, true
	}
	if gradleEntry(entry) {
		return planGradleTest(root, entry, file, command), exactResult{}, true
	}
	markers := defaults.markers
	if entry.config.Markers != nil {
		markers = entry.config.Markers
	}
	absolute := filepath.Join(root, filepath.FromSlash(file))
	directory := root
	switch cwd := choose(entry.config.Cwd == "", defaults.cwd, entry.config.Cwd); cwd {
	case runnerCwdRoot:
	case runnerCwdPackage:
		directory = nearestMarkedDirectory(root, filepath.Dir(absolute), markers)
	default:
		directory = filepath.Join(root, filepath.FromSlash(cwd))
	}
	target, _ := relativePath(directory, absolute)
	batch := testBatch{
		runner:    entry.config.Runner,
		path:      file,
		directory: directory,
		target:    filepath.ToSlash(target),
		prefix:    command,
		env:       entry.config.Env,
		root:      root,
		file:      absolute,
	}
	if entry.config.Batch != "" {
		batch = cwdTestBatch(batch, entry.index)
	}
	return batch, exactResult{}, true
}

// nearestMarkedDirectory returns the nearest directory from a folder up to
// the root that contains one of the markers, or the root.
func nearestMarkedDirectory(root, directory string, markers []string) string {
	current := directory
	for {
		for _, marker := range markers {
			if fileExists(filepath.Join(current, marker)) {
				return current
			}
		}
		parent := filepath.Dir(current)
		if current == root || parent == current {
			return root
		}
		current = parent
	}
}
