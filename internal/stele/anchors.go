package stele

import (
	"fmt"
	"maps"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// anchorIdentitySource is a behavioral identity and its optional evidence
// suffix, such as ".ios.e2e.2".
const anchorIdentitySource = `((?:req|scn)\.[a-z0-9]+\.[a-f0-9]{12})` +
	`((?:\.(?:[a-z][a-z0-9-]*\.)?(?:unit|integration|e2e)(?:\.[0-9]+)?\b)?)`

// anchorPattern finds the identity of a behavioral anchor in a line, for the
// editor's spans; scanning uses parseBehavioralAnchors.
var anchorPattern = regexp.MustCompile(`@(implements|verifies)\s+` + anchorIdentitySource)

var anchorScanRoots = []string{
	"bin", "cmd", "internal", "pkg", "src", "public", "tools", "scripts", "tests", "Sources", "Tests",
}

// testOnlyRoots are the conventional folders whose code files carry no
// anchors unless a runner's folder names them.
var testOnlyRoots = []string{"tests", "Tests"}

// anchorFile is one discovered source file: whether a code file there may
// carry anchors, which is not the case below tests/ unless a runner's folder
// names it, and whether its test anchors are named by their title path, for
// the test files of a Vitest, Jest, or Playwright runner.
type anchorFile struct {
	path        string
	codeAllowed bool
	titlePaths  bool
	// swift is set for a file of a swift or xcodebuild entry, whose tests are
	// named by swiftTarget and their title path.
	swift       bool
	swiftTarget string
	// gradle is set for a file of a gradle entry, whose tests are named by
	// gradleProject and their class and method; the project is "" for a file
	// without a task.
	gradle        bool
	gradleProject string
}

// ScanAnchors finds explicit Stele annotations through the project's
// language adapters and binds them to the declarations and tests the
// adapters report. Files no adapter handles are ignored; nothing is inferred
// from code. An anchor with a malformed implementation step resolves nothing
// and is left out.
func ScanAnchors(root string) ([]Anchor, error) {
	anchors, err := scanAnchors(diskFiles{}, root)
	return resolvableAnchors(anchors), err
}

// scanAnchors finds the behavioral anchors of the repository files that repo
// gives, including those with a malformed implementation step.
func scanAnchors(repo repoFiles, root string) ([]Anchor, error) {
	scan, err := analyzeLanguages(repo, root)
	return scan.behavioral, err
}

// discoverAnchorFiles lists the files that the enabled language adapters
// handle in the conventional folders, the target and runner folders, and the
// project root, sorted by path.
func discoverAnchorFiles(repo repoFiles, root string, set languageSet) []anchorFile {
	found := map[string]bool{}
	add := func(path string, codeAllowed bool) {
		found[path] = found[path] || codeAllowed
	}
	for _, directory := range presentFolders(repo, root, anchorScanRoots) {
		for _, file := range projectWalk(repo, root, filepath.Join(root, directory), set.handles) {
			add(file, !slices.Contains(testOnlyRoots, directory))
		}
	}
	for _, file := range xcodeAnchorFiles(repo, root, set) {
		add(file, true)
	}
	for _, directory := range configuredTargetRoots(repo, root) {
		for _, file := range projectWalk(repo, root, filepath.Join(root, directory), set.handles) {
			relative, _ := relativePath(root, file)
			slashed := filepath.ToSlash(relative)
			add(file, !strings.HasPrefix(slashed, "tests/") && !strings.HasPrefix(slashed, "Tests/"))
		}
	}
	runners := configuredTestRunners(repo, root)
	for _, directory := range runners.scanRoots() {
		for _, file := range runnerFolderFiles(repo, root, filepath.Join(root, directory), set.handles) {
			add(file, true)
		}
	}
	names, _ := repo.children(root)
	for _, name := range names {
		if strings.HasSuffix(name, ".go") || slices.Contains([]string{"server.ts", "server.tsx", "server.mts"}, name) {
			if file := filepath.Join(root, name); set.handles(file) {
				add(file, true)
			}
		}
	}
	return anchorFilesOf(repo, root, runners, found)
}

// anchorFilesOf describes the discovered files, sorted by path: whether a
// code anchor may bind in each, and how its runner names its tests.
func anchorFilesOf(repo repoFiles, root string, runners *testRunners, found map[string]bool) []anchorFile {
	files := make([]anchorFile, 0, len(found))
	for _, path := range slices.Sorted(maps.Keys(found)) {
		relative, _ := relativePath(root, path)
		titlePaths := !strings.EqualFold(filepath.Ext(path), ".go") && runners.titlePaths(filepath.ToSlash(relative))
		file := anchorFile{path: path, codeAllowed: found[path], titlePaths: titlePaths}
		if entry := runners.entryFor(filepath.ToSlash(relative)); swiftEntry(entry) {
			file.swift, file.swiftTarget = true, swiftTestTarget(repo, root, entry, filepath.ToSlash(relative))
		}
		if entry := runners.entryFor(filepath.ToSlash(relative)); gradleEntry(entry) {
			test := gradleTestOf(repo, root, entry, filepath.ToSlash(relative))
			file.gradle, file.gradleProject = true, choose(test.task == "", "", test.project)
		}
		files = append(files, file)
	}
	return files
}

// anchorGrammar is one family of anchors: how it finds its anchors, without
// their locations, in comment text.
type anchorGrammar struct {
	find func(text string) []anchorMatch
}

// anchorMatch is one anchor found in comment text, at the byte offset where
// its annotation starts.
type anchorMatch struct {
	offset int
	anchor Anchor
}

// regexpGrammar is a family whose anchors a pattern finds and build turns
// into anchors.
func regexpGrammar(pattern *regexp.Regexp, build func(match []string) Anchor) anchorGrammar {
	return anchorGrammar{find: func(text string) []anchorMatch {
		matches := make([]anchorMatch, 0)
		for _, match := range pattern.FindAllStringSubmatchIndex(text, -1) {
			groups := make([]string, len(match)/2)
			for index := range groups {
				if match[2*index] >= 0 {
					groups[index] = text[match[2*index]:match[2*index+1]]
				}
			}
			matches = append(matches, anchorMatch{offset: match[0], anchor: build(groups)})
		}
		return matches
	}}
}

// behavioralAnchors are the @implements and @verifies anchors.
var behavioralAnchors = anchorGrammar{find: parseBehavioralAnchors}

var (
	// behavioralMarkerPattern finds where each behavioral anchor starts.
	behavioralMarkerPattern = regexp.MustCompile(`@(implements|verifies)\s+`)
	// anchorIdentityPattern is the canonical identity and optional evidence
	// suffix at the start of an anchor's token.
	anchorIdentityPattern = regexp.MustCompile(`^` + anchorIdentitySource)
	// implementationStepPattern is a valid step suffix, and
	// numericSuffixPattern any suffix that looks like one.
	implementationStepPattern = regexp.MustCompile(`^\.[1-9][0-9]*$`)
	numericSuffixPattern      = regexp.MustCompile(`^\.[-+]?[0-9]`)
)

// parseBehavioralAnchors reads every @implements and @verifies anchor of
// comment text. The first token after the annotation is the identity: a
// requirement ID with an optional `.<step>` for @implements, or the full
// evidence ID for @verifies. The rest of the line, up to the next anchor, is
// the optional description. An @implements token with a malformed numeric
// suffix is kept only as an invalid flow anchor.
//
// @implements req.implementationflow.5d7322a38baf.1 Split the identity token from its step and description
func parseBehavioralAnchors(text string) []anchorMatch {
	markers := behavioralMarkerPattern.FindAllStringSubmatchIndex(text, -1)
	matches := make([]anchorMatch, 0, len(markers))
	for position, marker := range markers {
		start := marker[1]
		identity := anchorIdentityPattern.FindStringSubmatch(text[start:])
		if identity == nil {
			continue
		}
		end := len(text)
		if newline := strings.IndexByte(text[start:], '\n'); newline >= 0 {
			end = start + newline
		}
		if position+1 < len(markers) {
			end = min(end, markers[position+1][0])
		}
		token, description := text[start:end], ""
		if cut := strings.IndexAny(token, " \t\r"); cut >= 0 {
			token, description = token[:cut], token[cut:]
		}
		anchor := behavioralAnchor(text[marker[2]:marker[3]], token, identity[1], identity[2])
		anchor.Description = strings.TrimSpace(description)
		matches = append(matches, anchorMatch{offset: marker[0], anchor: anchor})
	}
	return matches
}

// behavioralAnchor builds the anchor of one annotation and token, where id is
// the token's canonical identity and suffix its evidence suffix. A step stays
// beside the identity and never becomes part of it.
//
// @implements req.implementationflow.f754a2504900 Steps never enter the requirement or evidence identity
func behavioralAnchor(annotation, token, id, suffix string) Anchor {
	anchor := Anchor{ID: id, Annotation: annotation}
	rest := token[len(id):]
	if annotation == "implements" && numericSuffixPattern.MatchString(rest) {
		// A step that overflows int is as malformed as a signed one.
		step, err := strconv.Atoi(rest[1:])
		if err != nil || !implementationStepPattern.MatchString(rest) {
			anchor.flowInvalid = token
			return anchor
		}
		anchor.Step = &step
		return anchor
	}
	anchor.EvidenceID, anchor.Target, anchor.Level = anchorEvidence(id, suffix)
	return anchor
}

// anchorEvidence splits an anchor's evidence suffix, such as ".e2e.2" or
// ".ios.unit", into the full evidence ID, its target, and its level. A bare
// identity has none of them.
//
// @implements req.verificationtargets.d1ac12f01077
func anchorEvidence(identity, suffix string) (string, string, string) {
	if suffix == "" {
		return "", "", ""
	}
	parts := strings.Split(suffix[1:], ".")
	if contains(evidenceLevels, parts[0]) {
		return identity + suffix, "", parts[0]
	}
	return identity + suffix, parts[0], parts[1]
}

// anchorSortKey orders anchors by identity, location, and evidence ID, and
// anchors that share all of them by their position on the line.
func anchorSortKey(anchor Anchor) string {
	return fmt.Sprintf("%s:%s:%09d:%s:%09d", anchor.ID, anchor.Path, anchor.Line, anchor.EvidenceID, anchor.offset)
}

func contains(values []string, target string) bool {
	return slices.Contains(values, target)
}
