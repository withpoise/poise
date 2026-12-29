package poise

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"slices"
	"strings"
)

type config struct {
	Format   int
	Repo     string
	Imports  map[string]json.RawMessage
	Adapters map[string]struct {
		Version  int
		Inputs   []string
		Module   string
		Coverage struct{ Roots []string }
	}
}

type inventory struct {
	Targets map[string][]string `json:"targets"`
	Files   map[string]string   `json:"files"`
	Digest  string              `json:"digest,omitempty"`
}

type checkout struct {
	root       *os.Root
	config     config
	files      map[string]string
	inputs     *Inputs
	raw        map[string]object
	draft      *linkDraft
	overlay    map[string]string
	authoring  bool
	evidenceID string
	library    bool
	imported   map[string]foreign
}

func hash(data []byte) string { return fmt.Sprintf("sha256:%x", sha256.Sum256(data)) }

// Validate every path component. os.Root also confines reads during a rename.
func (c *checkout) regular(name string, dir bool) error {
	if !fs.ValidPath(name) || name == "." || strings.Contains(name, "\\") {
		return fmt.Errorf("invalid project path %q", name)
	}
	for p := name; p != "."; p = path.Dir(p) {
		info, err := c.root.Lstat(p)
		if err != nil {
			return err
		}
		if (dir && !info.IsDir()) || (!dir && !info.Mode().IsRegular()) {
			return fmt.Errorf("unexpected file type at %s", p)
		}
		dir = true
	}
	return nil
}

func (c *checkout) read(name string) ([]byte, error) {
	if data, ok := c.overlay[name]; ok {
		data = strings.ReplaceAll(data, "\r\n", "\n")
		c.files[name] = hash([]byte(data))
		return []byte(data), nil
	}
	if c.draft != nil && name == c.draft.Path {
		return []byte(c.draft.edited), nil
	}
	if err := c.regular(name, false); err != nil {
		return nil, err
	}
	data, err := fs.ReadFile(c.root.FS(), name)
	if err != nil {
		return nil, err
	}
	data = bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n"))
	sum := hash(data)
	if prior, ok := c.files[name]; ok && prior != sum {
		return nil, fmt.Errorf("file changed while reading %s", name)
	}
	c.files[name] = sum
	return data, nil
}

func (c *checkout) decode(name string, out any) error {
	data, err := c.read(name)
	if err != nil {
		return err
	}
	if err = json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	if c.raw != nil {
		var row object
		if err = json.Unmarshal(data, &row); err != nil {
			return err
		}
		c.raw[name] = row
	}
	return nil
}

func declarations[T any](c *checkout, folder string) ([]T, error) {
	dir := ".poise/" + folder
	names := map[string]bool{}
	for file := range c.overlay {
		if path.Dir(file) == dir {
			names[path.Base(file)] = true
		}
	}
	if err := c.regular(dir, true); err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
	} else {
		entries, err := fs.ReadDir(c.root.FS(), dir)
		if err != nil {
			return nil, err
		}
		for _, entry := range entries {
			names[entry.Name()] = true
		}
	}
	var rows []T
	for _, name := range slices.Sorted(maps.Keys(names)) {
		if !strings.HasSuffix(name, ".json") {
			continue
		}
		var row T
		if err := c.decode(dir+"/"+name, &row); err != nil {
			return nil, err
		}
		if screen, ok := any(row).(screenFile); ok && name != screen.ID+".json" {
			return nil, fmt.Errorf("screen ID does not match %s", name)
		}
		rows = append(rows, row)
	}
	return rows, nil
}

func ignored(name string) bool {
	switch name {
	case "node_modules", ".git", ".poise", ".local", "dist", "build", ".vitest", "coverage", ".next", "vendor":
		return true
	}
	return false
}

func (c *checkout) watch(root string, files map[string]string) error {
	if err := c.regular(root, true); err != nil {
		return err
	}
	if slices.ContainsFunc(strings.Split(root, "/"), ignored) {
		return fmt.Errorf("invalid coverage root %s", root)
	}
	return fs.WalkDir(c.root.FS(), root, func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if ignored(d.Name()) {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		if !d.Type().IsRegular() || strings.Contains(name, "\\") {
			return fmt.Errorf("invalid coverage source %s", name)
		}
		raw, err := fs.ReadFile(c.root.FS(), name)
		if err != nil {
			return err
		}
		files[name] = hash(raw)
		return nil
	})
}

// Match inspect.mjs format 1. Declared text normalizes CRLF. Watched
// implementation files use raw bytes. Preserve JS object field order.
func (c *checkout) snapshot(journeys []Journey) (string, error) {
	pairs := make([][2]string, 0, len(c.files))
	for _, name := range slices.Sorted(maps.Keys(c.files)) {
		pairs = append(pairs, [2]string{name, c.files[name]})
	}
	inv := inventory{Targets: map[string][]string{}, Files: map[string]string{}}
	roots := map[string]bool{}
	for _, j := range journeys {
		dirs := slices.Clone(c.config.Adapters[j.Test.Runner].Coverage.Roots)
		if len(dirs) == 0 {
			continue
		}
		slices.Sort(dirs)
		inv.Targets[j.Key] = dirs
		for _, dir := range dirs {
			roots[dir] = true
		}
	}
	var value any = pairs
	if len(roots) > 0 {
		if c.inputs != nil {
			c.inputs.Watched = &inv
		}
		for _, root := range slices.Sorted(maps.Keys(roots)) {
			if err := c.watch(root, inv.Files); err != nil {
				return "", err
			}
		}
		value = []any{pairs, inv}
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(value); err != nil {
		return "", err
	}
	return hash(bytes.TrimSuffix(buf.Bytes(), []byte("\n"))), nil
}

// LastEvidence loads the local report with the same path rules as Inspect.
func LastEvidence(dir string) (Evidence, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return Evidence{}, err
	}
	defer func() { _ = root.Close() }()
	c := checkout{root: root, files: map[string]string{}}
	var e Evidence
	err = c.decode(".poise/.local/last-check.json", &e)
	return e, err
}

// Inspect reads one checkout. Symbol and test selectors are declarations;
// resolving language-specific syntax remains the runner's responsibility.
func Inspect(dir string) (Graph, error) {
	return inspect(dir, nil)
}

func inspect(dir string, inputs *Inputs) (Graph, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return Graph{}, err
	}
	defer func() { _ = root.Close() }()
	c := checkout{root: root, files: map[string]string{}, inputs: inputs}
	return c.load()
}

func (c *checkout) load() (Graph, error) {
	if c.inputs != nil {
		c.raw = map[string]object{}
	}
	if err := c.decode(".poise/config.json", &c.config); err != nil {
		return Graph{}, err
	}
	if c.config.Format != 1 || !identifier.MatchString(c.config.Repo) || !c.library && len(c.config.Imports) != 0 {
		return Graph{}, fmt.Errorf("expected a format 1 project without imports")
	}
	for _, name := range slices.Sorted(maps.Keys(c.config.Adapters)) {
		a := c.config.Adapters[name]
		if name != "playwright" && (a.Version != 1 || a.Module != ".poise/adapters/"+name+".mjs") {
			return Graph{}, fmt.Errorf("invalid adapter %s", name)
		}
		inputs := slices.Clone(a.Inputs)
		if a.Module != "" {
			inputs = append(inputs, a.Module)
		}
		for _, file := range inputs {
			if _, err := c.read(file); err != nil {
				return Graph{}, err
			}
		}
	}
	return c.graph()
}
