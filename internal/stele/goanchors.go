package stele

import (
	"go/ast"
	"go/parser"
	"go/token"
	"strings"
	"unicode"
	"unicode/utf8"
)

// scanGoAnchorFileWith reads one anchor family only from Go comments and binds
// each anchor to the Go declaration that directly follows it. A file that
// does not parse is an error that names the file.
//
// @implements req.gosupport.4c353f2b171a
// @implements req.gosupport.01fd44bf3077 Every anchor of a comment group binds with its own step and description
func scanGoAnchorFileWith(relative string, content []byte, kind string, grammar anchorGrammar) ([]Anchor, error) {
	fileSet := token.NewFileSet()
	file, err := parser.ParseFile(fileSet, relative, content, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		return nil, err
	}
	declarations := goDeclarationSelectors(fileSet, file, kind)
	lines := strings.Split(strings.ReplaceAll(string(content), "\r\n", "\n"), "\n")
	anchors := make([]Anchor, 0)
	for _, group := range file.Comments {
		for _, comment := range group.List {
			start := fileSet.Position(comment.Slash).Line
			for _, match := range grammar.find(goCommentText(comment.Text)) {
				line := start + strings.Count(comment.Text[:match.offset], "\n")
				anchor := match.anchor
				anchor.offset = fileSet.Position(comment.Slash).Offset + match.offset
				anchor.Selector, anchor.DeclarationLine = goAdjacentDeclaration(lines, line-1, declarations)
				anchor.Kind, anchor.Path, anchor.Line = kind, relative, line
				anchors = append(anchors, anchor)
			}
		}
	}
	return anchors, nil
}

// goCommentText blanks the delimiters of a Go comment, keeping every other
// byte in place, so a block comment's closing delimiter is not read as part
// of an anchor's description.
func goCommentText(text string) string {
	if strings.HasPrefix(text, "/*") {
		return "  " + text[2:len(text)-2] + "  "
	}
	return "  " + text[2:]
}

// goDeclarationSelectors maps the first line of every top-level declaration to
// its selector, or to "" when the declaration cannot be a target.
func goDeclarationSelectors(fileSet *token.FileSet, file *ast.File, kind string) map[int]string {
	selectors := make(map[int]string, len(file.Decls))
	for _, declaration := range file.Decls {
		selectors[fileSet.Position(declaration.Pos()).Line] = goSelector(declaration, kind)
	}
	return selectors
}

func goSelector(declaration ast.Decl, kind string) string {
	switch typed := declaration.(type) {
	case *ast.FuncDecl:
		if kind == "test" {
			if isGoTestFunction(typed) {
				return typed.Name.Name
			}
			return ""
		}
		if typed.Recv == nil {
			return typed.Name.Name
		}
		if receiver := goReceiverName(typed.Recv); receiver != "" {
			return receiver + "." + typed.Name.Name
		}
	case *ast.GenDecl:
		if kind == "code" && typed.Tok == token.TYPE && len(typed.Specs) == 1 {
			if spec, ok := typed.Specs[0].(*ast.TypeSpec); ok {
				return spec.Name.Name
			}
		}
	}
	return ""
}

func goReceiverName(receiver *ast.FieldList) string {
	if len(receiver.List) == 0 {
		return ""
	}
	expression := receiver.List[0].Type
	for {
		switch typed := expression.(type) {
		case *ast.StarExpr:
			expression = typed.X
		case *ast.ParenExpr:
			expression = typed.X
		case *ast.IndexExpr:
			expression = typed.X
		case *ast.IndexListExpr:
			expression = typed.X
		case *ast.Ident:
			return typed.Name
		default:
			return ""
		}
	}
}

// isGoTestFunction mirrors `go test`: a top-level TestXxx function whose only
// parameter is *testing.T.
func isGoTestFunction(function *ast.FuncDecl) bool {
	name := function.Name.Name
	if function.Recv != nil || function.Type.TypeParams != nil || !strings.HasPrefix(name, "Test") {
		return false
	}
	if next, _ := utf8.DecodeRuneInString(name[len("Test"):]); unicode.IsLower(next) {
		return false
	}
	parameters := function.Type.Params.List
	if len(parameters) != 1 || len(parameters[0].Names) > 1 {
		return false
	}
	pointer, ok := parameters[0].Type.(*ast.StarExpr)
	if !ok {
		return false
	}
	selector, ok := pointer.X.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	pkg, ok := selector.X.(*ast.Ident)
	return ok && pkg.Name == "testing" && selector.Sel.Name == "T"
}

func goAdjacentDeclaration(lines []string, anchorIndex int, declarations map[int]string) (*string, *int) {
	limit := min(anchorIndex+declarationSearchLines+1, len(lines))
	for index := anchorIndex + 1; index < limit; index++ {
		if isIgnorableDeclarationLine(strings.TrimSpace(lines[index])) {
			continue
		}
		selector := declarations[index+1]
		if selector == "" {
			return nil, nil
		}
		declarationLine := index + 1
		return &selector, &declarationLine
	}
	return nil, nil
}
