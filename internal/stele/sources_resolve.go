package stele

import (
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"sort"
	"strings"
)

// Holders of a source reference.
const (
	sourceHolderRequirement = "requirement"
	sourceHolderScenario    = "scenario"
	sourceHolderChange      = "change"
)

// sourceUse is one reference in use, with what holds it: a requirement or
// scenario by ID, or a change by ID, in the current specifications, an
// active change, or an archived change.
type sourceUse struct {
	reference SourceRef
	kind      string
	id        string
	// scope is "specs", an active change's ID, or an archived change's
	// folder, and archived tells which.
	scope    string
	archived bool
}

// sourceUses lists every reference in use: those of the current
// specifications, of every active change's delta specs and proposal, and of
// every archived change's proposal. A specification that cannot be parsed
// contributes nothing; verification reports it.
func sourceUses(root string, base verificationScope) []sourceUse {
	uses := make([]sourceUse, 0)
	specs := base
	specs.currentSpecs, specs.changeID = true, ""
	if parsed, err := specs.spec().ParseSpecs(root, specs); err == nil {
		uses = append(uses, itemSourceUses(parsed, "specs")...)
	}
	changes := base.spec().Changes(root)
	slices.Sort(changes)
	for _, id := range changes {
		change := base
		change.currentSpecs, change.changeID = false, id
		references, _ := readChangeSources(root, change)
		uses = append(uses, changeSourceUses(references, id, id, false)...)
		if parsed, err := change.spec().ParseSpecs(root, change); err == nil {
			uses = append(uses, itemSourceUses(parsed, id)...)
		}
	}
	for _, folder := range archiveFolders(base.files(), root) {
		content, err := base.files().readFile(filepath.Join(root, "openspec", "changes", "archive", folder.name,
			"proposal.md"))
		if err != nil {
			continue
		}
		references, _ := proposalSources(string(content), "")
		uses = append(uses, changeSourceUses(references, folder.change, folder.name, true)...)
	}
	return uses
}

// itemSourceUses lists the references of parsed requirements and scenarios.
func itemSourceUses(parsed ParsedSpecs, scope string) []sourceUse {
	uses := make([]sourceUse, 0)
	for _, requirement := range parsed.Requirements {
		for _, reference := range requirement.Sources {
			uses = append(uses, sourceUse{
				reference: reference, kind: sourceHolderRequirement, id: requirement.ID, scope: scope,
			})
		}
		for _, scenario := range requirement.Scenarios {
			for _, reference := range scenario.Sources {
				uses = append(uses, sourceUse{
					reference: reference, kind: sourceHolderScenario, id: scenario.ID, scope: scope,
				})
			}
		}
	}
	return uses
}

// changeSourceUses lists the change-level references of one change.
func changeSourceUses(references []SourceRef, id, scope string, archived bool) []sourceUse {
	uses := make([]sourceUse, 0, len(references))
	for _, reference := range references {
		uses = append(uses, sourceUse{
			reference: reference, kind: sourceHolderChange, id: id, scope: scope, archived: archived,
		})
	}
	return uses
}

// archiveFolder is one archive folder: its name, the change it archived,
// and its date.
type archiveFolder struct {
	name, change, date string
}

// archiveFolders lists the archive folders in ascending name order, which is
// date and then change ID.
func archiveFolders(files repoFiles, root string) []archiveFolder {
	_, directories := files.children(filepath.Join(root, "openspec", "changes", "archive"))
	folders := make([]archiveFolder, 0, len(directories))
	for _, name := range directories {
		if match := archivedChangePattern.FindStringSubmatch(name); match != nil {
			folders = append(folders, archiveFolder{name: name, change: match[2], date: match[1]})
		}
	}
	sort.Slice(folders, func(left, right int) bool { return folders[left].name < folders[right].name })
	return folders
}

// SourceKey names one source and locator in a command's result.
type SourceKey struct {
	Source  string `json:"source"`
	Locator string `json:"locator"`
}

