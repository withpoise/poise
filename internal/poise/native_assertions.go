package poise

import (
	"regexp"
	"slices"
	"strings"
)

func nativeSource(path string) bool {
	return strings.HasSuffix(path, ".swift") || strings.HasSuffix(path, ".kt")
}

func (b *builder) bindNative(j Journey) error {
	if !nativeSource(j.Test.Path) || !slices.ContainsFunc(j.Outcomes, func(o Outcome) bool {
		return o.Fingerprint != ""
	}) {
		return nil
	}
	source, err := b.read(j.Test.Path)
	if err != nil {
		return err
	}
	rows := nativeAssertions(j.Test.Path, j.Test.Name, string(source))
	for i, o := range j.Outcomes {
		if o.Fingerprint != "" {
			j.Outcomes[i].bind(rows)
		}
	}
	return nil
}

// Narrow discovery for standalone assertions in a uniquely named native method.
// Mask comments and strings for structure only. Hash the original statement,
// including literals, so an edited expected value always needs a new binding.
var (
	nativeNoise  = regexp.MustCompile(`(?s)/\*.*?\*/|//[^\n]*|""".*?"""|"(?:\\.|[^"\\\n])*"|'(?:\\.|[^'\\\n])'`)
	nativeMethod = regexp.MustCompile(`(?:^|\s)(?:func|fun)\s+([A-Za-z_]\w*)\s*\(\s*\)[^{\n]*\{`)
	swiftAssert  = regexp.MustCompile(`^XCTAssert\w*\s*\(`)
	kotlinAssert = regexp.MustCompile(`^(?:assert\w+|compose\.waitUntil|compose\.onNode\w*\(.*\)\.assert\w+)\s*\(`)
)

func nativeAssertions(path, selector, source string) []object {
	source = strings.ReplaceAll(source, "\r\n", "\n")
	lines := strings.Split(source, "\n")
	clean := strings.Split(nativeNoise.ReplaceAllStringFunc(source, func(s string) string {
		return strings.Repeat("\n", strings.Count(s, "\n"))
	}), "\n")
	method := selector[strings.LastIndexAny(selector, "/#. ")+1:]
	match := -1
	rows := []object{}
	for i, line := range clean {
		if hit := nativeMethod.FindStringSubmatch(line); hit != nil && hit[1] == method {
			if match >= 0 {
				return rows
			}
			match = i
		}
	}
	if match < 0 {
		return rows
	}
	check := swiftAssert
	if strings.HasSuffix(path, ".kt") {
		check = kotlinAssert
	}
	depth := strings.Count(clean[match], "{") - strings.Count(clean[match], "}")
	if depth != 1 {
		return rows
	}
	for i := match + 1; i < len(clean); i++ {
		text := strings.TrimSpace(clean[i])
		depth += strings.Count(text, "{") - strings.Count(text, "}")
		if depth <= 0 {
			break
		}
		if !check.MatchString(text) || !check.MatchString(strings.TrimSpace(lines[i])) {
			continue
		}
		end := nativeStatementEnd(clean, i)
		if end < i {
			continue
		}
		statement := strings.TrimSpace(strings.Join(lines[i:end+1], "\n"))
		rows = append(rows, object{
			"line": i + 1, "endLine": end + 1, "column": len(lines[i]) - len(strings.TrimLeft(lines[i], " \t")) + 1,
			"expression": statement, "fingerprint": hash([]byte(statement)),
		})
		for i < end {
			i++
			depth += strings.Count(clean[i], "{") - strings.Count(clean[i], "}")
		}
	}
	return rows
}

func nativeStatementEnd(lines []string, start int) int {
	depth := 0
	for i := start; i < len(lines); i++ {
		for _, ch := range lines[i] {
			switch ch {
			case '(', '{', '[':
				depth++
			case ')', '}', ']':
				depth--
			case ';':
				return -1
			}
			if depth < 0 {
				return -1
			}
		}
		if depth == 0 {
			end := strings.TrimSpace(lines[i])
			if strings.HasSuffix(end, ")") || strings.HasSuffix(end, "}") {
				return i
			}
			return -1
		}
	}
	return -1
}
