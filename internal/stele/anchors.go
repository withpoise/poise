package stele

import (
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// anchorIdentitySource is a behavioral identity and its optional evidence
// suffix, such as ".ios.e2e.2".
const anchorIdentitySource = `((?:req|scn)\.[a-z0-9]+\.[a-f0-9]{12})` +
	`((?:\.(?:[a-z][a-z0-9-]*\.)?(?:unit|integration|e2e)(?:\.[0-9]+)?\b)?)`

var (
	// anchorPattern finds the identity of a behavioral anchor in a line, for
	// the editor's spans; scanning uses parseBehavioralAnchors.
	anchorPattern = regexp.MustCompile(`@(implements|verifies)\s+` + anchorIdentitySource)
	// typeScriptTestPattern finds a test call up to its first argument, whose
	// title stringLiteralTitle reads.
	typeScriptTestPattern     = regexp.MustCompile(`^(?:(?:void|await)\s+)?(?:test|it)\(\s*`)
	typeScriptFunctionPattern = regexp.MustCompile(
		`^(?:export\s+)?(?:default\s+)?(?:async\s+)?function\s*\*?\s*([A-Za-z_$][\w$]*)`,
	)
	typeScriptClassPattern = regexp.MustCompile(
		`^(?:export\s+)?(?:default\s+)?(?:abstract\s+)?class\s+([A-Za-z_$][\w$]*)`,
	)
	// typeScriptTypePattern finds a type alias, interface, or enum.
	typeScriptTypePattern = regexp.MustCompile(
		`^(?:export\s+)?(?:declare\s+)?(?:type|interface|(?:const\s+)?enum)\s+([A-Za-z_$][\w$]*)`,
	)
	// typeScriptVariablePattern finds a variable declaration of one name,
	// such as an arrow-function component, a schema, a route, or a procedure,
	// whose initializer may continue on later lines.
	typeScriptVariablePattern = regexp.MustCompile(
		`^(?:export\s+)?(?:declare\s+)?(?:const|let|var)\s+([A-Za-z_$][\w$]*)\s*(?:[:=!]|$)`,
	)
	// typeScriptOpenCallPattern finds a test or describe call whose title a
	// formatter wrapped onto the next line.
	typeScriptOpenCallPattern = regexp.MustCompile(
		`^(?:(?:void|await)\s+)?(?:test|it|(?:test\.)?describe(?:\.[A-Za-z]+)*)\(\s*$`,
	)
	typeScriptMethodPattern = regexp.MustCompile(
		`^(?:async\s+)?#?([A-Za-z_$][\w$]*)\s*\(`,
	)
)

const declarationSearchLines = 6

var anchorScanRoots = []string{"bin", "cmd", "internal", "pkg", "src", "public", "tools", "scripts", "tests"}

// rootGoFiles lists Go files directly in the repository root, without recursing.
func rootGoFiles(repo repoFiles, root string) []string {
	names, _ := repo.children(root)
	files := make([]string, 0)
	for _, name := range names {
		if strings.HasSuffix(name, ".go") {
			files = append(files, filepath.Join(root, name))
		}
	}
	return files
}

func supportedSource(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".ts", ".tsx", ".mts", ".go":
		return true
	default:
		return false
	}
}

func isTestFile(path string) bool {
	name := strings.ToLower(filepath.Base(path))
	if strings.HasSuffix(name, ".go") {
		return strings.HasSuffix(name, "_test.go")
	}
	return strings.Contains(name, ".test.") || strings.Contains(name, ".spec.")
}

type anchorFile struct {
	path string
	kind string
	// titlePaths names the file's test anchors by their title path, for the
	// test files of a Vitest or Playwright runner.
	titlePaths bool
}

// cacheKind is what a cached scan of the file depends on besides its content.
func (file anchorFile) cacheKind() string {
	return file.kind + choose(file.titlePaths, "+title-paths", "")
}

