package stele

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"maps"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

// inputRecipe tags every input set digest, so no digest recorded before
// scoped inputs can ever match one computed now.
const inputRecipe = "stele-inputs/1"

// Input set scopes: an execution's own reachable files, or the whole
// repository input set when the import graph cannot bound it.
const (
	inputScopeScoped     = "scoped"
	inputScopeRepository = "repository"
)

// Widening reason codes.
const (
	wideningUnresolved = "unresolved-dependency"
	wideningUnanalyzed = "unanalyzed-file"
	wideningEndToEnd   = "undeclared-e2e"
)

// absentFile is the recorded digest of a member file that does not exist.
const absentFile = "absent"

// InputSet is the set of files and language adapters one or more executions
// depend on, with the SHA-256 of every file's content, bound to one digest.
type InputSet struct {
	Digest   string            `json:"digest"`
	Scope    string            `json:"scope"`
	Files    map[string]string `json:"files"`
	Adapters []InputAdapter    `json:"adapters"`
}

// InputAdapter is the identity of a language adapter in an input set.
type InputAdapter struct {
	Name           string `json:"name"`
	Version        string `json:"version"`
	ArtifactSha256 string `json:"artifactSha256"`
}

// InputWidening is one reason an execution uses the repository input set.
type InputWidening struct {
	Code      string `json:"code"`
	Path      string `json:"path,omitempty"`
	Line      int    `json:"line,omitempty"`
	Specifier string `json:"specifier,omitempty"`
}

// executionInputs is what an execution's input set is computed from: its test
// file, its seed files, and whether it reaches the product through its entry
// point.
type executionInputs struct {
	test     string
	seeds    []string
	endToEnd bool
}

func (inputs executionInputs) key() string {
	return strings.Join(append([]string{inputs.test, choose(inputs.endToEnd, "e2e", "")}, inputs.seeds...), "\x00")
}

// inputsOf reads an execution's recorded input definition.
func inputsOf(execution TestExecution) executionInputs {
	return executionInputs{test: execution.Path, seeds: execution.Seeds, endToEnd: execution.EndToEnd}
}

// computedInputs is an execution's input set as computed now, with the
// reasons it was widened.
type computedInputs struct {
	set     InputSet
	widened []InputWidening
}

// inputNode is one analyzed file of the dependency graph.
type inputNode struct {
	result  LanguageFileResult
	adapter *languageAdapter
}

// inputContext computes input sets over one view of the repository files. It
// analyzes every file once, reads every file once, and computes every input
// set once, whatever the number of executions.
type inputContext struct {
	repo     repoFiles
	root     string
	set      languageSet
	declared declaredInputs
	runners  *testRunners
	nodes    map[string]inputNode
	// reported are the files each adapter read to produce its analyses.
	reported   map[*languageAdapter][]string
	digests    map[string]string
	listings   map[string][2][]string
	manifests  map[string]packageManifest
	module     *goModule
	everything []string
	repository *InputSet
	reviewed   string
	computed   map[string]computedInputs
}

// newInputContext resolves the project's language adapters, declared
// inputs, and test runners over repository files.
//
// @implements req.execution.78443a75f55a
func newInputContext(repo repoFiles, root string) (*inputContext, error) {
	set, err := resolveLanguageAdapters(repo, root)
	if err != nil {
		return nil, err
	}
	config, _ := readConfigFrom(repo, root)
	declared, err := parseInputsConfig(config.Inputs)
	if err != nil {
		return nil, err
	}
	return &inputContext{
		repo: repo, root: root, set: set, declared: declared, runners: configuredTestRunners(repo, root),
		nodes: map[string]inputNode{}, reported: map[*languageAdapter][]string{}, digests: map[string]string{},
		listings: map[string][2][]string{}, manifests: map[string]packageManifest{},
		computed: map[string]computedInputs{},
	}, nil
}

func (inputs *inputContext) absolute(relative string) string {
	return filepath.Join(inputs.root, filepath.FromSlash(relative))
}

