package stele

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	languageSourceBuiltIn    = "built-in"
	languageSourceConfigured = "configured"
)

// languageAdapter is one enabled adapter of a project: its identity, where it
// comes from, the digest of its artifact, the extensions it handles, and how
// to start it.
type languageAdapter struct {
	identity   LanguageAdapterIdentity
	source     string
	artifact   string
	languages  []LanguageDescription
	extensions []string
	// node is the Node.js version range a built-in adapter needs, or "".
	node string
	// builtIn is the embedded adapter; command is a configured one's.
	builtIn *builtInLanguageAdapter
	command []string
}

// languageSet is the enabled adapters of a project, by name, and the adapter
// of every handled extension.
type languageSet struct {
	adapters    []*languageAdapter
	byExtension map[string]*languageAdapter
}

// adapterFor returns the adapter that handles a file, or nil.
func (set languageSet) adapterFor(path string) *languageAdapter {
	return set.byExtension[strings.ToLower(filepath.Ext(path))]
}

// handles reports whether an enabled adapter handles a file.
func (set languageSet) handles(path string) bool {
	return set.adapterFor(path) != nil
}

// describeMemo keeps the description of a configured adapter for its
// command, project, and artifact, so a command describes it once.
var describeMemo sync.Map

// resolveLanguageAdapters reads the languages object and returns the enabled
// adapters: the built-in adapters, replaced, narrowed, or turned off by their
// entries, and the configured additions, described through the protocol.
//
// @implements req.languageadapters.74c16777e2e5
// @implements req.languageadapters.32cb563d3fc1
func resolveLanguageAdapters(repo repoFiles, root string) (languageSet, error) {
	config, err := readConfigFrom(repo, root)
	if err != nil {
		return languageSet{}, err
	}
	configs, err := parseLanguagesConfig(config.Languages)
	if err != nil {
		return languageSet{}, err
	}
	builtIn := builtInLanguageAdapters()
	set := languageSet{byExtension: map[string]*languageAdapter{}}
	for _, name := range languageAdapterNames(builtIn, configs) {
		entry := configs[name]
		if !entry.enabled() {
			continue
		}
		adapter := builtInAdapter(builtIn[name])
		if entry.Command != nil && inertRoot(root) {
			continue
		}
		if entry.Command != nil {
			if adapter, err = configuredAdapter(repo, root, name, entry.Command); err != nil {
				return languageSet{}, err
			}
		}
		if err := set.add(adapter, entry.Extensions); err != nil {
			return languageSet{}, err
		}
	}
	return set, nil
}

