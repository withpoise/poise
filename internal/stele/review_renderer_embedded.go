//go:build reviewui

package stele

import (
	"embed"
	"io/fs"
)

//go:embed reviewui/dist
var embeddedReviewUI embed.FS

var reviewUIFiles fs.FS = embeddedReviewUI