// digest returns the SHA-256 of a repository file's content, read once.
func (inputs *inputContext) digest(relative string) string {
	if digest, known := inputs.digests[relative]; known {
		return digest
	}
	digest := absentFile
	if content, err := inputs.repo.readFile(inputs.absolute(relative)); err == nil {
		digest = sha256Hex(content)
	}
	inputs.digests[relative] = digest
	return digest
}

// listing returns a directory's file and subdirectory names, read once.
func (inputs *inputContext) listing(relative string) ([]string, []string) {
	if listing, known := inputs.listings[relative]; known {
		return listing[0], listing[1]
	}
	files, directories := inputs.repo.children(inputs.absolute(relative))
	slices.Sort(files)
	slices.Sort(directories)
	inputs.listings[relative] = [2][]string{files, directories}
	return files, directories
}

// isDirectory reports whether a repository path is a directory.
func (inputs *inputContext) isDirectory(relative string) bool {
	if relative == "." {
		return true
	}
	files, directories := inputs.listing(parentDirectory(relative))
	return !slices.Contains(files, path.Base(relative)) && slices.Contains(directories, path.Base(relative))
}

func parentDirectory(relative string) string {
	return path.Dir(relative)
}

// analyze sends the files of the graph that are not analyzed yet to their
// adapters, one request per adapter, in the discovery order of the files.
func (inputs *inputContext) analyze(files []string) error {
	absolute, _ := filepath.Abs(inputs.root)
	for _, adapter := range inputs.set.adapters {
		routed := make([]anchorFile, 0)
		for _, file := range files {
			_, analyzed := inputs.nodes[file]
			if !analyzed && inputs.set.adapterFor(file) == adapter && inputs.digest(file) != absentFile {
				routed = append(routed, anchorFile{path: inputs.absolute(file)})
				inputs.nodes[file] = inputNode{adapter: adapter}
			}
		}
		if len(routed) == 0 {
			continue
		}
		analysis := languageAnalysis{adapter: adapter, repo: inputs.repo, root: inputs.root, absolute: absolute}
		response, err := analysis.response(routed)
		if err != nil {
			return err
		}
		for _, result := range response.Files {
			inputs.nodes[result.Path] = inputNode{result: result, adapter: adapter}
		}
		inputs.reported[adapter] = append(inputs.reported[adapter], response.Inputs...)
	}
	return nil
}

// prepare analyzes, round by round, every file the seeds of all executions
// reach, starting with the files anchor discovery finds, so an analysis the
// command already ran is reused and every file is analyzed once.
func (inputs *inputContext) prepare(definitions []executionInputs) error {
	discovered := make([]string, 0)
	for _, file := range discoverAnchorFiles(inputs.repo, inputs.root, inputs.set) {
		discovered = append(discovered, repositoryPath(inputs.root, file.path))
	}
	if err := inputs.analyze(discovered); err != nil {
		return err
	}
	frontier := make([]string, 0)
	for _, definition := range definitions {
		frontier = append(frontier, definition.test)
		frontier = append(frontier, definition.seeds...)
	}
	visited := map[string]bool{}
	for len(frontier) > 0 {
		frontier = inputs.unvisited(frontier, visited)
		if err := inputs.analyze(frontier); err != nil {
			return err
		}
		next := make([]string, 0)
		for _, file := range frontier {
			next = append(next, inputs.dependencies(file)...)
		}
		frontier = next
	}
	return nil
}

// unvisited expands paths into member files and keeps those not yet
// visited, marking them.
func (inputs *inputContext) unvisited(paths []string, visited map[string]bool) []string {
	result := make([]string, 0)
	for _, candidate := range paths {
		for _, file := range inputs.expand(candidate) {
			if !visited[file] {
				visited[file] = true
				result = append(result, file)
			}
		}
	}
	slices.Sort(result)
	return result
}

