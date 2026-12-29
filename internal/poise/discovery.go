package poise

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"regexp"
	"strings"
)

// Discovery supplies source locations and assertion diagnostics. It does not
// select bindings, modify the checkout or decide whether evidence is current.
type Discovery func(Scan) (Findings, error)

type Scan struct {
	Overlay      map[string]string `json:"overlay,omitempty"`
	Inputs       map[string]string `json:"inputs,omitempty"`
	Assertions   bool              `json:"assertions,omitempty"`
	Normalize    bool              `json:"normalize,omitempty"`
	Bindings     bool              `json:"bindings,omitempty"`
	Schema       int               `json:"schema"`
	Sources      map[string]string `json:"sources,omitempty"`
	Declarations map[string]object `json:"declarations,omitempty"`
}

type Candidate struct {
	Target
	Kind string `json:"kind"`
	Line int    `json:"line"`
}

type Findings struct {
	Graph       object              `json:"graph"`
	Targets     []object            `json:"targets"`
	Schema      int                 `json:"schema"`
	Candidates  []Candidate         `json:"candidates"`
	Snapshots   map[string]string   `json:"snapshots"`
	Lines       map[string]int      `json:"lines"`
	Review      map[string][]string `json:"review"`
	EvidenceKey string              `json:"evidenceKey"`
	Error       string              `json:"error"`
}

var goTestName = regexp.MustCompile("^Test([A-Z0-9_][a-zA-Z0-9_]*)?$")

func goCandidates(file, text string) ([]Candidate, error) {
	set := token.NewFileSet()
	f, err := parser.ParseFile(set, file, text, parser.SkipObjectResolution)
	if err != nil {
		return nil, err
	}
	var result []Candidate
	for _, decl := range f.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Recv != nil || fn.Body == nil {
			continue
		}
		name := fn.Name.Name
		row := Candidate{
			Target: Target{Path: file, Name: name},
			Line:   set.PositionFor(fn.Pos(), false).Line, Kind: "symbol",
		}
		if strings.HasSuffix(file, "_test.go") && goTestName.MatchString(name) {
			row.Kind, row.Runner = "test", "go"
		}
		result = append(result, row)
	}
	return result, nil
}

func (c *checkout) candidates(args []string, discover Discovery) ([]Candidate, error) {
	sources := map[string]string{}
	for _, arg := range args {
		file, _, _ := strings.Cut(arg, "#")
		name, err := projectPath(file)
		if err != nil {
			return nil, err
		}
		data, err := c.read(name)
		if err != nil {
			return nil, err
		}
		sources[name] = string(data)
	}
	if discover != nil {
		res, err := discover(Scan{Schema: 1, Sources: sources})
		return res.Candidates, err
	}
	var rows []Candidate
	for file, data := range sources {
		if !strings.HasSuffix(file, ".go") {
			return nil, fmt.Errorf("use the language discovery adapter for %s", file)
		}
		found, err := goCandidates(file, data)
		if err != nil {
			return nil, err
		}
		rows = append(rows, found...)
	}
	return rows, nil
}

func (c *checkout) locateGo(g Graph) error {
	cache := map[string][]Candidate{}
	for k, loc := range g.Locations {
		if !strings.HasSuffix(loc.Path, ".go") || loc.Name == "" {
			continue
		}
		if _, ok := cache[loc.Path]; !ok {
			data, err := c.read(loc.Path)
			if err != nil {
				return err
			}
			found, err := goCandidates(loc.Path, string(data))
			if err != nil {
				return err
			}
			cache[loc.Path] = found
		}
		for _, row := range cache[loc.Path] {
			if row.Name == loc.Name {
				loc.Line = row.Line
				g.Locations[k] = loc
			}
		}
		if loc.Line == 0 {
			return fmt.Errorf("unresolved %s in %s", loc.Name, loc.Path)
		}
	}
	return nil
}
