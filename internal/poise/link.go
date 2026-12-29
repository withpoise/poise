package poise

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
)

type LinkOptions struct {
	File        string
	Line        int
	ID          string
	DryRun      bool
	Code, Tests []string
	Discover    Discovery
}

type LinkResult struct {
	ID          string   `json:"id"`
	Path        string   `json:"path"`
	Line        int      `json:"line"`
	Code        string   `json:"code"`
	Test        string   `json:"test"`
	Codes       []string `json:"codes"`
	Tests       []string `json:"tests"`
	DryRun      bool     `json:"dryRun"`
	Sidecar     string   `json:"sidecar,omitempty"`
	MarkerAdded *bool    `json:"markerAdded,omitempty"`
	Unchanged   bool     `json:"unchanged,omitempty"`
}

type linkDraft struct {
	LinkResult
	original, edited, content string
	group                     links
	block                     passage
	marked                    bool
	code, tests               []Target
}

func uniqueID(prefix string) string {
	var buf [6]byte
	_, _ = rand.Read(buf[:])
	return fmt.Sprintf("%s_%x", prefix, buf)
}

var unsafePart = regexp.MustCompile(`(?i)(^|/)(\.git|\.poise|node_modules)(/|$)|[\\\x00-\x1f]`)

func projectPath(name string) (string, error) {
	name = strings.TrimPrefix(name, "./")
	if !fs.ValidPath(name) || name == "." || unsafePart.MatchString(name) {
		return "", fmt.Errorf("choose a relative path inside the project")
	}
	return name, nil
}

func (c *checkout) paragraph(opt LinkOptions) (*linkDraft, error) {
	name, err := projectPath(opt.File)
	if err != nil {
		return nil, err
	}
	switch strings.ToLower(path.Ext(name)) {
	case ".md", ".mdx", ".mdown", ".markdown":
	default:
		return nil, fmt.Errorf("choose a Markdown document")
	}
	data, err := c.read(name)
	if err != nil {
		return nil, fmt.Errorf("unresolved or indirect path %s: %w", name, err)
	}
	d := &linkDraft{original: string(data)}
	d.LinkResult = LinkResult{Path: name, DryRun: opt.DryRun, ID: opt.ID}
	for _, p := range paragraphs("", d.original) {
		if p.line <= opt.Line && opt.Line <= p.line+strings.Count(p.text, "\n") {
			d.block, d.Line = p, p.line
			return d, d.prepare()
		}
	}
	return nil, fmt.Errorf("choose a line inside a prose paragraph, outside headings and code fences")
}

func (d *linkDraft) prepare() error {
	lines := strings.Split(d.original, "\n")
	start := lines[d.Line-1]
	if strings.HasPrefix(start, "    ") || strings.HasPrefix(start, "\t") {
		return fmt.Errorf("choose a prose paragraph outside indented code")
	}
	end := d.Line - 1 + strings.Count(d.block.text, "\n")
	if m := marker.FindStringSubmatch(d.block.text); m != nil {
		if d.ID != "" && d.ID != m[2] {
			return fmt.Errorf("this paragraph already has ID %s", m[2])
		}
		d.ID, d.block.text, d.marked = m[2], m[1], true
	}
	if strings.TrimSpace(d.block.text) == "" || strings.Contains(d.block.text, "<!--p:") {
		return fmt.Errorf("expected one nonempty rule per paragraph")
	}
	if d.ID == "" {
		d.ID = uniqueID("r")
	}
	if len(d.ID) > 63 || !identifier.MatchString(d.ID) {
		return fmt.Errorf("use a lowercase ID starting with a letter, up to 63 letters, digits, hyphens or underscores")
	}
	if !d.marked {
		line := lines[end]
		at := len(strings.TrimRight(line, " \t"))
		lines[end] = line[:at] + " <!--p:" + d.ID + "-->" + line[at:]
	}
	d.edited = strings.Join(lines, "\n")
	return nil
}