// anchorCache is repository files that keep each file's anchors until the
// file changes, so a rescan reads only changed files.
type anchorCache interface {
	cachedAnchors(file anchorFile, scan func() ([]Anchor, error)) ([]Anchor, error)
}

// ScanAnchors finds explicit Stele annotations in TypeScript and Go files and binds
// them to nearby implementation or test declarations. Unsupported file types
// are ignored; the scanner does not infer behavior from code. An anchor with
// a malformed implementation step resolves nothing and is left out.
// @implements req.verify.43d1d0d9f883
func ScanAnchors(root string) ([]Anchor, error) {
	anchors, err := scanAnchors(diskFiles{}, root)
	return resolvableAnchors(anchors), err
}

// scanAnchors finds the anchors of the repository files that repo gives,
// including those with a malformed implementation step.
func scanAnchors(repo repoFiles, root string) ([]Anchor, error) {
	files := discoverAnchorFiles(repo, root)
	anchors := make([]Anchor, 0)
	cache, cached := repo.(anchorCache)
	for _, file := range files {
		scan := func() ([]Anchor, error) { return scanAnchorFile(repo, root, file) }
		var found []Anchor
		var err error
		if cached {
			found, err = cache.cachedAnchors(file, scan)
		} else {
			found, err = scan()
		}
		if err != nil {
			return nil, err
		}
		anchors = append(anchors, found...)
	}

	sort.Slice(anchors, func(i, j int) bool {
		return anchorSortKey(anchors[i]) < anchorSortKey(anchors[j])
	})
	return anchors, nil
}

func discoverAnchorFiles(repo repoFiles, root string) []anchorFile {
	codeSet := make(map[string]struct{})
	testSet := make(map[string]struct{})
	for _, directory := range anchorScanRoots {
		for _, file := range repo.walk(filepath.Join(root, directory), supportedSource) {
			if isTestFile(file) {
				testSet[file] = struct{}{}
				continue
			}
			if directory != "tests" {
				codeSet[file] = struct{}{}
			}
		}
	}
	addTargetAnchorFiles(repo, root, codeSet, testSet)
	runners := configuredTestRunners(repo, root)
	addRunnerAnchorFiles(repo, root, runners, codeSet, testSet)
	for _, file := range rootGoFiles(repo, root) {
		if isTestFile(file) {
			testSet[file] = struct{}{}
		} else {
			codeSet[file] = struct{}{}
		}
	}
	for _, name := range []string{"server.ts", "server.tsx", "server.mts"} {
		file := filepath.Join(root, name)
		if repo.isFile(file) {
			codeSet[file] = struct{}{}
		}
	}

	return anchorFileList(root, runners, codeSet, testSet)
}

// anchorFileList lists the code and test files in scan order, naming the
// test anchors of Vitest and Playwright files by their title path.
func anchorFileList(root string, runners *testRunners, codeSet, testSet map[string]struct{}) []anchorFile {
	files := make([]anchorFile, 0, len(codeSet)+len(testSet))
	for _, group := range []struct {
		kind  string
		files map[string]struct{}
	}{
		{kind: "code", files: codeSet},
		{kind: "test", files: testSet},
	} {
		for path := range group.files {
			file := anchorFile{path: path, kind: group.kind}
			if group.kind == "test" {
				relative, _ := relativePath(root, path)
				file.titlePaths = runners.titlePaths(filepath.ToSlash(relative))
			}
			files = append(files, file)
		}
	}
	sort.Slice(files, func(i, j int) bool {
		return files[i].kind+":"+files[i].path < files[j].kind+":"+files[j].path
	})
	return files
}

// addTargetAnchorFiles adds the files below the targets' paths, which may lie
// outside the conventional folders, such as ios/.
func addTargetAnchorFiles(repo repoFiles, root string, codeSet, testSet map[string]struct{}) {
	for _, directory := range configuredTargetRoots(repo, root) {
		for _, file := range repo.walk(filepath.Join(root, directory), supportedSource) {
			relative, _ := relativePath(root, file)
			switch {
			case isTestFile(file):
				testSet[file] = struct{}{}
			case !strings.HasPrefix(filepath.ToSlash(relative), "tests/"):
				codeSet[file] = struct{}{}
			}
		}
	}
}