// languageAdapterNames lists the built-in and the configured adapter names,
// sorted.
func languageAdapterNames(builtIn map[string]builtInLanguageAdapter,
	configs map[string]LanguageAdapterConfig,
) []string {
	names := slices.Collect(maps.Keys(builtIn))
	for name := range configs {
		if _, known := builtIn[name]; !known {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return names
}

// add narrows an adapter to its entry's extensions and routes them to it,
// refusing an extension another adapter already handles.
func (set *languageSet) add(adapter *languageAdapter, extensions []string) error {
	if err := adapter.narrow(extensions); err != nil {
		return err
	}
	for _, extension := range adapter.extensions {
		if other, taken := set.byExtension[extension]; taken {
			return fmt.Errorf("the language adapters %s and %s both handle %s; narrow one with \"extensions\" "+
				"or turn one off in the languages of stele.config.json", other.identity.Name, adapter.identity.Name,
				extension)
		}
		set.byExtension[extension] = adapter
	}
	set.adapters = append(set.adapters, adapter)
	return nil
}

// builtInAdapter is the embedded adapter as the pin describes it.
func builtInAdapter(builtIn builtInLanguageAdapter) *languageAdapter {
	adapter := &languageAdapter{
		identity:  LanguageAdapterIdentity{Name: builtIn.manifest.Name, Version: builtIn.manifest.Version},
		source:    languageSourceBuiltIn,
		artifact:  builtIn.executable.Sha256,
		languages: builtIn.manifest.Languages,
		builtIn:   &builtIn,
	}
	if builtIn.manifest.Runtime != nil {
		adapter.node = builtIn.manifest.Runtime.Node
	}
	return adapter
}

// configuredAdapter describes a configured command and checks that it names
// the adapter of its entry.
func configuredAdapter(repo repoFiles, root, name string, command []string) (*languageAdapter, error) {
	resolved := resolveLanguageCommand(root, command)
	artifact := languageArtifactDigest(repo, root, command)
	key := strings.Join(append([]string{root, artifact}, resolved...), "\x00")
	describe, cached := describeMemo.Load(key)
	if !cached {
		exchange, err := execLanguageAdapter(root, resolved,
			fmt.Appendf(nil, `{"protocolVersion":%d,"operation":"describe"}`, languageProtocolVersion),
			languageDefaultTimeout)
		if err != nil {
			return nil, fmt.Errorf("the language adapter %s could not be started: %w", name, err)
		}
		if problem := exchangeProblem(exchange, 0, languageDefaultTimeout); problem != "" {
			return nil, fmt.Errorf("the language adapter %s could not be described: %s", name, problem)
		}
		decoded, problems := decodeLanguageDescribe(exchange.stdout)
		if len(problems) > 0 {
			return nil, fmt.Errorf("the language adapter %s has an invalid description: %s", name,
				strings.Join(problems, "; "))
		}
		describe = decoded
		describeMemo.Store(key, describe)
	}
	description, _ := describe.(LanguageDescribeResponse)
	if description.Adapter.Name != name {
		return nil, fmt.Errorf("the languages entry %s starts an adapter that describes itself as %s", name,
			description.Adapter.Name)
	}
	return &languageAdapter{
		identity: description.Adapter, source: languageSourceConfigured, artifact: artifact,
		languages: description.Languages, command: resolved,
	}, nil
}

// narrow sets the extensions the adapter handles: those it describes, or
// only those of its entry, each of which it must describe.
func (adapter *languageAdapter) narrow(extensions []string) error {
	described := make([]string, 0)
	for _, language := range adapter.languages {
		described = append(described, language.Extensions...)
	}
	for _, extension := range extensions {
		if !slices.Contains(described, extension) {
			return fmt.Errorf("the languages entry %s narrows the adapter to %s, which it does not describe; "+
				"it describes %s", adapter.identity.Name, extension, strings.Join(described, ", "))
		}
	}
	adapter.extensions = choose2(extensions != nil, extensions, described)
	slices.Sort(adapter.extensions)
	return nil
}

func choose2[T any](condition bool, yes, no T) T {
	if condition {
		return yes
	}
	return no
}

// resolveLanguageCommand resolves a configured program with a slash against
// the project root; other programs are looked up on PATH when started.
func resolveLanguageCommand(root string, command []string) []string {
	resolved := slices.Clone(command)
	if strings.Contains(resolved[0], "/") && !filepath.IsAbs(resolved[0]) {
		resolved[0] = filepath.Join(root, filepath.FromSlash(resolved[0]))
	}
	return resolved
}

// languageArtifactDigest identifies a configured adapter: the SHA-256 of its
// command's canonical JSON followed by the content of every element of the
// command that names a regular file inside the project root.
//
// @implements req.languageadapters.1c9e7e6da7a2 Identify a configured adapter by its command and project files
func languageArtifactDigest(repo repoFiles, root string, command []string) string {
	canonical, _ := json.Marshal(command)
	content := slices.Clone(canonical)
	for _, element := range command {
		path := element
		if !filepath.IsAbs(path) {
			path = filepath.Join(root, filepath.FromSlash(path))
		}
		if !pathWithin(root, path) || !repo.isFile(path) {
			continue
		}
		file, err := repo.readFile(path)
		if err == nil {
			content = append(content, file...)
		}
	}
	return sha256Hex(content)
}

// start returns the command that runs the adapter: a configured command as
// written, and a built-in adapter extracted from the embedded files, with
// Node.js when it needs it.
func (adapter *languageAdapter) start() ([]string, error) {
	if adapter.builtIn == nil {
		return adapter.command, nil
	}
	executable, err := adapter.builtIn.extract()
	if err != nil {
		return nil, err
	}
	if adapter.node != "" {
		return []string{"node", executable}, nil
	}
	return []string{executable}, nil
}

// failure explains an adapter that could not answer, naming Node.js when the
// adapter needs it.
func (adapter *languageAdapter) failure(problem string) error {
	message := fmt.Sprintf("the language adapter %s %s failed: %s", adapter.identity.Name,
		adapter.identity.Version, problem)
	if adapter.node != "" {
		message += fmt.Sprintf("; %s needs Node.js %s on PATH", adapter.identity.Name, adapter.node)
	}
	return errors.New(message)
}

// execLanguageAdapter runs an adapter command once from a directory with the
// request on standard input, and stops it after timeout when timeout is
// positive. It returns an error only when the command could not be started.
// Tests replace it to count the launches at the process boundary.
var execLanguageAdapter = func(directory string, command []string, input []byte, timeout time.Duration) (
	languageExchange, error,
) {
	ctx, cancel := context.Background(), context.CancelFunc(func() {})
	if timeout > 0 {
		ctx, cancel = context.WithTimeout(ctx, timeout)
	}
	defer cancel()
	process := exec.CommandContext(ctx, command[0], command[1:]...)
	process.Dir = directory
	process.WaitDelay = time.Second
	var stdout, stderr bytes.Buffer
	process.Stdin, process.Stdout, process.Stderr = bytes.NewReader(input), &stdout, &stderr
	err := process.Run()
	exchange := languageExchange{stdout: stdout.Bytes(), stderr: stderr.Bytes(), timedOut: ctx.Err() != nil}
	var exit *exec.ExitError
	switch {
	case exchange.timedOut:
		return exchange, nil
	case errors.As(err, &exit):
		exchange.exitCode = exit.ExitCode()
		return exchange, nil
	case err != nil:
		return exchange, err
	}
	return exchange, nil
}
