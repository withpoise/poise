package stele

import (
	"encoding/json"
	"fmt"
	"slices"
	"sort"
)

// lspInlayHintParams are the parameters of textDocument/inlayHint.
type lspInlayHintParams struct {
	TextDocument lspTextDocumentIdentifier `json:"textDocument"`
	Range        lspRange                  `json:"range"`
}

// lspInlayHint is one inlay hint: a label at a position, with a tooltip.
type lspInlayHint struct {
	Position    lspPosition      `json:"position"`
	Label       string           `json:"label"`
	Tooltip     lspMarkupContent `json:"tooltip"`
	PaddingLeft bool             `json:"paddingLeft"`
}

// headingHints returns one hint at the end of each requirement and scenario
// heading of a specification that has a Verification-ID, for the zero-based
// lines from first to last: the ID and, for a requirement with links, how
// many requirements it relies on and how many rely on it.
//
// @implements req.languageserver.696723f6204d
func headingHints(index Index, path string, lines []string, first, last int, encoding string,
	markdown bool,
) []lspInlayHint {
	hints := make([]lspInlayHint, 0)
	seen := make(map[int]bool)
	add := func(line int, label string, tooltip *lspCard) {
		if line < 1 || line > len(lines) || line-1 < first || line-1 > last || seen[line] {
			return
		}
		seen[line] = true
		text := lines[line-1]
		hints = append(hints, lspInlayHint{
			Position:    lspPosition{Line: line - 1, Character: lspColumn(text, len(text), encoding)},
			Label:       label,
			Tooltip:     lspMarkupContent{Kind: choose(markdown, "markdown", "plaintext"), Value: tooltip.String()},
			PaddingLeft: true,
		})
	}
	for _, requirement := range index.Requirements {
		if requirement.ID == "" || requirement.Source.Path != path {
			continue
		}
		label := requirement.ID
		if count := len(requirement.ReliesOn); count > 0 {
			label += fmt.Sprintf(" · relies on %d", count)
		}
		if count := len(requirement.ReliedOnBy); count > 0 {
			label += fmt.Sprintf(" · relied on by %d", count)
		}
		card := &lspCard{markdown: markdown}
		identityLine(card, requirement.ID)
		linkLines(card, requirement)
		add(requirement.Source.Line, label, card)
	}
	for _, scenario := range index.Scenarios {
		if scenario.ID == "" || scenario.Source.Path != path {
			continue
		}
		card := &lspCard{markdown: markdown}
		identityLine(card, scenario.ID)
		add(scenario.Source.Line, scenario.ID, card)
	}
	sort.SliceStable(hints, func(i, j int) bool { return hints[i].Position.Line < hints[j].Position.Line })
	return hints
}

// inlayHint answers textDocument/inlayHint for a specification.
func (server *lspServer) inlayHint(raw json.RawMessage) ([]byte, error) {
	var params lspInlayHintParams
	if err := json.Unmarshal(raw, &params); err != nil {
		return nil, err
	}
	project, relative, lines, found := server.document(params.TextDocument.URI)
	if !found {
		return []byte("[]"), nil
	}
	markdown := slices.Contains(server.client.TextDocument.Hover.ContentFormat, "markdown")
	return json.Marshal(headingHints(project.build.index, relative, lines, params.Range.Start.Line,
		params.Range.End.Line, server.encoding, markdown))
}