// addRunnerAnchorFiles adds the files below the runners' folders, which may
// lie outside the conventional folders, such as apps/ or packages/, except
// their test output folders.
func addRunnerAnchorFiles(repo repoFiles, root string, runners *testRunners, codeSet, testSet map[string]struct{}) {
	for _, directory := range runners.scanRoots() {
		for _, file := range runnerFolderFiles(repo, filepath.Join(root, directory), supportedSource) {
			if isTestFile(file) {
				testSet[file] = struct{}{}
			} else {
				codeSet[file] = struct{}{}
			}
		}
	}
}

func scanAnchorFile(repo repoFiles, root string, file anchorFile) ([]Anchor, error) {
	return scanAnchorFileWith(repo, root, file, behavioralAnchors)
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

// scanAnchorFileWith finds one anchor family in a TypeScript or Go file and
// binds each anchor to its declaration. Stacked anchors bind to the same
// declaration and keep their own step and description.
//
// @implements req.tsanchors.7068c98dcb76
func scanAnchorFileWith(repo repoFiles, root string, file anchorFile, grammar anchorGrammar) ([]Anchor, error) {
	content, err := repo.readFile(file.path)
	if err != nil {
		return nil, err
	}
	relative, err := relativePath(root, file.path)
	if err != nil {
		return nil, err
	}

	if strings.EqualFold(filepath.Ext(file.path), ".go") {
		return scanGoAnchorFileWith(filepath.ToSlash(relative), content, file.kind, grammar)
	}
	lines := strings.Split(strings.ReplaceAll(string(content), "\r\n", "\n"), "\n")
	code := typeScriptCodeText(lines)
	selector := func(_ int, line string) string { return declarationSelector(line, file.kind) }
	if file.titlePaths && file.kind == "test" {
		selector = titlePathSelector(lines, code)
	}
	anchors := make([]Anchor, 0)
	for lineIndex, comment := range typeScriptCommentText(lines) {
		for _, match := range grammar.find(comment) {
			anchor := match.anchor
			anchor.offset = match.offset
			anchor.Selector, anchor.DeclarationLine = adjacentDeclaration(lines, code, lineIndex, selector)
			anchor.Kind, anchor.Path, anchor.Line = file.kind, filepath.ToSlash(relative), lineIndex+1
			anchors = append(anchors, anchor)
		}
	}
	return anchors, nil
}

type typeScriptLexState uint8

const (
	lexCode typeScriptLexState = iota
	lexLineComment
	lexBlockComment
	lexSingleQuote
	lexDoubleQuote
	lexTemplate
)

// typeScriptLexer separates comment text from code, strings, and template
// literals. It deliberately does not recognize regular-expression literals.
type typeScriptLexer struct {
	state     typeScriptLexState
	templates []int
	comment   strings.Builder
	// depth counts the open parentheses, brackets, and braces of code.
	depth int
}

// typeScriptCommentText returns, for every line, only the text inside comments,
// so annotations spelled in string or template literals are never matched.
//
// @implements req.tsanchors.c02ad141ee6a
func typeScriptCommentText(lines []string) []string {
	lexer := typeScriptLexer{state: lexCode}
	comments := make([]string, len(lines))
	for index, line := range lines {
		lexer.beginLine()
		for position := 0; position < len(line); {
			position += lexer.step(line, position)
		}
		comments[index] = lexer.comment.String()
	}
	return comments
}

func (lexer *typeScriptLexer) beginLine() {
	lexer.comment.Reset()
	switch lexer.state {
	case lexLineComment, lexSingleQuote, lexDoubleQuote:
		lexer.state = lexCode
	}
}

// step consumes the character at position and returns how many bytes it used.
func (lexer *typeScriptLexer) step(line string, position int) int {
	character := line[position]
	pair := line[position:min(position+2, len(line))]
	switch lexer.state {
	case lexLineComment:
		lexer.comment.WriteByte(character)
	case lexBlockComment:
		if pair == "*/" {
			lexer.state = lexCode
			lexer.comment.WriteByte(' ')
			return 2
		}
		lexer.comment.WriteByte(character)
	case lexSingleQuote, lexDoubleQuote:
		return lexer.stepString(character)
	case lexTemplate:
		return lexer.stepTemplate(character, pair)
	default:
		return lexer.stepCode(character, pair)
	}
	return 1
}

func (lexer *typeScriptLexer) stepString(character byte) int {
	if character == '\\' {
		return 2
	}
	closing := byte('"')
	if lexer.state == lexSingleQuote {
		closing = '\''
	}
	if character == closing {
		lexer.state = lexCode
	}
	return 1
}

func (lexer *typeScriptLexer) stepTemplate(character byte, pair string) int {
	switch {
	case character == '\\':
		return 2
	case character == '`':
		lexer.state = lexCode
	case pair == "${":
		lexer.templates = append(lexer.templates, 1)
		lexer.state = lexCode
		return 2
	}
	return 1
}

func (lexer *typeScriptLexer) stepCode(character byte, pair string) int {
	switch {
	case pair == "//":
		lexer.state = lexLineComment
		lexer.comment.WriteByte(' ')
		return 2
	case pair == "/*":
		lexer.state = lexBlockComment
		lexer.comment.WriteByte(' ')
		return 2
	case character == '\'':
		lexer.state = lexSingleQuote
	case character == '"':
		lexer.state = lexDoubleQuote
	case character == '`':
		lexer.state = lexTemplate
	case character == '{' && len(lexer.templates) > 0:
		lexer.templates[len(lexer.templates)-1]++
		lexer.depth++
	case character == '}' && len(lexer.templates) > 0:
		if lexer.templates[len(lexer.templates)-1] > 1 {
			lexer.depth--
		}
		lexer.closeTemplateBrace()
	case character == '(' || character == '[' || character == '{':
		lexer.depth++
	case character == ')' || character == ']' || character == '}':
		lexer.depth--
	}
	return 1
}

func (lexer *typeScriptLexer) closeTemplateBrace() {
	last := len(lexer.templates) - 1
	lexer.templates[last]--
	if lexer.templates[last] == 0 {
		lexer.templates = lexer.templates[:last]
		lexer.state = lexTemplate
	}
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

// adjacentDeclaration returns the selector of the first line of code after
// an anchor, as the selector function reads it from its line index and
// comment-free call text, and the declaration's line number. Comment lines,
// such as a JSDoc block of any length, are skipped; at most
// declarationSearchLines blank lines are.
//
// @implements req.tsanchors.094a037d2a72
func adjacentDeclaration(
	lines, code []string, anchorIndex int, selectorOf func(int, string) string,
) (*string, *int) {
	blank := 0
	for index := anchorIndex + 1; index < len(code) && blank <= declarationSearchLines; index++ {
		if strings.TrimSpace(code[index]) == "" {
			if strings.TrimSpace(lines[index]) == "" {
				blank++
			}
			continue
		}
		selector := selectorOf(index, typeScriptCallText(code, index))
		if selector == "" {
			return nil, nil
		}
		declarationLine := index + 1
		return &selector, &declarationLine
	}
	return nil, nil
}

// typeScriptCallText returns a line's trimmed code, joined with the next line
// of code when the line opens a test or describe call whose title a formatter
// wrapped onto that line.
//
// @implements req.tsanchors.924ab6b0992f
func typeScriptCallText(code []string, index int) string {
	line := strings.TrimSpace(code[index])
	if !typeScriptOpenCallPattern.MatchString(line) {
		return line
	}
	for next := index + 1; next < len(code); next++ {
		if following := strings.TrimSpace(code[next]); following != "" {
			return line + following
		}
	}
	return line
}

// typeScriptCodeText returns, for every line, its text without comments, each
// comment replaced by one space. String and template literals stay.
func typeScriptCodeText(lines []string) []string {
	lexer := typeScriptLexer{state: lexCode}
	code := make([]string, len(lines))
	for index, line := range lines {
		lexer.beginLine()
		var text strings.Builder
		for position := 0; position < len(line); {
			before := lexer.state
			width := lexer.step(line, position)
			switch {
			case before == lexLineComment || before == lexBlockComment:
			case lexer.state == lexLineComment || lexer.state == lexBlockComment:
				text.WriteByte(' ')
			default:
				text.WriteString(line[position:min(position+width, len(line))])
			}
			position += width
		}
		code[index] = text.String()
	}
	return code
}

// isIgnorableDeclarationLine reports a blank or comment line between a Go
// anchor and its declaration.
func isIgnorableDeclarationLine(line string) bool {
	if line == "" {
		return true
	}
	return strings.HasPrefix(line, "//") ||
		strings.HasPrefix(line, "/*") ||
		strings.HasPrefix(line, "*")
}

func declarationSelector(line, kind string) string {
	if kind == "test" {
		return testSelector(line)
	}
	return codeSelector(line)
}

// testSelector returns the exact name of a test call. A template literal with
// an interpolation has no exact name, so it stays unresolved instead of
// selecting tests by a partial name.
//
// @implements req.tsanchors.3529ec7b6931
// @implements req.linkindex.860a4d91b9fe
func testSelector(line string) string {
	prefix := typeScriptTestPattern.FindStringIndex(line)
	if prefix == nil {
		return ""
	}
	return stringLiteralTitle(line[prefix[1]:])
}

// stringLiteralEscapes are the escape sequences a title may use, with the
// characters they stand for.
var stringLiteralEscapes = map[byte]string{
	'n': "\n", 't': "\t", 'r': "\r", 'b': "\b", 'f': "\f", 'v': "\v", '0': "\x00",
}

// stringLiteralTitle reads the string literal at the start of text: a
// single-quoted, double-quoted, or template literal that may contain the
// other quote characters and escaped quotes, and returns its value. A literal
// that is empty, does not end on the line, has a hexadecimal or Unicode
// escape, or is a template literal with an interpolation has no exact value
// and returns "".
//
// @implements req.tsanchors.a6b9da5ec3cb
func stringLiteralTitle(text string) string {
	if text == "" || !strings.ContainsRune("'\"`", rune(text[0])) {
		return ""
	}
	quote := text[0]
	var title strings.Builder
	for index := 1; index < len(text); index++ {
		character := text[index]
		switch {
		case character == quote:
			return title.String()
		case character == '\\' && index+1 < len(text):
			index++
			escaped := text[index]
			if escaped == 'x' || escaped == 'u' {
				return ""
			}
			if value, known := stringLiteralEscapes[escaped]; known {
				title.WriteString(value)
			} else {
				title.WriteByte(escaped)
			}
		case character == '\\':
			return ""
		case quote == '`' && character == '$' && strings.HasPrefix(text[index:], "${"):
			return ""
		default:
			title.WriteByte(character)
		}
	}
	return ""
}

// codeSelector returns the name of a declaration: a function, class, type,
// interface, enum, variable, or method.
//
// @implements req.tsanchors.e042dc66c215
func codeSelector(line string) string {
	patterns := []*regexp.Regexp{
		typeScriptFunctionPattern,
		typeScriptClassPattern,
		typeScriptTypePattern,
		typeScriptVariablePattern,
		typeScriptMethodPattern,
	}
	for _, pattern := range patterns {
		match := pattern.FindStringSubmatch(line)
		if match == nil || slices.Contains([]string{"if", "for", "while", "switch", "catch"}, match[1]) {
			continue
		}
		return match[1]
	}
	return ""
}

func contains(values []string, target string) bool {
	return slices.Contains(values, target)
}
