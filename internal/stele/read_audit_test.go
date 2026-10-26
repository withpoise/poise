package stele

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"slices"
	"strings"
	"testing"
)

// diskCalls are the calls that reach the disk or start a process without
// going through the repository files of a composition.
var diskCalls = map[string][]string{
	"os":       {"ReadFile", "ReadDir", "Stat", "Lstat", "Open", "OpenFile", "Readlink"},
	"filepath": {"Walk", "WalkDir", "Glob", "EvalSymlinks"},
	"exec":     {"Command", "CommandContext"},
}

// outsideCompositions are the files whose direct disk access is not part of
// composing a snapshot: commands that change or run something, the language
// server, which has its own watcher, the host routes that serve a file or a
// medium and compose nothing, evidence runs, and the conformance suites.
var outsideCompositions = map[string]string{
	"advisory_cli.go": "command", "advisory_generate.go": "command", "approve.go": "command",
	"archive.go": "command", "artifacts_auto.go": "evidence run", "artifacts_kinds.go": "evidence run",
	"artifacts_push.go": "evidence run", "artifacts_store.go": "evidence run", "batch.go": "evidence run",
	"gorunner.go": "evidence run", "gradlerunner.go": "evidence run", "init.go": "command",
	"inputs_record.go":        "evidence run",
	"language_conformance.go": "conformance suite", "lsp_diagnostics.go": "language server",
	"lsp_server.go": "language server", "lsp_workspace.go": "language server", "open.go": "command",
	"openspec.go": "command", "project_lock.go": "evidence run", "review_host.go": "host route",
	"review_host_archive.go": "host route", "review_host_changes.go": "host route",
	"review_host_history.go": "host route", "review_host_source.go": "host route",
	"review_host_storage.go": "host route", "review_host_workspace.go": "host route",
	"review_local.go": "command", "review_record.go": "host write", "runner.go": "evidence run",
	"runner_reports.go": "evidence run", "sources_conformance.go": "conformance suite",
	"sources_resolve.go": "command", "summary.go": "command", "swiftrunner.go": "evidence run",
	"ui_adapter.go": "evidence run", "ui_approve.go": "host write", "ui_ids.go": "command",
	"ui_manifest.go": "host write", "ui_reference.go": "command", "workflowschema.go": "command",
	"annotation.go": "command", "annotations.go": "command", "anchors.go": "command",
	"events.go": "event feed, which no snapshot reads", "github_checks.go": "command",
	"github_cli.go": "command", "decide_cli.go": "command", "github_comments.go": "command",
	"github_labels.go":              "command",
	"reviewer_notes.go":             "reviewer annotations, which no snapshot reads",
	"reviewer_notes_resolve.go":     "reviewer annotations, which no snapshot reads",
	"repository_plans.go":           "the repository plan catalog, which no snapshot reads",
	"repository_plans_commit.go":    "the repository plan catalog, which no snapshot reads",
	"repository_plans_github.go":    "the repository plan catalog, which no snapshot reads",
	"repository_plans_worktrees.go": "the repository plan catalog, which no snapshot reads",
}

