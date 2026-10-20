package stele

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
)

// sourceRegistry returns the scope's source registry, empty and with the
// policy off when the scope carries none.
func (scope verificationScope) sourceRegistry() *sourceRegistry {
	if scope.sources == nil {
		return &sourceRegistry{sources: map[string]sourceConfig{}, require: requireSourcesOff}
	}
	return scope.sources
}

// scopeSourceUse is one reference of a scope with the identity that holds
// it, empty for a change-level reference.
type scopeSourceUse struct {
	reference SourceRef
	identity  string
}

// scopeSourceUses lists a scope's references: the change-level references
// first, then each requirement's and its scenarios' in specification order.
func scopeSourceUses(parsed ParsedSpecs) []scopeSourceUse {
	uses := make([]scopeSourceUse, 0)
	for _, reference := range parsed.ChangeSources {
		uses = append(uses, scopeSourceUse{reference: reference})
	}
	for _, requirement := range parsed.Requirements {
		for _, reference := range requirement.Sources {
			uses = append(uses, scopeSourceUse{reference: reference, identity: requirement.ID})
		}
		for _, scenario := range requirement.Scenarios {
			for _, reference := range scenario.Sources {
				uses = append(uses, scopeSourceUse{reference: reference, identity: scenario.ID})
			}
		}
	}
	return uses
}

// checkSpecSources reads a change's change-level references and checks every
// reference of the scope against the registry, the lock, and Git, without
// starting any adapter. A scope without a reference in use reads no lock.
//
// @implements req.specsources.96f55b00e24d
// @implements req.specsources.c325666c5961
// @implements req.specsources.e5c4e56cf55c
// @implements req.specsources.66dec2ed2552
func checkSpecSources(root string, scope verificationScope, parsed *ParsedSpecs) {
	if !scope.currentSpecs {
		references, diagnostics := readChangeSources(root, scope)
		parsed.ChangeSources = references
		parsed.Diagnostics = append(parsed.Diagnostics, diagnostics...)
	}
	registry := scope.sourceRegistry()
	if !scope.currentSpecs {
		parsed.Diagnostics = append(parsed.Diagnostics, sourcePolicyDiagnostics(registry.require, *parsed)...)
	}
	uses := scopeSourceUses(*parsed)
	checker := sourceChecker{
		files: scope.files(), root: root, registry: registry, git: map[string]gitCheck{},
		unavailable: map[string]bool{},
	}
	if slices.ContainsFunc(uses, func(use scopeSourceUse) bool { return registry.inUse(use.reference) }) {
		lock, err := readSourceLock(scope.files(), root)
		if err != nil && !errors.Is(err, errLockMissing) {
			parsed.Diagnostics = append(parsed.Diagnostics, diagnostic("SOURCE_LOCK_MALFORMED", "error",
				fmt.Sprintf("The source lock %s is not valid: %v. Fix it or remove it and run `stele sources resolve`.",
					sourceLockFile, err), sourceLockFile, 1, ""))
			lock = SourceLock{}
		}
		checker.lock = lock
	}
	for _, use := range uses {
		parsed.Diagnostics = append(parsed.Diagnostics, checker.check(use)...)
	}
}

// gitCheck is the outcome of checking one Git lock entry against its
// repository.
type gitCheck struct {
	unavailable bool
	problem     string
	mismatch    bool
}

// sourceChecker checks references against the registry and the lock,
// checking each Git entry once.
type sourceChecker struct {
	files       repoFiles
	root        string
	registry    *sourceRegistry
	lock        SourceLock
	git         map[string]gitCheck
	unavailable map[string]bool
}

// check reports the findings of one reference: an undeclared source when
// the project has a registry, a locator no adapter resolves, and for a
// reference in use what the lock and Git say about it.
func (checker sourceChecker) check(use scopeSourceUse) []Diagnostic {
	reference := use.reference
	if reference.none() {
		return nil
	}
	at := func(code, severity, message string) Diagnostic {
		return diagnostic(code, severity, message, reference.At.Path, reference.At.Line, use.identity)
	}
	source, configured := checker.registry.sources[reference.Source]
	switch {
	case !configured && len(checker.registry.sources) > 0:
		// The report lists the finding under its requirement, so the source
		// name goes in the detail; findings of one name share it.
		unknown := at("SOURCE_UNKNOWN", "warning", fmt.Sprintf(
			"The source %s is not declared in stele.config.json, so the reference is attribution only; declared "+
				"sources: %s.", reference.Source, declaredSourceNames(checker.registry)))
		unknown.detail = fmt.Sprintf("source %s is not declared; declared sources: %s", reference.Source,
			declaredSourceNames(checker.registry))
		return []Diagnostic{unknown}
	case reference.Locator == "":
		return nil
	case source.Adapter == "":
		return []Diagnostic{at("SOURCE_NO_ADAPTER", "warning", fmt.Sprintf(
			"The source %s has no adapter, so the locator %s is not resolved; configure an adapter for the source, "+
				"or remove the locator.", reference.Source, reference.Resolve))}
	}
	entry, locked := checker.lock.entry(reference.key())
	if !locked {
		return []Diagnostic{at("SOURCE_UNRESOLVED", "error", fmt.Sprintf(
			"The reference %s %s has no entry in %s; run `stele sources resolve`, or `stele sources record` "+
				"with what you read for a recorded source.", reference.Source, reference.Resolve, sourceLockFile))}
	}
	diagnostics := make([]Diagnostic, 0)
	if excerptMismatch(entry) {
		diagnostics = append(diagnostics, at("SOURCE_LOCK_MISMATCH", "error", fmt.Sprintf(
			"The lock entry of %s %s has an excerpt that does not match its digest; resolve it again.",
			reference.Source, reference.Locator)))
	}
	if source.Adapter == sourceAdapterGit {
		diagnostics = append(diagnostics, checker.checkGit(source, entry, at)...)
	}
	if entry.Drift != nil {
		diagnostics = append(diagnostics, at("SOURCE_DRIFT", "warning", fmt.Sprintf(
			"The source %s %s has %s drift observed at %s; check the specification and run "+
				"`stele sources accept %s %s`, or change the reference.", reference.Source, reference.Locator,
			entry.Drift.Status, entry.Drift.ObservedAt, reference.Source, reference.Locator)))
	}
	return diagnostics
}