// dependencies returns the resolved repository paths a file depends on.
func (inputs *inputContext) dependencies(file string) []string {
	node := inputs.nodes[file]
	resolved := make([]string, 0, len(node.result.Dependencies))
	for _, dependency := range node.result.Dependencies {
		if dependency.Resolved != nil {
			resolved = append(resolved, *dependency.Resolved)
		}
	}
	return resolved
}

// expand turns a resolved path into member files: a Go file brings its
// package; a Go package directory its files and the subdirectories that are
// not packages themselves; any other directory its whole tree; and a file,
// or a path that does not exist, itself.
func (inputs *inputContext) expand(relative string) []string {
	relative = path.Clean(relative)
	switch {
	case inputs.isDirectory(relative) && inputs.goPackage(relative):
		return inputs.packageFiles(relative)
	case inputs.isDirectory(relative):
		return inputs.tree(relative)
	case strings.HasSuffix(relative, ".go") && inputs.digest(relative) != absentFile:
		return inputs.packageFiles(parentDirectory(relative))
	default:
		return []string{relative}
	}
}

// goPackage reports whether a directory holds Go files.
func (inputs *inputContext) goPackage(relative string) bool {
	files, _ := inputs.listing(relative)
	return slices.ContainsFunc(files, func(name string) bool { return strings.HasSuffix(name, ".go") })
}

// packageFiles lists a Go package's files and those of its subdirectories
// that the go tool never treats as packages of their own or that hold no Go
// files, such as testdata and embedded assets.
func (inputs *inputContext) packageFiles(relative string) []string {
	files, directories := inputs.listing(relative)
	result := make([]string, 0, len(files))
	for _, name := range files {
		result = append(result, path.Join(relative, name))
	}
	for _, name := range directories {
		child := path.Join(relative, name)
		switch {
		case ignoredScanDirectory(name), gradleOutputFolder(name, files), inputs.nestedProject(child):
		case name == "testdata" || strings.HasPrefix(name, "_") || strings.HasPrefix(name, "."):
			result = append(result, inputs.tree(child)...)
		case !inputs.goPackage(child):
			result = append(result, inputs.packageFiles(child)...)
		}
	}
	return result
}

// tree lists every file below a directory, without ignored folders and
// nested Stele projects.
func (inputs *inputContext) tree(relative string) []string {
	return inputs.listTree(relative, true)
}

// listTree lists every file below a directory, without ignored folders, and
// without nested Stele projects when skipNested is set.
func (inputs *inputContext) listTree(relative string, skipNested bool) []string {
	files, directories := inputs.listing(relative)
	result := make([]string, 0, len(files))
	for _, name := range files {
		result = append(result, path.Join(relative, name))
	}
	for _, name := range directories {
		child := path.Join(relative, name)
		if !ignoredScanDirectory(name) && !gradleOutputFolder(name, files) &&
			(!skipNested || !inputs.nestedProject(child)) {
			result = append(result, inputs.listTree(child, skipNested)...)
		}
	}
	return result
}

// nestedProject reports whether a folder below the root directly holds its
// own stele.config.json.
//
// @implements req.verificationscope.aea4dec07fe8 Skip nested Stele projects in input sets
func (inputs *inputContext) nestedProject(relative string) bool {
	files, _ := inputs.listing(relative)
	return slices.Contains(files, projectConfigFile)
}

// inputsFor returns an execution's input set, computed once per definition:
// its scoped set, or the repository set when the graph cannot bound it.
//
// @implements req.execution.78443a75f55a
// @implements req.execution.d85821ab7d86
func (inputs *inputContext) inputsFor(definition executionInputs) computedInputs {
	key := definition.key()
	if computed, known := inputs.computed[key]; known {
		return computed
	}
	members, widened := inputs.reach(append([]string{definition.test}, definition.seeds...))
	declared := inputs.declared.matching(definition.test)
	if definition.endToEnd && len(declared) == 0 {
		widened = append(widened, InputWidening{Code: wideningEndToEnd, Path: definition.test})
	}
	var computed computedInputs
	if len(widened) > 0 {
		computed = computedInputs{set: inputs.repositorySet(), widened: widened}
	} else {
		computed = computedInputs{set: inputs.scopedSet(definition.test, members, declared)}
	}
	inputs.computed[key] = computed
	return computed
}