// SourceProblem is a reference a command could not resolve, and why.
type SourceProblem struct {
	Source  string `json:"source"`
	Locator string `json:"locator,omitempty"`
	Problem string `json:"problem"`
}

// SourceCommandResult is what a sources command did to the lock.
type SourceCommandResult struct {
	SchemaVersion int             `json:"schemaVersion"`
	Command       string          `json:"command"`
	Added         []SourceKey     `json:"added"`
	Removed       []SourceKey     `json:"removed"`
	Updated       []SourceKey     `json:"updated"`
	Drifted       []SourceKey     `json:"drifted"`
	NeedsRecord   []SourceKey     `json:"needsRecord"`
	Unresolved    []SourceProblem `json:"unresolved"`
	Passed        bool            `json:"passed"`
}

func newSourceCommandResult(command string) SourceCommandResult {
	return SourceCommandResult{
		SchemaVersion: 1, Command: command, Added: []SourceKey{}, Removed: []SourceKey{}, Updated: []SourceKey{},
		Drifted: []SourceKey{}, NeedsRecord: []SourceKey{}, Unresolved: []SourceProblem{},
	}
}

// sourceWorkspace is the loaded state a sources command works on.
type sourceWorkspace struct {
	root     string
	registry *sourceRegistry
	lock     SourceLock
	// original is the lock as read, to write only what changed.
	original []byte
	uses     []sourceUse
}

// loadSourceWorkspace reads the configuration, the lock, and the references
// in use.
func loadSourceWorkspace(root string) (*sourceWorkspace, error) {
	config, err := readConfig(root)
	if err != nil {
		return nil, err
	}
	backend, err := resolveBackend(config.Adapter)
	if err != nil {
		return nil, err
	}
	registry, _ := parseSourceRegistry(config.Sources, config.RequireSources)
	lock, err := readSourceLock(diskFiles{}, root)
	if err != nil && !errors.Is(err, errLockMissing) {
		return nil, fmt.Errorf("the source lock %s is not valid: %w", sourceLockFile, err)
	}
	original, _ := MarshalDeterministic(lock)
	if errors.Is(err, errLockMissing) {
		original = nil
	}
	base := verificationScope{backend: backend, sources: registry}
	return &sourceWorkspace{
		root: root, registry: registry, lock: lock, original: original,
		uses: sourceUses(root, base),
	}, nil
}

// inUse lists the distinct source and locator keys in use, except none, in
// order, with the configured sources' references first checked.
func (workspace *sourceWorkspace) inUse() []SourceRef {
	seen := map[string]bool{}
	references := make([]SourceRef, 0)
	for _, use := range workspace.uses {
		if use.reference.none() || seen[use.reference.key()] {
			continue
		}
		seen[use.reference.key()] = true
		references = append(references, use.reference)
	}
	sort.Slice(references, func(left, right int) bool { return references[left].key() < references[right].key() })
	return references
}

// save sorts the lock and writes it when it differs from what was read. A
// project without a lock and without entries keeps having none.
func (workspace *sourceWorkspace) save() error {
	sort.Slice(workspace.lock.Entries, func(left, right int) bool {
		return workspace.lock.Entries[left].key() < workspace.lock.Entries[right].key()
	})
	content, _ := MarshalDeterministic(workspace.lock)
	if workspace.original == nil && len(workspace.lock.Entries) == 0 {
		return nil
	}
	if string(content) == string(workspace.original) {
		return nil
	}
	return writeSourceLock(workspace.root, workspace.lock)
}

// set replaces or adds an entry.
func (workspace *sourceWorkspace) set(entry SourceLockEntry) {
	for index := range workspace.lock.Entries {
		if workspace.lock.Entries[index].key() == entry.key() {
			workspace.lock.Entries[index] = entry
			return
		}
	}
	workspace.lock.Entries = append(workspace.lock.Entries, entry)
}

