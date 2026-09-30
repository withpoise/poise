//go:build !((darwin || linux) && (amd64 || arm64))

package stele

import "embed"

// embeddedLanguageFiles is empty on a platform without built-in language
// adapters; such an executable reports that it was built without them.
var embeddedLanguageFiles embed.FS
