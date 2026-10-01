package stele

import (
	"bytes"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

// gitSourceAdapter identifies the built-in Git adapter in the lock.
var gitSourceAdapter = SourceAdapterIdentity{Name: "git", Version: "1"}

// gitLinesPattern is the line range of a Git locator.
var gitLinesPattern = regexp.MustCompile(`^L([1-9][0-9]*)(?:-L([1-9][0-9]*))?$`)

// gitLocator is a parsed Git locator: a repository-relative path and an
// optional line range, with end 0 for a single line and start 0 for none.
type gitLocator struct {
	path       string
	start, end int
}

// errGitUnavailable reports that a repository or revision is not available
// locally.
var errGitUnavailable = errors.New("the repository or revision is not available locally")

// parseGitLocator reads `<path>`, `<path>#L<start>`, or
// `<path>#L<start>-L<end>`, percent-decoding the path.
//
// @implements req.specsources.c325666c5961
func parseGitLocator(locator string) (gitLocator, string) {
	encoded, lines, ranged := strings.Cut(locator, "#")
	path, err := url.PathUnescape(encoded)
	if err != nil {
		return gitLocator{}, "its path is not validly percent-encoded"
	}
	if path == "" || strings.HasPrefix(path, "/") {
		return gitLocator{}, "its path must be relative to the repository root"
	}
	for segment := range strings.SplitSeq(path, "/") {
		if segment == "" || segment == "." || segment == ".." {
			return gitLocator{}, "its path has an empty, . or .. segment"
		}
	}
	parsed := gitLocator{path: path}
	if !ranged {
		return parsed, ""
	}
	match := gitLinesPattern.FindStringSubmatch(lines)
	if match == nil {
		return gitLocator{}, "its line range must be #L<start> or #L<start>-L<end>"
	}
	parsed.start, _ = strconv.Atoi(match[1])
	if match[2] != "" {
		parsed.end, _ = strconv.Atoi(match[2])
		if parsed.end < parsed.start {
			return gitLocator{}, "its line range ends before it starts"
		}
	}
	return parsed, ""
}

// title is the path followed by the line range.
func (locator gitLocator) title() string {
	switch {
	case locator.start == 0:
		return locator.path
	case locator.end == 0:
		return fmt.Sprintf("%s:%d", locator.path, locator.start)
	}
	return fmt.Sprintf("%s:%d-%d", locator.path, locator.start, locator.end)
}

// lines is the `{lines}` value of a browse template.
func (locator gitLocator) lines() string {
	switch {
	case locator.start == 0:
		return ""
	case locator.end == 0:
		return fmt.Sprintf("#L%d", locator.start)
	}
	return fmt.Sprintf("#L%d-L%d", locator.start, locator.end)
}

// gitRepositoryPath is where a Git source's repository is read: its path
// below the project root, or its cache for a URL.
func gitRepositoryPath(root string, source sourceConfig) string {
	if source.remote() {
		return filepath.Join(root, ".stele", "cache", "sources", source.Name+".git")
	}
	return filepath.Join(root, filepath.FromSlash(source.Repository))
}

// runGit runs git in a directory and returns its standard output.
var runGit = func(directory string, arguments ...string) ([]byte, error) {
	command := exec.Command("git", arguments...)
	command.Dir = directory
	var stderr bytes.Buffer
	command.Stderr = &stderr
	output, err := command.Output()
	if err != nil {
		return output, fmt.Errorf("git %s: %w: %s", strings.Join(arguments, " "), err,
			strings.TrimSpace(stderr.String()))
	}
	return output, nil
}

// gitHasCommit reports whether a repository directory has a commit locally.
func gitHasCommit(directory, revision string) bool {
	if info, err := os.Stat(directory); err != nil || !info.IsDir() {
		return false
	}
	_, err := runGit(directory, "cat-file", "-e", revision+"^{commit}")
	return err == nil
}

// fetchGitSource fetches a URL source's pinned revision into its cache when
// the cache does not have it yet. A local source is never fetched.
func fetchGitSource(root string, source sourceConfig, revision string) error {
	directory := gitRepositoryPath(root, source)
	if !source.remote() || gitHasCommit(directory, revision) {
		return nil
	}
	if err := os.MkdirAll(directory, 0o755); err != nil {
		return err
	}
	if _, err := runGit(directory, "init", "--quiet", "--bare"); err != nil {
		return err
	}
	if _, err := runGit(directory, "fetch", "--quiet", source.Repository, revision); err != nil {
		if _, retry := runGit(directory, "fetch", "--quiet", source.Repository,
			"+refs/heads/*:refs/remotes/source/*"); retry != nil {
			return err
		}
	}
	if !gitHasCommit(directory, revision) {
		return fmt.Errorf("revision %s is not in %s", revision, source.Repository)
	}
	return nil
}

// resolveGitText reads a locator's text at a revision of a local repository
// or cache. It returns errGitUnavailable when the repository or revision is
// not available, and a problem description when the locator does not
// resolve at the revision.
func resolveGitText(root string, source sourceConfig, locator gitLocator, revision string) (string, string, error) {
	directory := gitRepositoryPath(root, source)
	if !gitHasCommit(directory, revision) {
		return "", "", errGitUnavailable
	}
	listing, err := runGit(directory, "ls-tree", "-z", revision, "--", locator.path)
	if err != nil {
		return "", "", err
	}
	fields := strings.Fields(strings.TrimSuffix(string(listing), "\x00"))
	if len(fields) < 3 {
		return "", locator.path + " does not exist at revision " + revision, nil
	}
	if fields[1] != "blob" || (fields[0] != "100644" && fields[0] != "100755") {
		return "", locator.path + " is not a regular file at revision " + revision, nil
	}
	content, err := runGit(directory, "cat-file", "blob", fields[2])
	if err != nil {
		return "", "", err
	}
	if len(content) > sourceTextBytes || !utf8.Valid(content) || bytes.IndexByte(content, 0) >= 0 {
		return "", locator.path + " is not UTF-8 text of at most 1 MiB at revision " + revision, nil
	}
	if locator.start == 0 {
		return string(content), "", nil
	}
	lines := splitLinesKeepEnds(string(content))
	end := max(locator.end, locator.start)
	if end > len(lines) {
		return "", fmt.Sprintf("%s has %d lines at revision %s, fewer than %d", locator.path, len(lines),
			revision, end), nil
	}
	return strings.Join(lines[locator.start-1:end], ""), "", nil
}

// resolveGitSource resolves a locator at the source's pinned revision.
func resolveGitSource(root string, source sourceConfig, locator string) (resolvedContent, string, error) {
	parsed, problem := parseGitLocator(locator)
	if problem != "" {
		return resolvedContent{}, problem, nil
	}
	if err := fetchGitSource(root, source, source.Revision); err != nil {
		return resolvedContent{}, "", err
	}
	text, problem, err := resolveGitText(root, source, parsed, source.Revision)
	if err != nil || problem != "" {
		return resolvedContent{}, problem, err
	}
	content := resolvedContent{Title: parsed.title(), Version: source.Revision, Text: text}
	if source.Browse != "" {
		content.URL = strings.NewReplacer("{revision}", source.Revision, "{path}", parsed.path,
			"{lines}", parsed.lines()).Replace(source.Browse)
	}
	return content, "", nil
}