// resolution is one locator's outcome from its source.
type resolution struct {
	adapter SourceAdapterIdentity
	content resolvedContent
	// problem is why the locator did not resolve, and code the adapter's
	// error code, if any.
	problem, code string
}

// resolveLocators resolves locators of one source: Git itself, command and
// mcp sources through their adapter in one request.
func resolveLocators(root string, source sourceConfig, locators []string) (map[string]resolution, error) {
	outcomes := make(map[string]resolution, len(locators))
	if source.Adapter == sourceAdapterGit {
		for _, locator := range locators {
			content, problem, err := resolveGitSource(root, source, locator)
			if err != nil {
				return nil, err
			}
			outcomes[locator] = resolution{
				adapter: gitSourceAdapter, content: content, problem: problem,
				code: choose(problem == "", "", "not-found"),
			}
		}
		return outcomes, nil
	}
	adapter, results, err := resolveWithAdapter(root, source, locators)
	if err != nil {
		return nil, err
	}
	for _, result := range results {
		outcome := resolution{adapter: adapter}
		if result.Error != nil {
			outcome.problem, outcome.code = result.Error.Code+": "+result.Error.Message, result.Error.Code
		} else {
			outcome.content = resolvedContent{
				Title: result.Title, URL: result.URL, Version: result.Version, Text: *result.Text,
			}
		}
		outcomes[result.Locator] = outcome
	}
	return outcomes, nil
}

// bySource groups references by source name, in name order.
func bySource(references []SourceRef) ([]string, map[string][]string) {
	grouped := map[string][]string{}
	for _, reference := range references {
		grouped[reference.Source] = append(grouped[reference.Source], reference.Locator)
	}
	return slices.Sorted(maps.Keys(grouped)), grouped
}

// resolveSources adds an entry for every reference in use without one,
// fetches Git sources given by URL, and removes entries no reference uses.
//
// @implements req.specsources.96f55b00e24d
func resolveSources(workspace *sourceWorkspace) (SourceCommandResult, error) {
	result := newSourceCommandResult("resolve")
	inUse := workspace.inUse()
	used := map[string]bool{}
	missing := make([]SourceRef, 0)
	for _, reference := range inUse {
		used[reference.key()] = true
		if _, found := workspace.lock.entry(reference.key()); !found {
			missing = append(missing, reference)
		}
	}
	names, grouped := bySource(missing)
	for _, name := range names {
		workspace.resolveMissing(name, grouped[name], &result)
	}
	workspace.fetchCaches(inUse, &result)
	kept := make([]SourceLockEntry, 0, len(workspace.lock.Entries))
	for _, entry := range workspace.lock.Entries {
		if used[entry.key()] {
			kept = append(kept, entry)
			continue
		}
		result.Removed = append(result.Removed, SourceKey{Source: entry.Source, Locator: entry.Locator})
	}
	workspace.lock.Entries = kept
	result.Passed = len(result.Unresolved) == 0 && len(result.NeedsRecord) == 0
	return result, workspace.save()
}

// resolveMissing resolves the missing locators of one source.
func (workspace *sourceWorkspace) resolveMissing(name string, locators []string, result *SourceCommandResult) {
	source, configured := workspace.registry.sources[name]
	if !configured {
		for _, locator := range locators {
			result.Unresolved = append(result.Unresolved, SourceProblem{
				Source: name, Locator: locator, Problem: "the source is not declared in stele.config.json",
			})
		}
		return
	}
	if source.Adapter == sourceAdapterRecorded {
		for _, locator := range locators {
			result.NeedsRecord = append(result.NeedsRecord, SourceKey{Source: name, Locator: locator})
		}
		return
	}
	outcomes, err := resolveLocators(workspace.root, source, locators)
	if err != nil {
		result.Unresolved = append(result.Unresolved, SourceProblem{Source: name, Problem: err.Error()})
		return
	}
	for _, locator := range locators {
		outcome := outcomes[locator]
		if outcome.problem != "" {
			result.Unresolved = append(result.Unresolved, SourceProblem{
				Source: name, Locator: locator, Problem: outcome.problem,
			})
			continue
		}
		workspace.set(lockEntryOf(source, locator, outcome.adapter, outcome.content))
		result.Added = append(result.Added, SourceKey{Source: name, Locator: locator})
	}
}

