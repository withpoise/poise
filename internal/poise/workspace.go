package poise

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
)

// Abort unwinds a single CLI operation through its deferred cleanup handlers.
// Only expected command errors are recovered. Programmer errors still surface.
type abort struct{ err error }

func require(ok bool, message string, args ...any) {
	if !ok {
		panic(abort{fmt.Errorf(message, args...)})
	}
}

func checked(err error) {
	if err != nil {
		panic(abort{err})
	}
}
func take[T any](v T, err error) T { checked(err); return v }
func attempt[T any](fn func() T) (v T, err error) {
	defer func() {
		if cause := recover(); cause != nil {
			a, ok := cause.(abort)
			if !ok {
				panic(cause)
			}
			err = a.err
		}
	}()
	return fn(), nil
}

func decode[T any](data []byte) T {
	var v T
	checked(json.Unmarshal(data, &v))
	return v
}
func asObject(v any) object { return decode[object]([]byte(canonical(v))) }
func obj(v any) object      { m, _ := v.(object); return m }
func truth(v any) bool      { b, _ := v.(bool); return b }
func str(v any) string      { s, _ := v.(string); return s }
func number(v any) int {
	if n, ok := v.(int); ok {
		return n
	}
	n, _ := v.(float64)
	return int(n)
}
func keys[T any](m map[string]T) []string { return sorted(slices.Collect(maps.Keys(m))) }
func unique(items []string) []string      { return slices.Compact(sorted(items)) }
func pretty(v any) string {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	checked(enc.Encode(v))
	return buf.String()
}

func optional(row object, k, v string) {
	if v != "" {
		row[k] = v
	}
}

func nullable(v string) any {
	if v == "" {
		return nil
	}
	return v
}

type flags map[string][]string

func (f flags) one(k string) string {
	if len(f[k]) == 0 {
		return ""
	}
	return f[k][0]
}
func (f flags) has(k string) bool { return len(f[k]) > 0 }
func parse(args []string, spec string) flags {
	allowed := strings.Fields(spec)
	f := flags{}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if !strings.HasPrefix(arg, "--") {
			f[""] = append(f[""], arg)
			continue
		}
		name := strings.TrimPrefix(arg, "--")
		repeat := slices.Contains(allowed, name+"+")
		toggle := slices.Contains(allowed, name+"?")
		require((repeat || toggle || slices.Contains(allowed, name)) && (repeat || !f.has(name)),
			"unknown or repeated option %s", arg)
		value := "true"
		if !toggle {
			i++
			require(i < len(args) && strings.TrimSpace(args[i]) != "" && !strings.HasPrefix(args[i], "--"),
				"missing value for %s", arg)
			value = args[i]
		}
		f[name] = append(f[name], value)
	}
	require(!f.has("last") || !f.has("run"), "choose --last or --run")
	return f
}

// Client contains only explicit runtime capabilities selected by the caller.
type Client struct {
	Discover  Discovery
	Languages LanguageLookup
	Execute   Adapter
	Identity  string
	Verify    func(object) (object, error)
	Confirm   func(string, string) (string, error)
	Notify    func(object) error
	Assets    fs.FS
}

type workspace struct {
	*checkout
	Client
	dir       string
	graph     Graph
	facts     Findings
	originals map[string]string
}

func openWorkspace(dir string, client Client) *workspace {
	base := take(filepath.EvalSymlinks(take(filepath.Abs(dir))))
	root := take(os.OpenRoot(base))
	c := &checkout{root: root, files: map[string]string{}, inputs: &Inputs{}}
	return &workspace{checkout: c, dir: base, Client: client, originals: map[string]string{}}
}
func (w *workspace) close() { _ = w.root.Close() }
func (w *workspace) readFile(name string) string {
	checked(w.regular(name, false))
	data := string(take(fs.ReadFile(w.root.FS(), name)))
	if old, ok := w.originals[name]; ok {
		require(data == old, "concurrent edit to %s", name)
	}
	w.originals[name] = data
	return data
}