// reach returns every member file the seeds reach, and each dependency the
// graph cannot follow. Cycles end where a file was already reached.
func (inputs *inputContext) reach(seeds []string) (map[string]bool, []InputWidening) {
	members := map[string]bool{}
	widened := make([]InputWidening, 0)
	frontier := inputs.unvisited(seeds, members)
	for len(frontier) > 0 {
		next := make([]string, 0)
		for _, file := range frontier {
			widened = append(widened, inputs.unbounded(file)...)
			next = append(next, inputs.dependencies(file)...)
		}
		frontier = inputs.unvisited(next, members)
	}
	slices.SortFunc(widened, compareWidening)
	return members, slices.CompactFunc(widened, func(a, b InputWidening) bool { return a == b })
}

func compareWidening(a, b InputWidening) int {
	return cmp.Or(strings.Compare(a.Path, b.Path), cmp.Compare(a.Line, b.Line), strings.Compare(a.Code, b.Code),
		strings.Compare(a.Specifier, b.Specifier))
}

// unbounded lists why a member file's dependencies cannot be bounded: it
// could not be analyzed, or a dependency resolves to nothing and is not
// external.
func (inputs *inputContext) unbounded(file string) []InputWidening {
	node, analyzed := inputs.nodes[file]
	if !analyzed {
		return nil
	}
	if node.result.Error != nil {
		return []InputWidening{{Code: wideningUnanalyzed, Path: file}}
	}
	widened := make([]InputWidening, 0)
	for _, dependency := range node.result.Dependencies {
		if dependency.Resolved == nil && !inputs.external(file, node.result.Language, dependency.Specifier) {
			widened = append(widened, InputWidening{
				Code: wideningUnresolved, Path: file, Line: dependency.Line, Specifier: dependency.Specifier,
			})
		}
	}
	return widened
}

// scopedSet collects an execution's scoped input set: its reached members,
// the configuration that affects its run, its declared files, and the
// adapters that analyzed its members.
func (inputs *inputContext) scopedSet(test string, members map[string]bool,
	declared []declaredInputsEntry,
) InputSet {
	files := maps.Clone(members)
	adapters := map[*languageAdapter]bool{}
	for member := range members {
		if node, analyzed := inputs.nodes[member]; analyzed {
			adapters[node.adapter] = true
		}
	}
	for _, file := range inputs.configurationFiles(test, members, adapters) {
		files[file] = true
	}
	for _, entry := range declared {
		for _, file := range inputs.allFiles() {
			if matchesAny(entry.files, file) {
				files[file] = true
			}
		}
	}
	return inputs.sealed(inputScopeScoped, slices.Sorted(maps.Keys(files)), slices.Collect(maps.Keys(adapters)))
}

// sealed builds an input set with the digest of every file and its own
// digest.
func (inputs *inputContext) sealed(scope string, files []string, adapters []*languageAdapter) InputSet {
	set := InputSet{Scope: scope, Files: make(map[string]string, len(files)), Adapters: []InputAdapter{}}
	for _, file := range files {
		set.Files[file] = inputs.digest(file)
	}
	for _, adapter := range adapters {
		set.Adapters = append(set.Adapters, InputAdapter{
			Name: adapter.identity.Name, Version: adapter.identity.Version, ArtifactSha256: adapter.artifact,
		})
	}
	slices.SortFunc(set.Adapters, func(a, b InputAdapter) int { return strings.Compare(a.Name, b.Name) })
	set.Digest = inputSetDigest(set)
	return set
}