// fetchCaches fetches every Git source given by URL at the versions its
// entries in use pin, so verification can check them offline.
func (workspace *sourceWorkspace) fetchCaches(inUse []SourceRef, result *SourceCommandResult) {
	for _, reference := range inUse {
		source := workspace.registry.sources[reference.Source]
		entry, found := workspace.lock.entry(reference.key())
		if source.Adapter != sourceAdapterGit || !source.remote() || !found {
			continue
		}
		if err := fetchGitSource(workspace.root, source, entry.Version); err != nil {
			result.Unresolved = append(result.Unresolved, SourceProblem{
				Source: source.Name, Locator: reference.Locator, Problem: err.Error(),
			})
		}
	}
}

// refreshSources resolves every entry in use again, or every entry of one
// source, and records drift beside the recorded content.
//
// @implements req.specsources.e5c4e56cf55c
func refreshSources(workspace *sourceWorkspace, only string) (SourceCommandResult, error) {
	result := newSourceCommandResult("refresh")
	if only != "" {
		if _, configured := workspace.registry.sources[only]; !configured {
			return result, fmt.Errorf("source %q is not declared in stele.config.json", only)
		}
	}
	entries := make([]SourceRef, 0)
	for _, reference := range workspace.inUse() {
		_, found := workspace.lock.entry(reference.key())
		_, configured := workspace.registry.sources[reference.Source]
		if found && configured && (only == "" || reference.Source == only) {
			entries = append(entries, reference)
		}
	}
	names, grouped := bySource(entries)
	for _, name := range names {
		workspace.refreshSource(workspace.registry.sources[name], grouped[name], &result)
	}
	drifted := false
	for _, reference := range workspace.inUse() {
		entry, found := workspace.lock.entry(reference.key())
		drifted = drifted || (found && entry.Drift != nil && (only == "" || reference.Source == only))
	}
	result.Passed = !drifted && len(result.Unresolved) == 0
	return result, workspace.save()
}

// refreshSource resolves the entries of one source again.
func (workspace *sourceWorkspace) refreshSource(source sourceConfig, locators []string, result *SourceCommandResult) {
	if source.Adapter == sourceAdapterRecorded {
		for _, locator := range locators {
			result.NeedsRecord = append(result.NeedsRecord, SourceKey{Source: source.Name, Locator: locator})
		}
		return
	}
	outcomes, err := resolveLocators(workspace.root, source, locators)
	if err != nil {
		result.Unresolved = append(result.Unresolved, SourceProblem{Source: source.Name, Problem: err.Error()})
		return
	}
	for _, locator := range locators {
		entry, _ := workspace.lock.entry(source.Name + "\x00" + locator)
		key := SourceKey{Source: source.Name, Locator: locator}
		outcome := outcomes[locator]
		switch {
		case outcome.code == "not-found":
			if entry.Drift == nil || entry.Drift.Status != driftMissing {
				entry.Drift = &SourceDrift{
					Status: driftMissing, ObservedAt: sourceTimestamp(), Message: outcome.problem,
				}
				workspace.set(entry)
			}
			result.Drifted = append(result.Drifted, key)
		case outcome.problem != "":
			result.Unresolved = append(result.Unresolved, SourceProblem{
				Source: source.Name, Locator: locator, Problem: outcome.problem,
			})
		default:
			if workspace.observe(source, entry, outcome.content) {
				result.Drifted = append(result.Drifted, key)
			} else if updated, _ := workspace.lock.entry(entry.key()); !sameEntry(updated, entry) {
				result.Updated = append(result.Updated, key)
			}
		}
	}
}