// checkGit checks a Git entry at its own version against the local
// repository or cache, warning once per source that is not available.
func (checker sourceChecker) checkGit(source sourceConfig, entry SourceLockEntry,
	at func(code, severity, message string) Diagnostic,
) []Diagnostic {
	result, checked := checker.git[entry.key()]
	if !checked {
		result = checker.gitEntry(source, entry)
		checker.git[entry.key()] = result
	}
	switch {
	case result.unavailable && checker.unavailable[source.Name]:
		return nil
	case result.unavailable:
		checker.unavailable[source.Name] = true
		return []Diagnostic{diagnostic("SOURCE_REPOSITORY_UNAVAILABLE", "warning", fmt.Sprintf(
			"The repository of source %s is not available locally at the locked revisions, so its entries were "+
				"checked against the lock alone; run `stele sources resolve` to fetch it.", source.Name), "", 0, "")}
	case result.problem != "":
		return []Diagnostic{at("SOURCE_LOCATOR_UNRESOLVED", "error", fmt.Sprintf(
			"The locked reference %s %s does not resolve: %s.", entry.Source, entry.Locator, result.problem))}
	case result.mismatch:
		return []Diagnostic{at("SOURCE_LOCK_MISMATCH", "error", fmt.Sprintf(
			"The text of %s %s at %s does not match its lock entry's digest.", entry.Source, entry.Locator,
			entry.Version))}
	}
	return nil
}

// gitEntry checks a Git entry once for a composition of many scopes, which
// all see the same repository, and keeps the check with what the composition
// read.
func (checker sourceChecker) gitEntry(source sourceConfig, entry SourceLockEntry) gitCheck {
	key := "source\x00" + checker.root + "\x00" + source.Name + "\x00" + entry.key()
	encoded, _ := repoGitMemo(checker.files, key, func() ([]byte, bool) {
		check := checkGitEntry(checker.root, source, entry)
		answer, _ := json.Marshal(map[string]any{
			"unavailable": check.unavailable, "problem": check.problem, "mismatch": check.mismatch,
		})
		return answer, true
	})
	var check struct {
		Unavailable bool   `json:"unavailable"`
		Problem     string `json:"problem"`
		Mismatch    bool   `json:"mismatch"`
	}
	// The answer was marshaled just above, so it always decodes.
	_ = json.Unmarshal(encoded, &check)
	return gitCheck{unavailable: check.Unavailable, problem: check.Problem, mismatch: check.Mismatch}
}

// checkGitEntry reads a Git entry's locator at the entry's version.
func checkGitEntry(root string, source sourceConfig, entry SourceLockEntry) gitCheck {
	locator, problem := parseGitLocator(entry.Locator)
	if problem != "" {
		return gitCheck{problem: problem}
	}
	text, problem, err := resolveGitText(root, source, locator, entry.Version)
	switch {
	case err != nil:
		return gitCheck{unavailable: true}
	case problem != "":
		return gitCheck{problem: problem}
	}
	return gitCheck{mismatch: sourceDigest(text) != entry.Digest}
}

// declaredSourceNames lists the configured sources for a message.
func declaredSourceNames(registry *sourceRegistry) string {
	names := registry.names()
	if len(names) == 0 {
		return "none"
	}
	return strings.Join(names, ", ")
}

// sourcePolicyDiagnostics reports, under requireSources warn or error, each
// requirement and scenario of a change without a reference of its own, of its
// requirement, or of the change.
//
// @implements req.specsources.577310ca31fc
func sourcePolicyDiagnostics(require string, parsed ParsedSpecs) []Diagnostic {
	if require != requireSourcesWarn && require != requireSourcesError {
		return nil
	}
	changeCovered := len(parsed.ChangeSources) > 0
	severity := choose(require == requireSourcesError, "error", "warning")
	diagnostics := make([]Diagnostic, 0)
	missing := func(kind, id, title string, at Source) {
		diagnostics = append(diagnostics, diagnostic("SOURCE_MISSING", severity, fmt.Sprintf(
			"The %s %q has no source reference of its own, of its requirement, or of its change; record where it "+
				"came from, or none with a reason.", kind, title), at.Path, at.Line, id))
	}
	for _, requirement := range parsed.Requirements {
		requirementCovered := changeCovered || len(requirement.Sources) > 0
		if !requirementCovered {
			missing("requirement", requirement.ID, requirement.Title, requirement.Source)
		}
		for _, scenario := range requirement.Scenarios {
			if !requirementCovered && len(scenario.Sources) == 0 {
				missing("scenario", scenario.ID, scenario.Title, scenario.Source)
			}
		}
	}
	return diagnostics
}