// inputSetDigest is the digest of a set's canonical encoding: the recipe, the
// scope, every file with its content digest, and every adapter identity, in
// byte order.
//
// @implements req.execution.7e4755bd8f60
func inputSetDigest(set InputSet) string {
	files := make([][2]string, 0, len(set.Files))
	for _, file := range slices.Sorted(maps.Keys(set.Files)) {
		files = append(files, [2]string{file, set.Files[file]})
	}
	adapters := make([][3]string, 0, len(set.Adapters))
	for _, adapter := range set.Adapters {
		adapters = append(adapters, [3]string{adapter.Name, adapter.Version, adapter.ArtifactSha256})
	}
	encoded, _ := json.Marshal(struct {
		Recipe   string      `json:"recipe"`
		Scope    string      `json:"scope"`
		Files    [][2]string `json:"files"`
		Adapters [][3]string `json:"adapters"`
	}{inputRecipe, set.Scope, files, adapters})
	sum := sha256.Sum256(encoded)
	return "sha256:" + hex.EncodeToString(sum[:])
}

// repositorySet is the repository input set, computed once.
func (inputs *inputContext) repositorySet() InputSet {
	if inputs.repository != nil {
		return *inputs.repository
	}
	files := make([]string, 0)
	for _, file := range inputFiles(inputs.repo, inputs.root, inputs.set) {
		files = append(files, repositoryPath(inputs.root, file))
	}
	used := make([]*languageAdapter, 0)
	for _, adapter := range inputs.set.adapters {
		if slices.ContainsFunc(files, func(file string) bool { return inputs.set.adapterFor(file) == adapter }) {
			used = append(used, adapter)
		}
	}
	set := inputs.sealed(inputScopeRepository, files, used)
	inputs.repository = &set
	return set
}

// reviewedDigest is the digest of what a human reviews besides the
// repository input set: the specifications, plans, and other artifacts
// below openspec/, so any reviewed input change makes a review decision
// stale. Advisories are left out: they are bound to this digest.
//
// @implements req.advisoryreview.7c019f15b49a
func (inputs *inputContext) reviewedDigest() string {
	if inputs.reviewed != "" {
		return inputs.reviewed
	}
	inputs.reviewed = inputs.sealReviewed()
	return inputs.reviewed
}

func (inputs *inputContext) sealReviewed() string {
	repository := inputs.repositorySet()
	files := slices.Sorted(maps.Keys(repository.Files))
	for _, file := range inputs.listTree("openspec", false) {
		if digestSource(inputs.set)(file) && !isCoordinationPath(file) {
			files = append(files, file)
		}
	}
	adapters := make([]*languageAdapter, 0, len(repository.Adapters))
	for _, adapter := range inputs.set.adapters {
		if slices.ContainsFunc(repository.Adapters, func(used InputAdapter) bool {
			return used.Name == adapter.identity.Name
		}) {
			adapters = append(adapters, adapter)
		}
	}
	return inputs.sealed("reviewed", files, adapters).Digest
}

// allFiles lists every repository file without ignored folders, once. It
// keeps the files of nested Stele projects: the declared inputs it serves
// name files explicitly, such as a fixture project that tests read.
//
// @implements req.verificationscope.aea4dec07fe8 Keep the nested files that inputs entries name
func (inputs *inputContext) allFiles() []string {
	if inputs.everything == nil {
		inputs.everything = inputs.listTree(".", false)
		slices.Sort(inputs.everything)
	}
	return inputs.everything
}

// Configuration files that affect a run, by the directory they are found in.
var (
	packageConfigurationFiles = []string{
		"package.json", "package-lock.json", "npm-shrinkwrap.json", "pnpm-lock.yaml", "pnpm-workspace.yaml",
		"yarn.lock", "bun.lock", "bun.lockb",
	}
	goConfigurationFiles = []string{"go.mod", "go.sum", "go.work", "go.work.sum"}
	// runnerConfigurationFiles are, per runner, the files it reads from its
	// working directory and the root, besides .env files.
	runnerConfigurationFiles = map[string][]string{
		vitestRunner: append(append(configFileNames("vitest"), configFileNames("vitest.workspace")...),
			configFileNames("vite")...),
		jestRunner: append(append(configFileNames("jest"), configFileNames("babel")...),
			"jest.config.json", ".babelrc", ".babelrc.json"),
		playwrightRunner: configFileNames("playwright"),
	}
	scriptExtensions = []string{".cjs", ".cts", ".js", ".jsx", ".mjs", ".mts", ".ts", ".tsx"}
)

