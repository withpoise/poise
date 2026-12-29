// Package ci supplies the npm workflow shipped with Poise.
package ci

import _ "embed"

// Workflow is the same template used by the package installation tests.
//
//go:embed poise.yml
var Workflow string
