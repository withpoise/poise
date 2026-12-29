package poise

import (
	"context"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"
)

// A revision is either the open checkout or the ordinary files at a pinned
// commit. Read blobs directly, without filters, submodules or a checkout.
type revision struct {
	w      *workspace
	commit string
	files  map[string]string
	cache  map[string]string
}

var gitOID = regexp.MustCompile("^[0-9a-f]{40}([0-9a-f]{24})?$")

func (w *workspace) git(args ...string) string {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = w.dir
	cmd.Env = append(os.Environ(), "GIT_NO_REPLACE_OBJECTS=1", "GIT_TERMINAL_PROMPT=0")
	return string(take(cmd.Output()))
}

func (w *workspace) revision(ref string) *revision {
	v := &revision{w: w, commit: "directory", cache: map[string]string{}}
	if ref == "" {
		return v
	}
	v.commit = strings.TrimSpace(w.git("rev-parse", "--verify", "--end-of-options", ref+"^{commit}"))
	require(gitOID.MatchString(v.commit), "invalid Git revision")
	v.files = map[string]string{}
	for line := range strings.SplitSeq(w.git("ls-tree", "-rz", v.commit, "--", "."), "\x00") {
		header, name, ok := strings.Cut(line, "\t")
		if !ok {
			continue
		}
		parts := strings.Fields(header)
		if len(parts) == 3 && parts[1] == "blob" && strings.HasPrefix(parts[0], "100") && gitOID.MatchString(parts[2]) {
			v.files[name] = parts[2]
		}
	}
	return v
}

func (v *revision) read(name string) string {
	if data, ok := v.cache[name]; ok {
		return data
	}
	var raw string
	if v.files != nil {
		require(v.files[name] != "", "missing regular file at base: %s", name)
		raw = v.w.git("cat-file", "blob", v.files[name])
	} else {
		raw = v.w.readFile(name)
	}
	v.cache[name] = strings.ReplaceAll(raw, "\r\n", "\n")
	return v.cache[name]
}

func (v *revision) list(dir string) []string {
	if v.files == nil {
		return v.w.jsonFiles(dir)
	}
	var files []string
	for _, f := range keys(v.files) {
		if path.Dir(f) == dir && strings.HasSuffix(f, ".json") {
			files = append(files, f)
		}
	}
	return files
}

func (v *revision) rows(dir string) map[string]object {
	rows := map[string]object{}
	for _, file := range v.list(".poise/" + dir) {
		row := decode[object]([]byte(v.read(file)))
		require(row != nil, "invalid declaration %s", file)
		rows[file] = row
	}
	return rows
}

func (v *revision) repo() string {
	id := field(decode[object]([]byte(v.read(configPath))), "repo")
	require(identifier.MatchString(id), "invalid project ID")
	return id
}

var sourceFile = regexp.MustCompile(`\.(?:[cm]?[jt]s|tsx|go)$`)

func (v *revision) codeFiles() []string {
	var files []string
	if v.files != nil {
		for _, file := range keys(v.files) {
			if sourceFile.MatchString(file) && !skipPath(file) {
				files = append(files, file)
			}
		}
		return files
	}
	checked(fs.WalkDir(v.w.root.FS(), ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && ignored(d.Name()) {
			return fs.SkipDir
		}
		if d.Type().IsRegular() && sourceFile.MatchString(name) {
			files = append(files, name)
		}
		return nil
	}))
	return files
}

func skipPath(name string) bool { return slices.ContainsFunc(strings.Split(name, "/"), ignored) }