// configurationFiles lists the configuration that affects a run: Stele's
// configuration, package manifests and lockfiles and TypeScript or Go
// configuration from each member's directory up to the root, the test
// runner's configuration and command files, and what the adapters read.
func (inputs *inputContext) configurationFiles(test string, members map[string]bool,
	adapters map[*languageAdapter]bool,
) []string {
	result := []string{"stele.config.json"}
	directories := map[string]bool{}
	scripts, goFiles, swiftFiles := false, false, false
	for member := range members {
		scripts = scripts || slices.Contains(scriptExtensions, path.Ext(member))
		goFiles = goFiles || path.Ext(member) == ".go"
		swiftFiles = swiftFiles || isSwiftFile(member)
		for directory := parentDirectory(member); !directories[directory]; directory = parentDirectory(directory) {
			directories[directory] = true
		}
	}
	for directory := range directories {
		result = append(result, inputs.directoryConfiguration(directory, scripts, goFiles, swiftFiles)...)
	}
	if goFiles {
		result = append(result, "vendor/modules.txt")
	}
	result = append(result, inputs.runnerFiles(test)...)
	for adapter := range adapters {
		result = append(result, inputs.reported[adapter]...)
	}
	existing := make([]string, 0, len(result))
	for _, file := range result {
		if inputs.digest(path.Clean(file)) != absentFile {
			existing = append(existing, path.Clean(file))
		}
	}
	return existing
}

// directoryConfiguration lists the configuration files of one directory
// that a run reads, given which kinds of files its members are.
func (inputs *inputContext) directoryConfiguration(directory string, scripts, goFiles, swiftFiles bool) []string {
	names, folders := inputs.listing(directory)
	result := make([]string, 0)
	if swiftFiles {
		result = append(result, swiftConfigurationFiles(directory, names, folders)...)
	}
	for _, name := range names {
		if slices.Contains(packageConfigurationFiles, name) ||
			(goFiles && slices.Contains(goConfigurationFiles, name)) || (scripts && typeScriptConfiguration(name)) {
			result = append(result, path.Join(directory, name))
		}
	}
	return result
}

func typeScriptConfiguration(name string) bool {
	return (strings.HasPrefix(name, "tsconfig") || strings.HasPrefix(name, "jsconfig")) &&
		strings.HasSuffix(name, ".json")
}

// runnerFiles lists the configuration files of the runner that runs a test,
// in the root and its working directory, the .env files there, and the
// files its configured command names; configurationFiles keeps those that
// exist.
func (inputs *inputContext) runnerFiles(test string) []string {
	directories := []string{"."}
	names := []string{}
	result := make([]string, 0)
	if entry := inputs.runners.entryFor(test); entry != nil {
		names = runnerConfigurationFiles[entry.config.Runner]
		if batch, _, planned := planConfiguredTest(inputs.root, entry, test); planned {
			directories = append(directories, repositoryPath(inputs.root, batch.directory))
		}
		for _, element := range entry.config.Command {
			cleaned := path.Clean(filepath.ToSlash(element))
			if !path.IsAbs(cleaned) && !strings.HasPrefix(cleaned, "..") {
				result = append(result, cleaned)
			}
		}
	}
	for _, directory := range slices.Compact(slices.Sorted(slices.Values(directories))) {
		files, _ := inputs.listing(directory)
		for _, name := range files {
			if slices.Contains(names, name) || name == ".env" || strings.HasPrefix(name, ".env.") {
				result = append(result, path.Join(directory, name))
			}
		}
	}
	return result
}
