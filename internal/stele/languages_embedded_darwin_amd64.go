package stele

import "embed"

// embeddedLanguageFiles holds the staged language adapter files of this
// platform and those of every platform; see scripts/languages-release.mts.
//
//go:embed languages/dist/any languages/dist/darwin-amd64
var embeddedLanguageFiles embed.FS
