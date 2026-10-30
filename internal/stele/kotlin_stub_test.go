package stele

import (
	"regexp"
	"strings"
)

var (
	// kotlinStubPackagePattern is a file's package directive.
	kotlinStubPackagePattern = regexp.MustCompile(`^\s*package\s+([\w.]+)`)
	// kotlinStubClassPattern opens a top-level class.
	kotlinStubClassPattern = regexp.MustCompile(`^(?:\w+\s+)*class\s+(\w+)`)
	// kotlinStubFunPattern is a function, with an optional @Test annotation
	// on the same line, named plainly or in backticks.
	kotlinStubFunPattern = regexp.MustCompile("^\\s*(@Test\\s+)?(?:\\w+\\s+)*fun\\s+(?:`([^`]+)`|(\\w+))\\(")
)

// kotlinStubFile reads a Kotlin file like the Kotlin adapter, in the small
// forms the fixtures use: files below src/test/ or src/androidTest/ are
// tests, an @Test function on the line after an @Test line or on its own
// line is a test titled by its fully qualified class and its name, and other
// functions are declarations.
func kotlinStubFile(result *LanguageFileResult, lines []string) {
	result.Role = "code"
	if strings.Contains(result.Path, "src/test/") || strings.Contains(result.Path, "src/androidTest/") {
		result.Role = "test"
	}
	pkg, class, annotated := "", "", false
	for index, line := range lines {
		number := index + 1
		if match := kotlinStubPackagePattern.FindStringSubmatch(line); match != nil {
			pkg = match[1] + "."
			continue
		}
		if match := kotlinStubClassPattern.FindStringSubmatch(line); match != nil {
			class = pkg + match[1]
			continue
		}
		if strings.TrimSpace(line) == "@Test" {
			annotated = true
			continue
		}
		match := kotlinStubFunPattern.FindStringSubmatch(line)
		if match == nil {
			continue
		}
		name := match[2] + match[3]
		switch {
		case result.Role == "test" && (annotated || match[1] != ""):
			titles := []LanguageTitle{{Title: stringPointer(class)}, {Title: stringPointer(name)}}
			result.Tests = append(result.Tests, LanguageTest{
				Kind: "test", TitlePath: titles, Line: number,
				EndLine: number,
			})
		case result.Role == "code":
			result.Declarations = append(result.Declarations, LanguageDeclaration{
				Kind: "function", Name: name, Exported: true, Line: number, EndLine: number,
			})
		}
		annotated = false
	}
}
