package stele

import (
	"regexp"
	"slices"
	"strings"
)

var (
	// describeCallPattern finds a line that starts a describe block of any
	// form, exact or not.
	describeCallPattern = regexp.MustCompile(`^(?:(?:void|await)\s+)?(?:test\.)?describe\b`)
	// exactDescribePattern finds a describe call of an exact form up to its
	// first argument: a title literal or the callback of an untitled block.
	exactDescribePattern = regexp.MustCompile(
		`^(?:(?:void|await)\s+)?(?:test\.)?describe` +
			`(?:\.(?:only|skip|fixme|serial|parallel|concurrent|sequential|shuffle))*` +
			`\(\s*`,
	)
	// untitledDescribePattern finds the callback of an untitled describe block.
	untitledDescribePattern = regexp.MustCompile(`^(?:\(|async\b|function\b)`)
)

// describeBlock is a describe block that is open at a line: its title, empty
// for an untitled block, whether the title is exact, and the code depth
// before its call.
type describeBlock struct {
	title  string
	exact  bool
	depth  int
	opened bool
}

// describeHeader reads the describe block a trimmed line starts: its title,
// whether the title is exact, and whether the line starts one at all.
func describeHeader(line string) (string, bool, bool) {
	if !describeCallPattern.MatchString(line) {
		return "", false, false
	}
	prefix := exactDescribePattern.FindStringIndex(line)
	if prefix == nil {
		return "", false, true
	}
	argument := line[prefix[1]:]
	if untitledDescribePattern.MatchString(argument) {
		return "", true, true
	}
	title := stringLiteralTitle(argument)
	return title, title != "", true
}

// typeScriptDescribeScopes returns, for every line, the describe blocks open
// at its start, outermost first. A block ends where the call that opened it
// closes; blocks that a string, comment, or template literal spells are not
// blocks.
func typeScriptDescribeScopes(lines, code []string) [][]describeBlock {
	lexer := typeScriptLexer{state: lexCode}
	open := make([]describeBlock, 0)
	scopes := make([][]describeBlock, len(lines))
	for index, line := range lines {
		lexer.beginLine()
		scopes[index] = slices.Clone(open)
		if title, exact, found := describeHeader(typeScriptCallText(code, index)); found && lexer.state == lexCode {
			open = append(open, describeBlock{title: title, exact: exact, depth: lexer.depth})
		}
		for position := 0; position < len(line); {
			position += lexer.step(line, position)
			continued := lexer.state == lexCode && strings.HasPrefix(strings.TrimSpace(line[position:]), "(")
			open = closeDescribeBlocks(open, lexer.depth, continued)
		}
	}
	return scopes
}

// closeDescribeBlocks marks the innermost block opened once its call's
// parenthesis opened, and drops the blocks whose call closed. A call that
// another call continues, as in `describe.each(rows)("row %s", …)`, keeps its
// block open until the last call closes.
func closeDescribeBlocks(open []describeBlock, depth int, continued bool) []describeBlock {
	if last := len(open) - 1; last >= 0 && !open[last].opened && depth > open[last].depth {
		open[last].opened = true
	}
	for len(open) > 0 && open[len(open)-1].opened && depth <= open[len(open)-1].depth {
		if continued {
			open[len(open)-1].opened = false
			break
		}
		open = open[:len(open)-1]
	}
	return open
}

// titlePathSelector returns the selector function of a Vitest or Playwright
// test file: a test or describe call's title path, the titles of its
// enclosing describe blocks and its own title joined by single spaces. A
// call inside or on a block without an exact title has no selector.
//
// @implements req.testrunners.b2de2f9c99c0 Name anchored calls by their describe title path
func titlePathSelector(lines, code []string) func(int, string) string {
	scopes := typeScriptDescribeScopes(lines, code)
	return func(index int, line string) string {
		own := testSelector(line)
		if own == "" {
			title, exact, found := describeHeader(line)
			if !found || !exact || title == "" {
				return ""
			}
			own = title
		}
		titles := make([]string, 0, len(scopes[index])+1)
		for _, block := range scopes[index] {
			if !block.exact {
				return ""
			}
			if block.title != "" {
				titles = append(titles, block.title)
			}
		}
		return strings.Join(append(titles, own), " ")
	}
}
