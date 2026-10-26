package stele

import (
	"encoding/json"
	"fmt"
	"maps"
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

// languageTags are the annotation tags every analysis requests: the
// behavioral and the UI anchor families.
var languageTags = []string{"captures", "implements", "presents", "verifies"}

// EvidenceLanguageAdapter is one language adapter that analyzed a run.
//
// @implements req.languageadapters.1c9e7e6da7a2 Record the adapters that analyzed a run
type EvidenceLanguageAdapter struct {
	Name           string `json:"name"`
	Version        string `json:"version"`
	Source         string `json:"source"`
	ArtifactSha256 string `json:"artifactSha256"`
	OutputDigest   string `json:"outputDigest,omitempty"`
}

// languageScan is what one analysis of a project's sources yields: the
// behavioral anchors, including those with a malformed step, the UI anchors,
// the adapters that analyzed files, and, in the language server, the files
// that could not be analyzed.
type languageScan struct {
	behavioral []Anchor
	ui         []Anchor
	adapters   []EvidenceLanguageAdapter
	fileErrors []Diagnostic
}

// languageFileCache is repository files that keep each file's analysis by its
// adapter, path, and content, so only changed files are analyzed again. The
// language server's snapshot is one; it also tolerates files that cannot be
// analyzed.
type languageFileCache interface {
	cachedLanguageFiles() map[string]LanguageFileResult
	keepLanguageFiles(results map[string]LanguageFileResult)
}

// languageMemoEntry is an analysis kept for its request, with the digest of
// the other files the adapter read.
type languageMemoEntry struct {
	response LanguageAnalyzeResponse
	inputs   string
}

// languageMemo keeps each analysis for its adapter, request, and file
// contents, so the commands of one process analyze unchanged files once.
var languageMemo sync.Map

// analyzeLanguages sends each enabled adapter one analyze request with all
// of its discovered files and builds the anchors from the validated answers.
//
// @implements req.languageadapters.42c0184a939c
// @implements req.verify.43d1d0d9f883
func analyzeLanguages(repo repoFiles, root string) (languageScan, error) {
	type analysed struct {
		scan languageScan
		err  error
	}
	// Every scope of a composition sees the same sources.
	result := memoized(repo, "analyzeLanguages\x00"+root, func() analysed {
		scan, err := analyzeLanguagesOnce(repo, root)
		return analysed{scan: scan, err: err}
	})
	return result.scan, result.err
}

func analyzeLanguagesOnce(repo repoFiles, root string) (languageScan, error) {
	scan := languageScan{behavioral: []Anchor{}, ui: []Anchor{}, adapters: []EvidenceLanguageAdapter{}}
	set, err := resolveLanguageAdapters(repo, root)
	if err != nil {
		return scan, err
	}
	// A root that cannot be made absolute reaches the adapter empty, which
	// refuses the request; the refusal names the problem.
	absolute, _ := filepath.Abs(root)
	files := discoverAnchorFiles(repo, root, set)
	cache, cached := repo.(languageFileCache)
	var kept map[string]LanguageFileResult
	if cached {
		kept = map[string]LanguageFileResult{}
	}
	for _, adapter := range set.adapters {
		routed := make([]anchorFile, 0)
		for _, file := range files {
			if set.adapterFor(file.path) == adapter {
				routed = append(routed, file)
			}
		}
		if len(routed) == 0 {
			continue
		}
		analysis := languageAnalysis{adapter: adapter, repo: repo, root: root, absolute: absolute}
		if err := scan.analyze(analysis, routed, kept); err != nil {
			return scan, err
		}
	}
	if cached {
		cache.keepLanguageFiles(kept)
	}
	sort.Slice(scan.behavioral, func(i, j int) bool {
		return anchorSortKey(scan.behavioral[i]) < anchorSortKey(scan.behavioral[j])
	})
	sort.Slice(scan.ui, func(i, j int) bool { return anchorSortKey(scan.ui[i]) < anchorSortKey(scan.ui[j]) })
	return scan, nil
}

// analyze runs one adapter over its routed files, through the language
// server's cache when kept is not nil, and adds their anchors.
func (scan *languageScan) analyze(analysis languageAnalysis, routed []anchorFile,
	kept map[string]LanguageFileResult,
) error {
	var results map[string]LanguageFileResult
	var digest string
	var err error
	if kept != nil {
		cache, _ := analysis.repo.(languageFileCache)
		results, err = analysis.cachedRun(routed, cache.cachedLanguageFiles(), kept)
	} else {
		results, digest, err = analysis.run(routed)
	}
	if err != nil {
		return err
	}
	adapter := analysis.adapter
	scan.adapters = append(scan.adapters, EvidenceLanguageAdapter{
		Name: adapter.identity.Name, Version: adapter.identity.Version, Source: adapter.source,
		ArtifactSha256: adapter.artifact, OutputDigest: digest,
	})
	for _, file := range routed {
		if err := scan.add(file, results[repositoryPath(analysis.root, file.path)], adapter, kept != nil); err != nil {
			return err
		}
	}
	return nil
}

// add builds one file's anchors, or reports its file error: as a diagnostic
// in the language server, and as an error everywhere else.
func (scan *languageScan) add(file anchorFile, result LanguageFileResult, adapter *languageAdapter,
	tolerant bool,
) error {
	if result.Error != nil {
		message := fmt.Sprintf("%s could not be analyzed by the language adapter %s (%s): %s", result.Path,
			adapter.identity.Name, result.Error.Code, result.Error.Message)
		if result.Error.Line > 0 {
			message = fmt.Sprintf("%s:%d could not be analyzed by the language adapter %s (%s): %s",
				result.Path, result.Error.Line, adapter.identity.Name, result.Error.Code, result.Error.Message)
		}
		if !tolerant {
			return fmt.Errorf("%s", message)
		}
		scan.fileErrors = append(scan.fileErrors, diagnostic("LANGUAGE_FILE_ERROR", "error", message,
			result.Path, max(result.Error.Line, 1), ""))
		return nil
	}
	scan.behavioral = append(scan.behavioral, languageFileAnchors(file, result, behavioralAnchors)...)
	scan.ui = append(scan.ui, languageFileAnchors(file, result, uiAnchors)...)
	return nil
}

// languageAnalysis runs one adapter over its files.
type languageAnalysis struct {
	adapter  *languageAdapter
	repo     repoFiles
	root     string
	absolute string
}

// request builds the analyze request of files, with each file's content
// when withContent is set, and the number of lines of every file.
func (analysis languageAnalysis) request(files []anchorFile, withContent bool) (LanguageAnalyzeRequest,
	map[string]int, map[string]string, error,
) {
	request := LanguageAnalyzeRequest{
		ProtocolVersion: languageProtocolVersion, Operation: "analyze", Root: analysis.absolute,
		Tags: languageTags, Files: make([]LanguageRequestFile, 0, len(files)),
	}
	lines := map[string]int{}
	digests := map[string]string{}
	for _, file := range files {
		relative := repositoryPath(analysis.root, file.path)
		content, err := analysis.repo.readFile(file.path)
		if err != nil {
			return request, nil, nil, err
		}
		entry := LanguageRequestFile{Path: relative}
		if withContent {
			text := string(content)
			entry.Content = &text
		}
		request.Files = append(request.Files, entry)
		lines[relative] = languageLineCount(string(content))
		digests[relative] = sha256Hex(content)
	}
	return request, lines, digests, nil
}

// run analyzes files as they are on disk, or reuses the analysis of the same
// request, file contents, and other inputs, and returns every file's result
// and the output digest.
func (analysis languageAnalysis) run(files []anchorFile) (map[string]LanguageFileResult, string, error) {
	response, err := analysis.response(files)
	if err != nil {
		return nil, "", err
	}
	return languageResults(response), languageOutputDigest(response), nil
}

// response is the validated analysis of files as they are on disk, reused
// for the same request, file contents, and other inputs within one process.
func (analysis languageAnalysis) response(files []anchorFile) (LanguageAnalyzeResponse, error) {
	request, lines, digests, err := analysis.request(files, false)
	if err != nil {
		return LanguageAnalyzeResponse{}, err
	}
	identity, _ := json.Marshal([]any{analysis.adapter.identity, analysis.adapter.artifact, request, digests})
	key := sha256Hex(identity)
	if value, found := languageMemo.Load(key); found {
		entry, _ := value.(languageMemoEntry)
		if analysis.inputsDigest(entry.response.Inputs) == entry.inputs {
			return entry.response, nil
		}
	}
	response, err := analysis.exchange(request, lines)
	if err != nil {
		return LanguageAnalyzeResponse{}, err
	}
	languageMemo.Store(key, languageMemoEntry{response: response, inputs: analysis.inputsDigest(response.Inputs)})
	return response, nil
}

// cachedRun analyzes only the files whose adapter, path, and content have no
// kept analysis, with their content, and adds every file's result to kept.
//
// @implements req.languageadapters.a3641fb10d0a
func (analysis languageAnalysis) cachedRun(files []anchorFile, cache, kept map[string]LanguageFileResult) (
	map[string]LanguageFileResult, error,
) {
	request, lines, digests, err := analysis.request(files, true)
	if err != nil {
		return nil, err
	}
	results := map[string]LanguageFileResult{}
	keys := map[string]string{}
	missing := request
	missing.Files = nil
	for _, file := range request.Files {
		keys[file.Path] = strings.Join([]string{
			analysis.adapter.identity.Name, analysis.adapter.identity.Version, analysis.adapter.artifact,
			file.Path, digests[file.Path],
		}, "\x00")
		if result, found := cache[keys[file.Path]]; found {
			results[file.Path] = result
			continue
		}
		missing.Files = append(missing.Files, file)
	}
	if len(missing.Files) > 0 {
		response, err := analysis.exchange(missing, lines)
		if err != nil {
			return nil, err
		}
		maps.Copy(results, languageResults(response))
	}
	for path, result := range results {
		kept[keys[path]] = result
	}
	return results, nil
}

// exchange runs the adapter once and validates its answer strictly.
func (analysis languageAnalysis) exchange(request LanguageAnalyzeRequest, lines map[string]int) (
	LanguageAnalyzeResponse, error,
) {
	adapter := analysis.adapter
	command, err := adapter.start()
	if err != nil {
		return LanguageAnalyzeResponse{}, err
	}
	input, _ := json.Marshal(request)
	exchange, err := execLanguageAdapter(analysis.root, command, input, 0)
	if err != nil {
		return LanguageAnalyzeResponse{}, adapter.failure(fmt.Sprintf("it could not be started: %s", err))
	}
	if problem := exchangeProblem(exchange, 0, 0); problem != "" {
		return LanguageAnalyzeResponse{}, adapter.failure(problem)
	}
	languages := map[string]bool{}
	for _, language := range adapter.languages {
		languages[language.ID] = true
	}
	response, problems := decodeLanguageAnalyze(exchange.stdout, languageAnalyzeContext{
		request: request, adapter: &adapter.identity, languages: languages, lines: lines,
	})
	if len(problems) > 0 {
		return response, fmt.Errorf("the language adapter %s %s answered with an invalid analysis: %s",
			adapter.identity.Name, adapter.identity.Version, strings.Join(problems, "; "))
	}
	return response, nil
}

// inputsDigest fingerprints the other files an adapter read.
func (analysis languageAnalysis) inputsDigest(inputs []string) string {
	content := make([]byte, 0)
	for _, input := range inputs {
		file, _ := analysis.repo.readFile(filepath.Join(analysis.root, filepath.FromSlash(input)))
		content = append(append(append(content, input...), 0), file...)
	}
	return sha256Hex(content)
}

// languageResults indexes a response's files by path.
func languageResults(response LanguageAnalyzeResponse) map[string]LanguageFileResult {
	results := make(map[string]LanguageFileResult, len(response.Files))
	for _, file := range response.Files {
		results[file.Path] = file
	}
	return results
}

// languageFileAnchors reads one anchor family from a file's annotations. An
// annotation's tag and text are parsed with the family's grammar, as for
// every language, and bind to the declaration or test the adapter reports.
// A code file that discovery reached only below tests/ contributes nothing.
//
// @implements req.tsanchors.c02ad141ee6a Read annotations only where the adapter reports comments
// @implements req.gosupport.4c353f2b171a Bind Go anchors to the declarations the Go adapter reports
// @implements req.tsanchors.e042dc66c215 Bind code anchors to the declarations the TypeScript adapter reports
// @implements req.tsanchors.094a037d2a72 Bind after the comment lines the adapter skips
// @implements req.tsanchors.7068c98dcb76 Keep each stacked anchor's own step and description
// @implements req.gosupport.01fd44bf3077 Keep each stacked Go anchor's own step and description
func languageFileAnchors(file anchorFile, result LanguageFileResult, grammar anchorGrammar) []Anchor {
	if result.Role == "code" && !file.codeAllowed {
		return nil
	}
	anchors := make([]Anchor, 0)
	for _, annotation := range result.Annotations {
		for _, match := range grammar.find("@" + annotation.Tag + " " + annotation.Text) {
			anchor := match.anchor
			anchor.offset = annotation.Column + match.offset
			anchor.Kind, anchor.Path, anchor.Line = result.Role, result.Path, annotation.Line
			anchor.Selector, anchor.DeclarationLine = languageBinding(file, result, annotation.Binding)
			anchors = append(anchors, anchor)
		}
	}
	return anchors
}

// languageBinding returns the selector and line of what an annotation binds
// to: a declaration's name, or a test's selector as its runner selects it.
func languageBinding(file anchorFile, result LanguageFileResult, binding *LanguageBinding) (*string, *int) {
	switch {
	case binding == nil:
		return nil, nil
	case binding.Declaration != nil:
		declaration := result.Declarations[*binding.Declaration]
		return &declaration.Name, &declaration.Line
	}
	test := result.Tests[*binding.Test]
	selector, ok := testSelectorFor(file, test)
	if !ok {
		return nil, nil
	}
	return &selector, &test.Line
}

// testSelectorFor composes a test's selector for the runner of its file: the
// title path joined by spaces for Vitest, Jest, and Playwright, and the
// test's own title otherwise. A step, a suite outside those runners, and a
// template, unknown, or empty title have none.
//
// @implements req.languageadapters.42c0184a939c Compose test selectors per runner
// @implements req.testrunners.b2de2f9c99c0 Name anchored calls by their title path
// @implements req.tsanchors.3529ec7b6931 Select a test by its own title
// @implements req.tsanchors.a6b9da5ec3cb Use exact titles only
// @implements req.tsanchors.924ab6b0992f Read wrapped titles as the adapter reports them
// @implements req.linkindex.860a4d91b9fe Leave templated and unknown titles unresolved
func testSelectorFor(file anchorFile, test LanguageTest) (string, bool) {
	titles := test.TitlePath[len(test.TitlePath)-1:]
	if file.titlePaths || file.swift || file.gradle {
		titles = test.TitlePath
	}
	if test.Kind == "step" || (test.Kind == "suite" && (!file.titlePaths || file.swift)) {
		return "", false
	}
	parts := make([]string, 0, len(titles))
	for _, title := range titles {
		if title.Title == nil || title.Template || *title.Title == "" {
			return "", false
		}
		parts = append(parts, *title.Title)
	}
	if file.swift {
		return swiftSelector(file.swiftTarget, parts)
	}
	if file.gradle {
		return gradleSelector(file.gradleProject, parts)
	}
	return strings.Join(parts, " "), true
}