// throughTheLayer are the functions that reach the disk on behalf of the
// repository files of a composition, or that read what lies outside them and
// is part of what a composition depends on.
var throughTheLayer = map[string]string{
	"app_map_catalog.go judgeCatalog": "command", "app_map_catalog.go runUICatalog": "command",
	"app_map_check.go uiMapCheckCommand": "command", "app_map_plan.go uiMapApproveCommand": "command",
	"app_map_record.go normalizeAppMapRecord": "command", "app_map_replay.go readReplayResult": "evidence run",
	"app_map_replay.go replayLanes": "evidence run", "app_map_routes.go judgeRoutes": "command",
	"app_map_routes.go routeTargets":   "command",
	"app_map_routes.go runUIMapRoutes": "command",
	"files.go diskFiles.readFile":      "the disk files", "files.go fileExists": "the disk files",
	"files.go newRootedDiskFiles": "the disk files", "files.go readDirEntries": "the disk files",
	"files.go rootedDiskFiles.childTree": "the disk files", "files.go rootedDiskFiles.readFile": "the disk files",
	"files.go rootedDiskFiles.resolve": "the disk files", "files.go scanTree": "the disk files",
	"files.go ComputeInputDigest": "the disk files",
	"file_stamps.go namesDigest":  "the stamps", "file_stamps.go stampOf": "the stamps",
	"read_set.go pathRead.holds": "the comparison with the project", "read_set.go resolveLink": "the comparison",
	"read_tracking.go compositionFiles": "the disk files", "scope.go verificationScope.files": "the disk files",
	"adapter.go openSpecBackend.repo": "the disk files", "adapter.go readConfig": "the disk files",
	"plan.go readLinkagePlan": "the disk files", "verify.go readJSON": "the disk files",
	"review.go loadReviewContext": "the disk files", "verify.go gitState": "the Git seam",
	"review_git.go <var>": "the Git seam", "review_git.go reviewChangeSet": "the Git seam",
	"review_git.go reviewGitOutput":  "the Git seam",
	"review_implementation.go <var>": "the Git seam", "ui_git.go listTrackedFiles": "the Git seam",
	"sources_git.go <var>": "the Git seam", "sources_git.go gitHasCommit": "the Git seam of sources",
	"language_runtime.go <var>":               "the adapter process seam",
	"language_builtin.go extractLanguageFile": "embedded adapters",
	"adapter.go openSpecVersionDrift":         "the environment", "adapter.go pathOpenSpecDrift": "the environment",
	"adapter.go runOpenSpecVersion": "the environment", "adapter.go skillsVersion": "the environment",
	"mcp.go canonicalProjectRoot": "the host", "mcp.go diskMCPReviewBackend.validateSelection": "the host",
}

// diskSites finds every function of the package's own files that calls
// something that reaches the disk, as "file function".
func diskSites(t *testing.T) []string {
	t.Helper()
	fileSet := token.NewFileSet()
	packages, err := parser.ParseDir(fileSet, ".", func(info os.FileInfo) bool {
		return !strings.HasSuffix(info.Name(), "_test.go")
	}, 0)
	if err != nil {
		t.Fatal(err)
	}
	sites := map[string]bool{}
	for _, parsed := range packages {
		for name, file := range parsed.Files {
			for _, declaration := range file.Decls {
				ast.Inspect(declaration, func(node ast.Node) bool {
					if reachesDisk(node) {
						sites[name+" "+declarationName(declaration)] = true
					}
					return true
				})
			}
		}
	}
	found := make([]string, 0, len(sites))
	for site := range sites {
		found = append(found, site)
	}
	slices.Sort(found)
	return found
}

func reachesDisk(node ast.Node) bool {
	switch typed := node.(type) {
	case *ast.CallExpr:
		selector, ok := typed.Fun.(*ast.SelectorExpr)
		if !ok {
			return false
		}
		pkg, named := selector.X.(*ast.Ident)
		return named && slices.Contains(diskCalls[pkg.Name], selector.Sel.Name)
	case *ast.CompositeLit:
		name, ok := typed.Type.(*ast.Ident)
		return ok && name.Name == "diskFiles"
	}
	return false
}

func declarationName(declaration ast.Decl) string {
	function, ok := declaration.(*ast.FuncDecl)
	if !ok {
		return "<var>"
	}
	if function.Recv != nil && len(function.Recv.List) > 0 {
		receiver := function.Recv.List[0].Type
		if pointer, isPointer := receiver.(*ast.StarExpr); isPointer {
			receiver = pointer.X
		}
		if name, named := receiver.(*ast.Ident); named {
			return name.Name + "." + function.Name.Name
		}
	}
	return function.Name.Name
}

// A composition reads the project only through its repository files, whose
// stamps the read set records. Any other read goes unnoticed, and a result
// that depends on it would be served stale. A function that reaches the disk
// must be one of the few that do on behalf of the files, or lie outside a
// composition; a new one fails here until someone says which.
func TestEveryDiskAccessIsAccountedFor(t *testing.T) {
	for _, site := range diskSites(t) {
		file, function, _ := strings.Cut(site, " ")
		if _, outside := outsideCompositions[file]; outside {
			continue
		}
		if _, through := throughTheLayer[site]; !through {
			t.Errorf("%s reaches the disk or starts a process without the repository files of a composition; "+
				"route it through them, or say in this test why it is not part of a composition (%s)", site, function)
		}
	}
	for site := range throughTheLayer {
		if !slices.Contains(diskSites(t), site) {
			t.Errorf("%s is listed here but no longer reaches the disk", site)
		}
	}
}
