package poise

import (
	"fmt"
	"regexp"
	"strings"
)

type passage struct {
	doc, text string
	line      int
	title     string
	section   *section
	slot      int
}

type section struct {
	key    string
	titles []string
	hashes []string
}

type selection struct {
	file, paragraph string
	start, end      int
}

var (
	heading = regexp.MustCompile("^ {0,3}#{1,6}([ \t]|$)")
	opening = regexp.MustCompile("^ {0,3}(`{3,}|~{3,})")
	marker  = regexp.MustCompile(`(?s)^(.+?)\s+<!--p:([a-z][a-z0-9_-]*)-->$`)
	digest  = regexp.MustCompile("^sha256:[a-f0-9]{64}$")
)

// Same small Markdown subset as the CLI: prose paragraphs, ATX headings,
// and fenced examples. Never interpret markers inside a code fence.
func paragraphs(doc, source string) []passage {
	var result []passage
	var pending []string
	var fence string
	var first int
	var title string
	var depths []int
	titles := []string{}
	group := &section{titles: titles}
	flush := func() {
		if len(pending) > 0 {
			text := strings.TrimSpace(strings.Join(pending, "\n"))
			result = append(result, passage{doc, text, first, title, group, len(group.hashes)})
			group.hashes = append(group.hashes, hash([]byte(text)))
			pending = nil
		}
	}
	for i, line := range strings.Split(source, "\n") {
		if fence != "" {
			if closesFence(line, fence) {
				fence = ""
			}
			continue
		}
		if m := opening.FindStringSubmatch(line); m != nil {
			flush()
			fence = m[1]
			continue
		}
		if prefix := heading.FindString(line); prefix != "" {
			flush()
			title = strings.TrimSpace(line[len(prefix):])
			depth := strings.Count(prefix, "#")
			for len(depths) > 0 && depths[len(depths)-1] >= depth {
				depths = depths[:len(depths)-1]
				titles = titles[:len(titles)-1]
			}
			depths = append(depths, depth)
			titles = append(titles, title)
			group = &section{key: canonical([]any{depths, titles}), titles: append([]string{}, titles...)}
			continue
		}
		if strings.TrimSpace(line) == "" {
			flush()
			continue
		}
		if len(pending) == 0 {
			first = i + 1
		}
		pending = append(pending, line)
	}
	flush()
	return result
}

func (b *builder) document(id, file string) error {
	if err := b.add(id, "document", Location{Path: file}); err != nil {
		return err
	}
	raw, err := b.read(file)
	if err != nil {
		return err
	}
	blocks := paragraphs(id, string(raw))
	b.paragraphs[id] = blocks
	for _, p := range blocks {
		if !strings.Contains(p.text, "<!--p:") {
			continue
		}
		match := marker.FindStringSubmatch(p.text)
		if match == nil || strings.Contains(match[1], "<!--p:") {
			return fmt.Errorf("invalid marker at %s:%d", file, p.line)
		}
		if _, ok := b.markers[match[2]]; ok {
			return fmt.Errorf("duplicate marker %s", match[2])
		}
		p.text = match[1]
		b.markers[match[2]] = p
	}
	return nil
}

func (b *builder) resolve(r ruleFile) (passage, error) {
	if !digest.MatchString(r.Anchor.Paragraph) {
		return passage{}, fmt.Errorf("invalid anchor %s", r.ID)
	}
	if r.Anchor.Inline {
		p, ok := b.markers[r.ID]
		if !ok || r.Document != "" || r.Anchor.Range != nil {
			return passage{}, fmt.Errorf("invalid or missing marker %s. Missing rule ID in registered documents", r.ID)
		}
		delete(b.markers, r.ID)
		return p, nil
	}
	var hits []passage
	for _, p := range b.paragraphs[r.Document] {
		if hash([]byte(p.text)) == r.Anchor.Paragraph {
			hits = append(hits, p)
		}
	}
	if len(hits) != 1 {
		return passage{}, fmt.Errorf("expected one paragraph for %s", r.ID)
	}
	p := hits[0]
	chars := []rune(p.text)
	claim := selection{b.g.Locations[b.key(r.Document)].Path, r.Anchor.Paragraph, 0, len(chars)}
	if span := r.Anchor.Range; span != nil {
		if len(span) != 2 || span[0] < 0 || span[0] >= span[1] || span[1] > len(chars) {
			return passage{}, fmt.Errorf("invalid range for %s", r.ID)
		}
		claim.start, claim.end = span[0], span[1]
		p.text = string(chars[span[0]:span[1]])
		if strings.TrimSpace(p.text) == "" {
			return passage{}, fmt.Errorf("empty selection for %s", r.ID)
		}
	}
	if b.claims[claim] {
		return passage{}, fmt.Errorf("duplicate passage for %s", r.ID)
	}
	b.claims[claim] = true
	return p, nil
}

func (b *builder) rule(r ruleFile) error {
	p, err := b.resolve(r)
	if err != nil {
		return err
	}
	if !b.evidence[r.ID] && !b.authoring && !b.library {
		return fmt.Errorf("no evidence linked to %s. Add a check or mapped outcome", b.key(r.ID))
	}
	id := b.key(r.ID)
	file := b.g.Locations[b.key(p.doc)].Path
	b.g.Locations[id] = Location{Path: file, Name: r.Name, Line: p.line}
	review := r.Anchor.Inline && hash([]byte(p.text)) != r.Anchor.Paragraph
	b.g.Rules = append(b.g.Rules, Rule{id, file, p.text, r.Anchor.Inline, review})
	b.edge(p.doc, "defines", r.ID)
	return nil
}

func closesFence(line, fence string) bool {
	trimmed := strings.TrimLeft(line, " ")
	return len(line)-len(trimmed) <= 3 && strings.HasPrefix(trimmed, fence) &&
		strings.TrimSpace(strings.TrimLeft(trimmed, fence[:1])) == ""
}
