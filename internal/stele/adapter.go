package stele

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

const defaultAdapter = "openspec"

// specificationBackend is the seam between Stele and the tool that owns the
// behavior specification. Every command reaches specification files, plans,
// validation, and backend artifacts through it.
type specificationBackend interface {
	Name() string
	// SpecFiles lists the specification files of a scope.
	SpecFiles(root string, scope verificationScope) []string
	// ParseSpecs reads the requirements and scenarios of a scope.
	ParseSpecs(root string, scope verificationScope) (ParsedSpecs, error)
	// DeclaredIdentities returns every identity declared anywhere in the
	// backend, and the retired ones that only archived changes declare.
	DeclaredIdentities(root string) (map[string]bool, map[string]bool, error)
	// IdentityFiles lists the files whose identity tokens a new ID must avoid.
	IdentityFiles(root string) []string
	// Capability names the capability of a change's specification file.
	Capability(scope verificationScope, relative string) string
	// CurrentSpecFile locates the current specification of a capability.
	CurrentSpecFile(root, capability string) string
	// Changes lists the active changes, in directory order.
	Changes(root string) []string
	// PlanPaths lists the linkage plans of a scope, oldest first.
	PlanPaths(root string, scope verificationScope) []string
	// ArchivedSpecFiles lists the delta specs archived with a linkage plan.
	ArchivedSpecFiles(root, planPath string) []string
	// PlanArtifacts lists a change's planning artifacts in canonical review
	// order, whether or not each file exists.
	PlanArtifacts(root string, scope verificationScope) []planArtifactPath
	// Validate runs the backend's own strict validation.
	Validate(root string, scope verificationScope) (bool, error)
	// Install prepares the backend's files for the Stele workflow.
	Install(root string, setup openSpecSetup) ([]string, error)
	// VersionDrift describes backend files, or with lookPath a backend tool on
	// PATH, that do not match the pinned backend version.
	VersionDrift(root string, lookPath bool) []string
}

// specificationBackends registers the supported backends by adapter name.
var specificationBackends = map[string]specificationBackend{defaultAdapter: openSpecBackend{}}

// resolveBackend returns the backend named by the adapter setting, OpenSpec
// when the setting is empty, and an error listing the supported names
// otherwise.
//
// @implements req.backend.b5ff52883615
func resolveBackend(adapter string) (specificationBackend, error) {
	if adapter == "" {
		adapter = defaultAdapter
	}
	if backend, supported := specificationBackends[adapter]; supported {
		return backend, nil
	}
	names := make([]string, 0, len(specificationBackends))
	for name := range specificationBackends {
		names = append(names, name)
	}
	sort.Strings(names)
	return nil, fmt.Errorf("unsupported adapter %q in stele.config.json; supported adapters: %s",
		adapter, strings.Join(names, ", "))
}

// readConfig reads stele.config.json, returning an empty configuration when
// the file does not exist.
func readConfig(root string) (Config, error) {
	return readConfigFrom(diskFiles{}, root)
}

// readConfigFrom reads stele.config.json through the repository files.
func readConfigFrom(repo repoFiles, root string) (Config, error) {
	var config Config
	content, err := repo.readFile(filepath.Join(root, "stele.config.json"))
	if errors.Is(err, os.ErrNotExist) {
		return config, nil
	}
	if err != nil {
		return config, err
	}
	if err := json.Unmarshal(content, &config); err != nil {
		return config, fmt.Errorf("invalid stele.config.json: %w", err)
	}
	if _, err := parseApprovalPolicy(config.Approval); err != nil {
		return config, err
	}
	if _, err := parsePolicyConfig(config.ApprovalPolicy); err != nil {
		return config, err
	}
	if _, err := parseAdvisoryConfig(config.Advisory); err != nil {
		return config, err
	}
	if _, err := parseAgentsConfig(config.Agents); err != nil {
		return config, err
	}
	if _, err := parseGitHubConfig(config.GitHub); err != nil {
		return config, err
	}
	if _, err := parseDecisionKeys(config.DecisionKeys); err != nil {
		return config, err
	}
	if _, err := parseSourceRegistry(config.Sources, config.RequireSources); err != nil {
		return config, err
	}
	return config, validateAnnotationPolicy(config.UnannotatedSpecs)
}

// configuredBackend resolves the backend from an existing configuration file,
// for init, which runs before a configuration is required.
func configuredBackend(root string) (specificationBackend, error) {
	config, err := readConfig(root)
	if err != nil {
		return nil, err
	}
	return resolveBackend(config.Adapter)
}

// openSpecBackend reads and validates OpenSpec projects with the bundled,
// pinned OpenSpec CLI. It reads specifications and plans through files, the
// disk when nil.
type openSpecBackend struct {
	files repoFiles
}