// observe records an observation of an entry's source: unchanged content
// clears any drift and moves a Git entry to the observed version, and
// changed content records drift, keeping an identical earlier observation.
// It reports whether the entry has drift afterwards.
func (workspace *sourceWorkspace) observe(source sourceConfig, entry SourceLockEntry, content resolvedContent) bool {
	updated := entry
	if sourceDigest(content.Text) == entry.Digest {
		updated.Drift = nil
		if source.Adapter == sourceAdapterGit {
			updated.Version, updated.URL = content.Version, content.URL
		}
		workspace.set(updated)
		return false
	}
	if entry.Drift == nil || entry.Drift.Digest != sourceDigest(content.Text) {
		updated.Drift = driftOf(source, content)
		workspace.set(updated)
	}
	return true
}

// sameEntry reports whether two entries are equal.
func sameEntry(left, right SourceLockEntry) bool {
	leftJSON, _ := MarshalDeterministic(left)
	rightJSON, _ := MarshalDeterministic(right)
	return string(leftJSON) == string(rightJSON)
}

// acceptSourceDrift makes the observed content of an entry's changed drift
// its content.
//
// @implements req.specsources.e5c4e56cf55c
func acceptSourceDrift(workspace *sourceWorkspace, source, locator string) (SourceCommandResult, error) {
	result := newSourceCommandResult("accept")
	entry, found := workspace.lock.entry(source + "\x00" + locator)
	switch {
	case !found:
		return result, fmt.Errorf("the lock has no entry for %s %s", source, locator)
	case entry.Drift == nil:
		return result, fmt.Errorf("the entry %s %s has no drift to accept", source, locator)
	case entry.Drift.Status == driftMissing:
		return result, fmt.Errorf("the source %s %s no longer exists; change or remove the reference instead",
			source, locator)
	}
	drift := entry.Drift
	entry.Title, entry.URL, entry.Version, entry.Digest = drift.Title, drift.URL, drift.Version, drift.Digest
	entry.Excerpt, entry.ResolvedAt, entry.Drift = drift.Excerpt, drift.ObservedAt, nil
	workspace.set(entry)
	result.Updated = append(result.Updated, SourceKey{Source: source, Locator: locator})
	result.Passed = true
	return result, workspace.save()
}

// recordedAdapter identifies content recorded with stele sources record.
var recordedAdapter = SourceAdapterIdentity{Name: "recorded"}

// recordSource records content read outside Stele as an entry, or as drift
// of an existing entry with other content.
//
// @implements req.specsources.4e1bcb72a584
func recordSource(workspace *sourceWorkspace, name, locator string, input []byte) (SourceCommandResult, error) {
	result := newSourceCommandResult("record")
	source, configured := workspace.registry.sources[name]
	switch {
	case !configured:
		return result, fmt.Errorf("source %q is not declared in stele.config.json", name)
	case source.Adapter == sourceAdapterGit:
		return result, fmt.Errorf("source %s is a git source, whose content Stele reads itself; run stele sources "+
			"resolve", name)
	}
	if locator == "" || strings.ContainsAny(locator, " \t\r\n") {
		return result, fmt.Errorf("the locator %q is not valid: it must be non-empty text without whitespace", locator)
	}
	var wire sourceResultWire
	if err := decodeStrict(input, &wire); err != nil {
		return result, fmt.Errorf("the recorded content is invalid: %w", err)
	}
	if wire.Locator != nil || wire.Error != nil {
		return result, errors.New("the recorded content has only title, text, url, and version")
	}
	content, err := validateSourceContent(wire, "input")
	if err != nil {
		return result, fmt.Errorf("the recorded content is invalid: %w", err)
	}
	key := SourceKey{Source: name, Locator: locator}
	entry, found := workspace.lock.entry(name + "\x00" + locator)
	switch {
	case !found:
		workspace.set(lockEntryOf(source, locator, recordedAdapter, content))
		result.Added = append(result.Added, key)
	case workspace.observe(source, entry, content):
		result.Drifted = append(result.Drifted, key)
	}
	result.Passed = len(result.Drifted) == 0
	return result, workspace.save()
}
