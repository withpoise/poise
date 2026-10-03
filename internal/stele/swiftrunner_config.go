package stele

import (
	"path"
	"path/filepath"
	"slices"
	"strings"
)

// swiftRunnerProblem explains why the Swift fields of a runners entry are
// invalid: a field on a runner that does not use it, an empty value, an
// xcodebuild entry without a scheme or with both a project and a workspace,
// or a project or workspace path that is absolute, escapes the root, or has
// another extension.
//
// @implements req.testrunners.2aaaee13ec07
func swiftRunnerProblem(config TestRunnerConfig) string {
	swift := config.Runner == swiftRunner || config.Runner == xcodebuildRunner
	xcode := config.Runner == xcodebuildRunner
	for _, field := range []struct {
		name    string
		value   *string
		allowed bool
	}{
		{"target", config.Target, swift},
		{"scheme", config.Scheme, xcode},
		{"destination", config.Destination, xcode},
		{"project", config.Project, xcode},
		{"workspace", config.Workspace, xcode},
	} {
		switch {
		case field.value == nil:
		case !field.allowed:
			return field.name + " applies only to " + choose(field.name == "target", "the swift and xcodebuild runners",
				"the xcodebuild runner")
		case strings.TrimSpace(*field.value) == "":
			return field.name + " must not be empty"
		}
	}
	switch {
	case !xcode:
		return ""
	case config.Scheme == nil:
		return "an xcodebuild entry must set scheme"
	case config.Project != nil && config.Workspace != nil:
		return "an xcodebuild entry sets either project or workspace, not both"
	}
	for _, container := range []struct {
		name, extension string
		value           *string
	}{{"project", ".xcodeproj", config.Project}, {"workspace", ".xcworkspace", config.Workspace}} {
		if container.value != nil && !repositoryRelative(*container.value, container.extension) {
			return container.name + " " + `"` + *container.value + `"` + " must be a repository-relative " +
				container.extension + " path"
		}
	}
	return ""
}

// repositoryRelative reports whether a configured path is relative to the
// root, stays inside it, and ends with an extension.
func repositoryRelative(value, extension string) bool {
	cleaned := path.Clean(value)
	return !strings.HasPrefix(value, "/") && !strings.Contains(value, `\`) && cleaned != ".." &&
		!strings.HasPrefix(cleaned, "../") && strings.HasSuffix(cleaned, extension)
}

// swiftEntry reports whether a runners entry runs Swift tests.
func swiftEntry(entry *testRunnerEntry) bool {
	return entry != nil && (entry.config.Runner == swiftRunner || entry.config.Runner == xcodebuildRunner)
}

// isSwiftFile reports whether a path names a Swift source file.
func isSwiftFile(file string) bool {
	return strings.EqualFold(path.Ext(file), ".swift")
}

// xcodeProjectFolders lists the folders that hold an Xcode project or
// workspace bundle: the root, as ".", and its direct subfolders, in order.
//
// @implements req.languageadapters.5bd27b3b579b Find Xcode project folders
func xcodeProjectFolders(repo repoFiles, root string) []string {
	holds := func(directory string) bool {
		_, children := repo.children(directory)
		for _, child := range children {
			if strings.HasSuffix(child, ".xcodeproj") || strings.HasSuffix(child, ".xcworkspace") {
				return true
			}
		}
		return false
	}
	folders := make([]string, 0)
	if holds(root) {
		folders = append(folders, ".")
	}
	_, children := repo.children(root)
	for _, child := range children {
		if !ignoredScanDirectory(child) && !strings.HasPrefix(child, ".") && holds(path.Join(root, child)) {
			folders = append(folders, child)
		}
	}
	return folders
}

// presentFolders keeps the conventional folders the root lists under exactly
// that name, so a case-insensitive file system never walks `tests` again as
// `Tests`.
func presentFolders(repo repoFiles, root string, folders []string) []string {
	_, children := repo.children(root)
	return slices.DeleteFunc(slices.Clone(folders), func(folder string) bool {
		return !slices.Contains(children, folder)
	})
}

// xcodeAnchorFiles lists the Swift files an enabled adapter handles below
// the Xcode project folders.
func xcodeAnchorFiles(repo repoFiles, root string, set languageSet) []string {
	files := make([]string, 0)
	for _, directory := range xcodeProjectFolders(repo, root) {
		files = append(files, projectWalk(repo, root, filepath.Join(root, directory), func(file string) bool {
			return isSwiftFile(file) && set.handles(file)
		})...)
	}
	return files
}
