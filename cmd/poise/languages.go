package main

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/stele-build/stele/internal/poise"
)

// Use the version 1 languages protocol in content-only mode, with no annotation tags.
// Only caller-supplied executables may run. A checkout cannot install a parser.
type analysis struct {
	ProtocolVersion int
	Files           []languageFile
}

type languageFile struct {
	Path         string
	Error        *struct{ Message string }
	Declarations []struct {
		Name string
		Line int
	}
	Tests []struct {
		Kind      string
		TitlePath []struct{ Title string }
		Line      int
	}
}

func languages(dir string) poise.LanguageLookup {
	return func(ext string, sources map[string]string) ([]poise.Candidate, error) {
		var commands map[string][]string
		if raw := os.Getenv("POISE_LANGUAGES"); raw != "" {
			if err := json.Unmarshal([]byte(raw), &commands); err != nil {
				return nil, fmt.Errorf("POISE_LANGUAGES: %w", err)
			}
		}
		argv := commands[ext]
		if len(argv) == 0 {
			return nil, poise.ErrLanguageUnavailable
		}
		if !filepath.IsAbs(argv[0]) {
			return nil, fmt.Errorf("use an absolute language adapter path for %s", ext)
		}
		root, err := filepath.Abs(dir)
		if err != nil {
			return nil, err
		}
		files := []object{}
		for _, name := range slices.Sorted(maps.Keys(sources)) {
			files = append(files, object{"path": name, "content": sources[name]})
		}
		request := object{
			"protocolVersion": 1, "operation": "analyze", "root": root, "tags": []string{},
			"files": files,
		}
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		var res analysis
		if err := exchange(ctx, dir, argv[0], argv[1:], request, &res); err != nil {
			return nil, err
		}
		return res.candidates(sources)
	}
}

func (a analysis) candidates(sources map[string]string) ([]poise.Candidate, error) {
	if a.ProtocolVersion != 1 || len(a.Files) != len(sources) {
		return nil, fmt.Errorf("incomplete language response")
	}
	seen := map[string]bool{}
	var rows []poise.Candidate
	for _, f := range a.Files {
		text, ok := sources[f.Path]
		if !ok || seen[f.Path] {
			return nil, fmt.Errorf("unexpected language response path %q", f.Path)
		}
		seen[f.Path] = true
		if f.Error != nil {
			return nil, fmt.Errorf("%s: %s", f.Path, f.Error.Message)
		}
		found := f.locations()
		lines := strings.Count(text, "\n") + 1
		for _, row := range found {
			if row.Line < 1 || row.Line > lines ||
				strings.TrimSpace(row.Name) == "" {
				return nil, fmt.Errorf("invalid language result in %s", f.Path)
			}
		}
		rows = append(rows, found...)
	}
	return rows, nil
}

func (f languageFile) locations() []poise.Candidate {
	var rows []poise.Candidate
	for _, d := range f.Declarations {
		rows = append(rows, poise.Candidate{Kind: "symbol", Line: d.Line, Target: poise.Target{
			Path: f.Path,
			Name: d.Name,
		}})
	}
	for _, t := range f.Tests {
		if t.Kind != "test" {
			continue
		}
		parts := []string{}
		for _, part := range t.TitlePath {
			parts = append(parts, part.Title)
		}
		rows = append(rows, poise.Candidate{Kind: "test", Line: t.Line, Target: poise.Target{
			Path: f.Path,
			Name: strings.Join(parts, "."),
		}})
	}
	return rows
}