func pick(rows []Candidate, arg, kind string) (Target, error) {
	file, name, _ := strings.Cut(strings.TrimPrefix(arg, "./"), "#")
	var hits []Target
	var names []string
	for _, row := range rows {
		if row.Path != file || row.Kind != kind || row.Runner == "playwright" {
			continue
		}
		names = append(names, row.Name)
		if name == "" || row.Name == name {
			hits = append(hits, row.Target)
		}
	}
	if len(hits) == 1 {
		return hits[0], nil
	}
	if kind == "symbol" {
		kind = "exported function or class"
	}
	hint := "Use a named declaration."
	if len(names) > 0 {
		hint = "Choose one with # followed by its exact name. Found " + strings.Join(names, ", ") + "."
	}
	if name != "" {
		file += " named " + name
	}
	return Target{}, errors.New("Expected one " + kind + " in " + file + ". " + hint)
}

func targets(rows []Candidate, args []string, kind string) ([]Target, []string, error) {
	var selected []Target
	var specs []string
	for _, arg := range args {
		t, err := pick(rows, arg, kind)
		if err != nil {
			return nil, nil, err
		}
		spec := t.Path + "#" + t.Name
		if slices.Contains(specs, spec) {
			return nil, nil, errors.New("do not repeat a target")
		}
		selected = append(selected, t)
		specs = append(specs, spec)
	}
	if len(selected) == 0 {
		return nil, nil, fmt.Errorf("expected at least one %s", kind)
	}
	return selected, specs, nil
}

func (d *linkDraft) resolve(rows []Candidate, opt LinkOptions) error {
	var err error
	d.code, d.Codes, err = targets(rows, opt.Code, "symbol")
	if err != nil {
		return err
	}
	d.tests, d.Tests, err = targets(rows, opt.Tests, "test")
	if err != nil {
		return err
	}
	d.Code, d.Test = d.Codes[0], d.Tests[0]
	return nil
}

func (d *linkDraft) matches(groups []links) bool {
	symbols := map[string]string{}
	var tests, codes []string
	for _, group := range groups {
		for _, s := range group.Symbols {
			symbols[s.ID] = s.Path + "#" + s.Export
		}
		for _, check := range group.Checks {
			if check.Rule == d.ID {
				tests = append(tests, canonical(check.Test))
			}
		}
	}
	for _, group := range groups {
		for _, impl := range group.Implements {
			if impl.Rule == d.ID {
				codes = append(codes, symbols[impl.Symbol])
			}
		}
	}
	var wanted []string
	for _, t := range d.tests {
		wanted = append(wanted, canonical(t))
	}
	return d.marked && slices.Equal(sorted(codes), sorted(slices.Clone(d.Codes))) &&
		slices.Equal(sorted(tests), sorted(wanted))
}

func (d *linkDraft) compose(groups []links) error {
	known := false
	for _, group := range groups {
		for _, doc := range group.Documents {
			known = known || doc.Path == d.Path
		}
		for _, rule := range group.Rules {
			if rule.ID == d.ID {
				if !d.matches(groups) {
					return fmt.Errorf("ID %s is already in use. Existing links were left unchanged", d.ID)
				}
				d.Unchanged = true
				return nil
			}
		}
	}
	title := d.block.title
	if title == "" {
		title = d.ID
	}

	rule := ruleFile{ID: d.ID, Name: title}
	rule.Anchor.Inline = true
	rule.Anchor.Paragraph = hash([]byte(d.block.text))
	d.group.Rules = []ruleFile{rule}
	if !known {
		d.group.Documents = []docLink{{uniqueID("doc"), d.Path}}
	}
	for _, t := range d.code {
		id := uniqueID("fn")
		d.group.Symbols = append(d.group.Symbols, symbolLink{id, t.Path, t.Name})
		d.group.Implements = append(d.group.Implements, implementation{d.ID, id})
	}
	for _, t := range d.tests {
		d.group.Checks = append(d.group.Checks, testLink{uniqueID("test"), d.ID, true, t})
	}
	added := !d.marked
	d.MarkerAdded = &added
	d.Sidecar = ".poise/links/" + d.ID + ".json"
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(d.group); err != nil {
		return err
	}
	d.content = buf.String()
	return nil
}