// repo returns the files the backend reads.
func (backend openSpecBackend) repo() repoFiles {
	if backend.files == nil {
		return diskFiles{}
	}
	return backend.files
}

// withFiles returns the backend reading through other files.
func (openSpecBackend) withFiles(files repoFiles) specificationBackend {
	return openSpecBackend{files: files}
}

// backendWithFiles returns a backend that reads through files, or the backend
// itself when it cannot.
func backendWithFiles(backend specificationBackend, files repoFiles) specificationBackend {
	if reader, ok := backend.(interface {
		withFiles(repoFiles) specificationBackend
	}); ok {
		return reader.withFiles(files)
	}
	return backend
}

func (openSpecBackend) Name() string {
	return defaultAdapter
}

func (openSpecBackend) specsRoot(root string, scope verificationScope) string {
	if scope.currentSpecs {
		return filepath.Join(root, "openspec", "specs")
	}
	return filepath.Join(root, "openspec", "changes", scope.changeID, "specs")
}

func (backend openSpecBackend) SpecFiles(root string, scope verificationScope) []string {
	if len(scope.paths) > 0 {
		return scope.specFiles
	}
	return specFilesBelow(backend.repo(), backend.specsRoot(root, scope))
}

func (backend openSpecBackend) ParseSpecs(root string, scope verificationScope) (ParsedSpecs, error) {
	return parseSpecFiles(backend.repo(), root, backend.SpecFiles(root, scope), annotationFix(scope))
}

func (backend openSpecBackend) DeclaredIdentities(root string) (map[string]bool, map[string]bool, error) {
	return declaredIdentities(backend.repo(), root)
}

func (backend openSpecBackend) IdentityFiles(root string) []string {
	return backend.repo().walk(filepath.Join(root, "openspec"), isMarkdown)
}

// Capability returns "todo" for specs/todo/spec.md and "platform/auth" for
// specs/platform/auth/spec.md: the directory of the specification below
// specs/.
func (openSpecBackend) Capability(_ verificationScope, relative string) string {
	return capabilityOf(relative)
}

func (openSpecBackend) CurrentSpecFile(root, capability string) string {
	return filepath.Join(root, "openspec", "specs", filepath.FromSlash(capability), "spec.md")
}

// Changes lists the directories of openspec/changes except the archive.
func (backend openSpecBackend) Changes(root string) []string {
	_, directories := backend.repo().children(filepath.Join(root, "openspec", "changes"))
	changes := make([]string, 0, len(directories))
	for _, name := range directories {
		if name != "archive" {
			changes = append(changes, name)
		}
	}
	return changes
}

func (backend openSpecBackend) PlanPaths(root string, scope verificationScope) []string {
	if scope.currentSpecs {
		return backend.repo().walk(filepath.Join(root, "openspec", "changes", "archive"), func(file string) bool {
			return filepath.Base(file) == linkagePlanFile
		})
	}
	return []string{filepath.Join(root, "openspec", "changes", scope.changeID, linkagePlanFile)}
}

// PlanArtifacts lists the proposal, each delta specification, the design,
// the tasks, and the linkage plan of a change. A change without delta
// specifications lists its specs directory, which a review shows as absent.
func (backend openSpecBackend) PlanArtifacts(root string, scope verificationScope) []planArtifactPath {
	directory := filepath.Join(root, "openspec", "changes", scope.changeID)
	artifacts := []planArtifactPath{{Kind: "proposal", Path: filepath.Join(directory, "proposal.md")}}
	specifications := backend.SpecFiles(root, scope)
	if len(specifications) == 0 {
		specifications = []string{filepath.Join(directory, "specs")}
	}
	for _, path := range specifications {
		artifacts = append(artifacts, planArtifactPath{Kind: "specification", Path: path})
	}
	return append(artifacts,
		planArtifactPath{Kind: "design", Path: filepath.Join(directory, "design.md")},
		planArtifactPath{Kind: "tasks", Path: filepath.Join(directory, "tasks.md")},
		planArtifactPath{Kind: "verification-plan", Path: backend.PlanPaths(root, scope)[0]},
	)
}

func (backend openSpecBackend) ArchivedSpecFiles(_, planPath string) []string {
	return specFilesBelow(backend.repo(), filepath.Join(filepath.Dir(planPath), "specs"))
}

func (openSpecBackend) Validate(root string, scope verificationScope) (bool, error) {
	return runOpenSpec(root, scope)
}

func (openSpecBackend) Install(root string, setup openSpecSetup) ([]string, error) {
	return setUpOpenSpec(root, setup)
}

func (openSpecBackend) VersionDrift(root string, lookPath bool) []string {
	return openSpecVersionDrift(root, lookPath)
}

