package stele

import (
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

var (
	// swiftStubTypePattern opens a type: an XCTestCase class or any other
	// class or struct, which may be a Swift Testing suite.
	swiftStubTypePattern = regexp.MustCompile(
		`^\s*(?:@\w+\s+)*(?:public\s+|final\s+)*(?:class|struct)\s+(\w+)(\s*:\s*XCTestCase)?`)
	// swiftStubFuncPattern is a function, with an optional @Test attribute.
	swiftStubFuncPattern = regexp.MustCompile(
		`^(\s*)(@Test\s+)?(?:public\s+|private\s+|mutating\s+|static\s+)*func\s+(\w+)\(([^)]*)\)`)
	// swiftStubImportPattern is an import, testable or not.
	swiftStubImportPattern = regexp.MustCompile(`^\s*(?:@testable\s+)?import\s+(\w+)`)
)

// swiftStubFile reads a Swift file like the Swift adapter, in the small
// forms the fixtures use: files below Tests/ or a …Tests folder are tests,
// XCTest methods and @Test functions are tests titled by their suite and
// name, other functions are declarations, and an import of a module whose
// Sources/<module> folder exists resolves to it.
func swiftStubFile(root string, result *LanguageFileResult, lines []string) {
	result.Role = "code"
	if strings.HasPrefix(result.Path, "Tests/") || strings.Contains(result.Path, "Tests/") {
		result.Role = "test"
	}
	suite, xctest := "", false
	for index, line := range lines {
		number := index + 1
		if match := swiftStubTypePattern.FindStringSubmatch(line); match != nil {
			suite, xctest = match[1], match[2] != ""
			continue
		}
		if match := swiftStubImportPattern.FindStringSubmatch(line); match != nil {
			dependency := LanguageDependency{Specifier: match[1], Kind: "static", Line: number}
			folder := path.Join("Sources", match[1])
			if info, err := os.Stat(filepath.Join(root, filepath.FromSlash(folder))); err == nil && info.IsDir() {
				dependency.Resolved = &folder
			}
			result.Dependencies = append(result.Dependencies, dependency)
			continue
		}
		match := swiftStubFuncPattern.FindStringSubmatch(line)
		if match == nil {
			continue
		}
		topLevel := match[1] == ""
		if topLevel {
			suite, xctest = "", false
		}
		switch {
		case result.Role == "test" && (match[2] != "" || (xctest && strings.HasPrefix(match[3], "test"))):
			title := match[3]
			if match[2] != "" {
				title += "()"
			}
			titles := []LanguageTitle{{Title: &title}}
			if suite != "" {
				name := suite
				titles = append([]LanguageTitle{{Title: &name}}, titles...)
			}
			result.Tests = append(result.Tests, LanguageTest{
				Kind: "test", TitlePath: titles, Line: number,
				EndLine: number,
			})
		case result.Role == "code":
			result.Declarations = append(result.Declarations, LanguageDeclaration{
				Kind: "function", Name: match[3], Exported: true, Line: number, EndLine: number,
			})
		}
	}
}