func (c *checkout) validateDraft(d *linkDraft, discover Discovery) error {
	var overlay map[string]string
	if !d.Unchanged {
		if _, err := c.root.Lstat(d.Sidecar); !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("refusing to overwrite %s", d.Sidecar)
		}
		c.draft = d
		c.files[d.Path], c.files[d.Sidecar] = hash([]byte(d.edited)), hash([]byte(d.content))
		overlay = map[string]string{d.Path: d.edited, d.Sidecar: d.content}
	}
	g, err := c.load()
	c.draft = nil
	c.files[d.Path] = hash([]byte(d.original))
	if err != nil {
		return err
	}
	loc := g.Locations[c.config.Repo+"/"+d.ID]
	if loc.Path != d.Path || loc.Line != d.Line {
		return fmt.Errorf("this marker is outside its registered document")
	}
	if discover != nil {
		project := checkout{root: c.root, files: map[string]string{}, inputs: &Inputs{}, overlay: overlay}
		projected, e := project.load()
		if e != nil {
			return e
		}
		_, err = project.resolveSyntax(projected, discover)
		return err
	}
	return c.locateGo(g)
}

// Link validates the projected checkout before creating either file. An
// identical relink never updates the original accepted paragraph hash.
func Link(dir string, opt LinkOptions) (LinkResult, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return LinkResult{}, err
	}
	defer func() { _ = root.Close() }()
	c := checkout{root: root, files: map[string]string{}}
	if err = c.regular(configPath, false); err != nil {
		return LinkResult{}, fmt.Errorf("run poise init in this project first: %w", err)
	}
	groups, err := declarations[links](&c, "links")
	if err != nil {
		return LinkResult{}, err
	}
	d, err := c.paragraph(opt)
	if err != nil {
		return LinkResult{}, err
	}
	rows, err := c.candidates(slices.Concat(opt.Code, opt.Tests), opt.Discover)
	if err != nil {
		return LinkResult{}, err
	}
	if err = d.resolve(rows, opt); err != nil {
		return LinkResult{}, err
	}
	if err = d.compose(groups); err != nil {
		return LinkResult{}, err
	}
	if err = c.validateDraft(d, opt.Discover); err != nil {
		return LinkResult{}, err
	}
	if !d.DryRun && !d.Unchanged {
		err = c.commitDraft(d)
	}
	return d.LinkResult, err
}

func (c *checkout) writeNew(name, body string, mode fs.FileMode) error {
	f, err := c.root.OpenFile(name, os.O_CREATE|os.O_WRONLY|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	_, err = f.WriteString(body)
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		_ = c.root.Remove(name)
	}
	return err
}

func (c *checkout) commitDraft(d *linkDraft) error {
	if err := c.setupDirectory(".poise/links", true); err != nil {
		return err
	}
	info, err := c.root.Lstat(d.Path)
	if err != nil {
		return err
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !info.Mode().IsRegular() || !ok || stat.Nlink != 1 {
		return fmt.Errorf("choose a regular file without hard links")
	}
	tmp := d.Path + ".poise-" + uniqueID("tmp")
	if !d.marked {
		if err = c.stageDocument(d, tmp, info.Mode().Perm()); err != nil {
			return err
		}
		defer func() { _ = c.root.Remove(tmp) }()
	}
	for file := range c.files {
		if file == d.Sidecar {
			continue
		}
		if _, err = c.read(file); err != nil {
			return err
		}
	}
	if err = c.writeNew(d.Sidecar, d.content, 0o644); err != nil {
		return err
	}
	if d.marked {
		return nil
	}
	base := c.root.Name()
	if err = os.Rename(filepath.Join(base, tmp), filepath.Join(base, d.Path)); err != nil {
		_ = c.root.Remove(d.Sidecar)
	}
	return err
}

func (c *checkout) stageDocument(d *linkDraft, tmp string, mode fs.FileMode) error {
	raw, e := fs.ReadFile(c.root.FS(), d.Path)
	if e != nil {
		return e
	}
	text := d.edited
	if strings.ReplaceAll(string(raw), "\r\n", "\n") != d.original {
		return fmt.Errorf("document changed during linking")
	}
	if bytes.Contains(raw, []byte("\r\n")) {
		// Preserve the original endings even in mixed LF/CRLF documents.
		lines := strings.Split(string(raw), "\n")
		end := d.Line - 1 + strings.Count(d.block.text, "\n")
		updated := strings.Split(text, "\n")[end]
		if strings.HasSuffix(lines[end], "\r") {
			updated += "\r"
		}
		lines[end] = updated
		text = strings.Join(lines, "\n")
	}
	return c.writeNew(tmp, text, mode)
}