func isMarkdown(file string) bool {
	return strings.EqualFold(filepath.Ext(file), ".md")
}

// specFileName is the one file name OpenSpec reads as a capability's
// specification.
const specFileName = "spec.md"

// specFilesBelow lists the specifications below a specs/ directory: every
// file named exactly spec.md in a capability directory. README.md, other
// Markdown, and files directly in the specs/ directory name no capability
// and are never specifications.
//
// @implements req.backend.61e87e5f7061
func specFilesBelow(repo repoFiles, specs string) []string {
	return repo.walk(specs, isSpecPath)
}

// isSpecPath reports whether a path is a specification: a file named
// spec.md at least one directory below a specs/ directory.
func isSpecPath(file string) bool {
	return filepath.Base(file) == specFileName && capabilityOf(filepath.ToSlash(file)) != ""
}

var (
	generatedByPattern = regexp.MustCompile(`(?m)^\s*generatedBy:\s*["']?([^"'\s]+)["']?\s*$`)
	schemaForkPattern  = regexp.MustCompile(`forked from OpenSpec (\S+) `)
	lookPathFunction   = exec.LookPath
	openSpecVersionOf  = runOpenSpecVersion
)

const openSpecVersionTimeout = 10 * time.Second

// openSpecVersionDrift compares the versions recorded in a project's OpenSpec
// skills and stele schema fork, and with lookPath the openspec on PATH, with
// the pinned OpenSpec version.
//
// @implements req.backend.17e80d964275
func openSpecVersionDrift(root string, lookPath bool) []string {
	findings := make([]string, 0)
	// OpenSpec writes skills to <tool directory>/skills; a linked directory is read once.
	directories, _ := filepath.Glob(filepath.Join(root, ".*", "skills"))
	seen := make(map[string]bool)
	for _, directory := range directories {
		resolved, err := filepath.EvalSymlinks(directory)
		if err != nil || seen[resolved] {
			continue
		}
		seen[resolved] = true
		if version := skillsVersion(directory); version != "" {
			relative := filepath.ToSlash(strings.TrimPrefix(directory, root+string(filepath.Separator)))
			findings = append(findings, fmt.Sprintf(
				"OpenSpec skills in %s were generated by OpenSpec %s, but Stele pins OpenSpec %s. "+
					"Run `npx openspec update` to regenerate them with the pinned version.",
				relative, version, OpenSpecVersion))
		}
	}
	schema, _ := os.ReadFile(filepath.Join(root, "openspec", "schemas", "stele", "schema.yaml"))
	if match := schemaForkPattern.FindSubmatch(schema); match != nil && string(match[1]) != OpenSpecVersion {
		findings = append(findings, fmt.Sprintf(
			"The stele schema was forked from OpenSpec %s, but Stele pins OpenSpec %s. "+
				"Run `stele init --refresh-schema` to fork it again.",
			match[1], OpenSpecVersion))
	}
	if lookPath {
		findings = append(findings, pathOpenSpecDrift(root)...)
	}
	return findings
}

// skillsVersion returns the first OpenSpec version other than the pinned one
// that the OpenSpec skills in a directory record, or "".
func skillsVersion(directory string) string {
	skills, _ := filepath.Glob(filepath.Join(directory, "openspec-*", "SKILL.md"))
	sort.Strings(skills)
	for _, skill := range skills {
		content, err := os.ReadFile(skill)
		if err != nil {
			continue
		}
		if match := generatedByPattern.FindSubmatch(content); match != nil && string(match[1]) != OpenSpecVersion {
			return string(match[1])
		}
	}
	return ""
}

// pathOpenSpecDrift reports an openspec on PATH, other than the bundled CLI,
// that reports another version.
func pathOpenSpecDrift(root string) []string {
	found, err := lookPathFunction("openspec")
	if err != nil {
		return nil
	}
	resolved, err := filepath.EvalSymlinks(found)
	if err != nil {
		resolved = found
	}
	if bundled, err := openSpecCLI(root); err == nil && resolved == bundled {
		return nil
	}
	version := openSpecVersionOf(found)
	if version == "" || version == OpenSpecVersion {
		return nil
	}
	return []string{fmt.Sprintf(
		"The openspec on PATH (%s) is version %s, but Stele uses its bundled OpenSpec %s. "+
			"Run `npx openspec` to use the version pinned with Stele.",
		found, version, OpenSpecVersion)}
}

func runOpenSpecVersion(executable string) string {
	ctx, cancel := context.WithTimeout(context.Background(), openSpecVersionTimeout)
	defer cancel()
	command := exec.CommandContext(ctx, executable, "--version")
	command.Env = append(os.Environ(), "OPENSPEC_TELEMETRY=0")
	output, err := command.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(output))
}