func (w *workspace) exists(name string) bool {
	_, err := w.root.Lstat(name)
	if os.IsNotExist(err) {
		return false
	}
	checked(err)
	return true
}

func (w *workspace) jsonFiles(dir string) []string {
	if !w.exists(dir) {
		return nil
	}
	checked(w.regular(dir, true))
	var names []string
	for _, d := range take(fs.ReadDir(w.root.FS(), dir)) {
		if strings.HasSuffix(d.Name(), ".json") {
			names = append(names, dir+"/"+d.Name())
		}
	}
	return names
}

func (w *workspace) loadGraph(overlay map[string]string) {
	w.overlay = overlay
	w.graph = take(w.load())
	w.facts = take(w.resolveSyntax(w.graph, w.Discover))
}

func (w *workspace) graphObject() object {
	if w.facts.Graph != nil {
		return w.facts.Graph
	}
	row := asObject(w.graph)
	row["evidenceKeys"] = w.inputs
	return row
}

func (w *workspace) plan(writes map[string]string) *workspace {
	next := openWorkspace(w.dir, w.Client)
	defer next.close()
	next.authoring = w.authoring
	next.loadGraph(writes)
	return next
}

func (w *workspace) reader(f flags) *reader {
	saved := take(w.savedView(ShowOptions{Run: f.one("run"), Last: f.has("last")}, w.graph, w.facts.EvidenceKey))
	r := &reader{Graph: w.graph, savedView: saved, prefix: w.config.Repo + "/", review: w.facts.Review}
	r.index()
	return r
}

func (w *workspace) replace(name, before, after string) {
	require(take(projectPathForWrite(name)) == name, "invalid path")
	info := take(w.root.Lstat(name))
	st, ok := info.Sys().(*syscall.Stat_t)
	require(ok && info.Mode().IsRegular() && st.Nlink == 1, "expected an ordinary file at %s", name)
	temp := name + "." + uniqueID("new")
	checked(w.writeNew(temp, after, info.Mode().Perm()))
	defer func() { _ = w.root.Remove(temp) }()
	checked(w.regular(name, false))
	require(string(take(fs.ReadFile(w.root.FS(), name))) == before, "concurrent edit to %s", name)
	checked(os.Rename(filepath.Join(w.dir, temp), filepath.Join(w.dir, name)))
}

func projectPathForWrite(name string) (string, error) {
	if after, ok := strings.CutPrefix(name, ".poise/"); ok {
		_, err := projectPath(after)
		return name, err
	}
	return projectPath(name)
}

// Writes are exclusive unless the caller read and retained the original.
// Roll back completed writes in reverse order without clobbering later edits.
func (w *workspace) commit(writes map[string]string) {
	for _, name := range keys(w.originals) {
		w.readFile(name)
	}
	var done []string
	defer func() {
		if cause := recover(); cause != nil {
			for _, name := range slices.Backward(done) {
				if before, ok := w.originals[name]; ok {
					w.replace(name, writes[name], before)
				} else {
					checked(w.regular(name, false))
					require(string(take(fs.ReadFile(w.root.FS(), name))) == writes[name], "concurrent edit to %s", name)
					checked(w.root.Remove(name))
				}
			}
			panic(cause)
		}
	}()
	for _, name := range keys(writes) {
		take(projectPathForWrite(name))
		if old, ok := w.originals[name]; ok {
			w.replace(name, old, writes[name])
		} else {
			if dir := path.Dir(name); dir != "." {
				checked(w.setupDirectory(dir, true))
			}
			checked(w.writeNew(name, writes[name], 0o644))
		}
		done = append(done, name)
	}
}

func stringList(v any) []string {
	if v == nil {
		return []string{}
	}
	return decode[[]string]([]byte(canonical(v)))
}

func entries(v any) []object {
	if v == nil {
		return []object{}
	}
	if s, ok := v.([]object); ok {
		return s
	}
	return decode[[]object]([]byte(canonical(v)))
}
