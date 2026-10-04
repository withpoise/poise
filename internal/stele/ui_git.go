package stele

import (
	"bytes"
	"fmt"
	"os/exec"
	"path"
	"sort"
	"strings"
)

// gitTrackedFiles lists which of the paths Git tracks, in one call. It
// reports false when the project is not a Git repository or Git is missing.
var gitTrackedFiles = listTrackedFiles

func listTrackedFiles(root string, paths []string) ([]string, bool) {
	command := exec.Command("git", append([]string{"ls-files", "-z", "--"}, paths...)...)
	command.Dir = root
	output, err := command.Output()
	if err != nil {
		return nil, false
	}
	tracked := make([]string, 0)
	for name := range bytes.SplitSeq(output, []byte{0}) {
		if len(name) > 0 {
			tracked = append(tracked, string(name))
		}
	}
	return tracked, true
}

// trackedMediaDiagnostics warns about every generated media file under
// artifacts/ui/ that a stored result references and Git tracks. It changes
// no verdict.
//
// @implements req.uiverification.90313188b1c7
func trackedMediaDiagnostics(repo repoFiles, root string, model *uiModel) []Diagnostic {
	generated := generatedMedia(model)
	if len(generated) == 0 {
		return nil
	}
	paths := make([]string, 0, len(generated))
	for file := range generated {
		paths = append(paths, file)
	}
	sort.Strings(paths)
	// A composition asks Git for the same paths once.
	answer, repository := repoGitMemo(repo, "ls-files\x00"+root+"\x00"+strings.Join(paths, "\x00"),
		func() ([]byte, bool) {
			found, listed := gitTrackedFiles(root, paths)
			return []byte(strings.Join(found, "\x00")), listed
		})
	if !repository {
		return nil
	}
	tracked := strings.FieldsFunc(string(answer), func(r rune) bool { return r == 0 })
	diagnostics := make([]Diagnostic, 0, len(tracked))
	for _, file := range tracked {
		diagnostics = append(diagnostics, diagnostic("UI_GENERATED_MEDIA_TRACKED", "warning",
			fmt.Sprintf("Generated UI media %s is tracked by Git; generated media belongs in the ignored "+
				"%s/ directory.", file, uiArtifactsDir), file, 1, generated[file]))
	}
	return diagnostics
}

// generatedMedia maps every media file under artifacts/ui/ that a stored
// result of a selected scope references to that scope.
func generatedMedia(model *uiModel) map[string]string {
	generated := make(map[string]string)
	for _, state := range model.selectedScopes() {
		for _, capture := range state.captures {
			if capture.result == nil {
				continue
			}
			for _, reference := range capture.result.mediaRoles() {
				if reference.media != nil && placementProblem(UiPlan{}, reference.role, reference.media.Ref) == "" {
					generated[path.Clean(reference.media.Ref)] = state.scope.ID
				}
			}
		}
	}
	return generated
}
