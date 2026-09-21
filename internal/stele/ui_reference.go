package stele

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

var (
	// evalSymlinks resolves symbolic links before a contained read.
	evalSymlinks = filepath.EvalSymlinks
	// openContained opens a file only after its path passed containment.
	openContained = func(name string) (io.ReadCloser, error) { return os.Open(name) }
)

// uiDigestPattern is the form of every UI digest.
var uiDigestPattern = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

// uiSecretKeyPattern matches a query or fragment key that may carry a
// credential.
var uiSecretKeyPattern = regexp.MustCompile(
	`(?i)token|key|sig|signature|auth|password|secret|credential|access|^x-amz-`)

// errUIReferenceTooLarge reports a contained file above the read bound.
var errUIReferenceTooLarge = errors.New("the file exceeds its size limit")

// containedPath resolves a workspace-relative reference to an absolute path
// inside root. It rejects absolute paths, `..` escapes, and symbolic links
// that leave the root, and it reads no file bytes. The problem is "" for a
// contained path; a path that does not exist yet is contained when its
// lexical form is.
//
// @implements req.uiverification.47104febc6fc
func containedPath(root, reference string) (string, string) {
	switch {
	case strings.TrimSpace(reference) == "":
		return "", "the reference is empty"
	case strings.HasPrefix(reference, "/") || strings.Contains(reference, "\\") || filepath.IsAbs(reference) ||
		filepath.VolumeName(reference) != "" || strings.Contains(reference, "://"):
		return "", "the reference is not a workspace-relative path"
	}
	cleaned := path.Clean(reference)
	if cleaned == ".." || strings.HasPrefix(cleaned, "../") {
		return "", "the reference climbs out of the project"
	}
	resolvedRoot, err := evalSymlinks(root)
	if err != nil {
		return "", "the project root cannot be resolved"
	}
	absolute := filepath.Join(resolvedRoot, filepath.FromSlash(cleaned))
	resolved, err := evalSymlinks(absolute)
	if errors.Is(err, os.ErrNotExist) {
		return absolute, ""
	}
	if err != nil {
		return "", "the reference cannot be resolved"
	}
	if resolved != resolvedRoot && !strings.HasPrefix(resolved, resolvedRoot+string(filepath.Separator)) {
		return "", "the reference resolves outside the project"
	}
	return resolved, ""
}

// readContained reads a contained file of at most limit bytes. It opens
// nothing when the reference is unsafe.
func readContained(root, reference string, limit int64) ([]byte, string, error) {
	absolute, problem := containedPath(root, reference)
	if problem != "" {
		return nil, problem, nil
	}
	file, err := openContained(absolute)
	if err != nil {
		return nil, "", err
	}
	defer func() { _ = file.Close() }()
	content, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err != nil {
		return nil, "", err
	}
	if int64(len(content)) > limit {
		return nil, "", errUIReferenceTooLarge
	}
	return content, "", nil
}

// uiContentDigest returns the sha256:<hex> digest of content.
func uiContentDigest(content []byte) string {
	sum := sha256.Sum256(content)
	return "sha256:" + hex.EncodeToString(sum[:])
}

// remoteLocatorProblem checks a remote design locator against its declared
// provider: an allowlisted prefix, no user information, and no query or
// fragment key that may carry a credential. It returns the problem, or "",
// and the locator with every rejected part redacted.
//
// @implements req.uiverification.47104febc6fc
func remoteLocatorProblem(config *UiConfig, provider, locator string) (string, string) {
	parsed, err := url.Parse(locator)
	if err != nil {
		return "the locator is not a valid URL", "[invalid locator]"
	}
	problems := make([]string, 0)
	if parsed.User != nil {
		parsed.User = url.User("REDACTED")
		problems = append(problems, "it contains user information")
	}
	query, redactedQuery := redactSecretKeys(parsed.RawQuery)
	fragment, redactedFragment := redactSecretKeys(parsed.Fragment)
	parsed.RawQuery, parsed.Fragment, parsed.RawFragment = redactedQuery, redactedFragment, ""
	for _, key := range append(query, fragment...) {
		problems = append(problems, fmt.Sprintf("its query or fragment carries %q", key))
	}
	redacted := parsed.String()
	declared, found := config.provider(provider)
	switch {
	case !found:
		problems = append([]string{fmt.Sprintf("provider %q is not declared in ui.providers", provider)}, problems...)
	case len(problems) == 0 && !hasAllowedPrefix(declared.AllowedPrefixes, locator):
		problems = append(problems, fmt.Sprintf("it does not start with an allowed prefix of provider %q", provider))
	}
	return strings.Join(problems, "; "), redacted
}

func hasAllowedPrefix(prefixes []string, locator string) bool {
	for _, prefix := range prefixes {
		if strings.HasPrefix(locator, prefix) {
			return true
		}
	}
	return false
}

// redactSecretKeys returns the secret-looking keys of a query-shaped string,
// sorted, and the string with their values replaced by REDACTED. Both `&`
// and `;` separate pairs, so no separator hides a key.
func redactSecretKeys(raw string) ([]string, string) {
	secret := make([]string, 0)
	parts := strings.FieldsFunc(raw, func(character rune) bool { return character == '&' || character == ';' })
	for index, part := range parts {
		key, _, _ := strings.Cut(part, "=")
		if unescaped, err := url.QueryUnescape(key); err == nil {
			key = unescaped
		}
		if uiSecretKeyPattern.MatchString(key) {
			secret = append(secret, key)
			parts[index] = url.QueryEscape(key) + "=REDACTED"
		}
	}
	if len(secret) == 0 {
		return nil, raw
	}
	sort.Strings(secret)
	return secret, strings.Join(parts, "&")
}

// uiReferenceDiagnostic reports an unsafe reference of a UI plan.
func uiReferenceDiagnostic(source Source, identity, field, reference, problem string) Diagnostic {
	return diagnostic("UI_REFERENCE_UNSAFE", "error",
		fmt.Sprintf("%s %s of %s is unsafe: %s.", field, reference, identity, problem),
		source.Path, source.Line, identity)
}
