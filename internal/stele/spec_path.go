package stele

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
)

func validatedSpecPath(root string, specFiles []IndexSpecFile, selected, command string) (string, error) {
	if selected == "" {
		return "", nil
	}
	path := filepath.ToSlash(filepath.Clean(selected))
	if filepath.IsAbs(selected) {
		relative, err := relativePath(root, selected)
		if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
			return "", fmt.Errorf("%s path %q is outside the project", command, selected)
		}
		path = filepath.ToSlash(relative)
	}
	if path == ".." || strings.HasPrefix(path, "../") {
		return "", fmt.Errorf("%s path %q is outside the project", command, selected)
	}
	for _, file := range specFiles {
		if reviewPathCovers(path, file.Path) {
			return path, nil
		}
	}
	return "", fmt.Errorf("%s path %q is outside the selected scope", command, selected)
}

// resolveSpecPaths resolves every flag before the gate can execute or write.
//
// @implements req.validate.1f4b66f52926
// @implements req.validate.7c1e035759d7
func resolveSpecPaths(root string, scope verificationScope, paths []string) (verificationScope, error) {
	if len(paths) == 0 {
		return scope, nil
	}
	files := scope.spec().SpecFiles(root, scope)
	inventory := make([]IndexSpecFile, 0, len(files))
	for _, file := range files {
		inventory = append(inventory, IndexSpecFile{Path: repositoryPath(root, file)})
	}
	for _, selected := range paths {
		if selected == "" {
			return scope, fmt.Errorf("validate path must not be empty")
		}
		path, err := validatedSpecPath(root, inventory, selected, "validate")
		if err != nil {
			return scope, err
		}
		scope.paths = append(scope.paths, path)
	}
	slices.Sort(scope.paths)
	scope.paths = slices.Compact(scope.paths)
	for _, file := range files {
		if scope.coversPath(repositoryPath(root, file)) {
			scope.specFiles = append(scope.specFiles, file)
		}
	}
	return scope, nil
}

func (scope verificationScope) coversPath(file string) bool {
	if len(scope.paths) == 0 {
		return true
	}
	return slices.ContainsFunc(scope.paths, func(path string) bool { return reviewPathCovers(path, file) })
}

// pathIdentities retains historical capability ownership for retired behavior.
func (scope verificationScope) pathIdentities(root string) (map[string]bool, error) {
	identities := map[string]bool{}
	for _, file := range scope.files().walk(filepath.Join(root, "openspec"), isSpecPath) {
		if scope.coversPath("openspec/specs/" + capabilityOf(repositoryPath(root, file)) + "/spec.md") {
			content, err := scope.files().readFile(file)
			if err != nil {
				return nil, err
			}
			for line := range strings.SplitSeq(string(content), "\n") {
				meta, found := readMetadataLine(strings.TrimSuffix(line, "\r"))
				if found && meta.key == metadataID {
					identities[meta.value] = true
				}
			}
		}
	}
	return identities, nil
}

// pathDiagnostics excludes only findings reliably attributed to other behavior.
func pathDiagnostics(diagnostics []Diagnostic, declared, selected map[string]bool) []Diagnostic {
	return slices.DeleteFunc(diagnostics, func(d Diagnostic) bool {
		if d.IdentityID == nil {
			return false
		}
		id := *d.IdentityID
		// Evidence identities extend a three-part scenario identity.
		id = pathBehaviorID(id)
		return declared[id] && !selected[id]
	})
}

func pathBehaviorID(id string) string {
	parts := strings.Split(id, ".")
	if len(parts) > 3 && parts[0] == "scn" {
		return strings.Join(parts[:3], ".")
	}
	return id
}
