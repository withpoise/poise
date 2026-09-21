package stele

import (
	"errors"
	"io"
)

// UiHostCapabilities are the UI actions a trusted review host grants its
// renderer. An action the host does not grant is refused.
type UiHostCapabilities struct {
	Discover bool
	Capture  bool
}

// UiHostAction is what a renderer may send: selected identities and the
// digest of the review it showed. It carries no command, locator, or
// credential.
type UiHostAction struct {
	Selections     []string `json:"selections"`
	ExpectedDigest string   `json:"expectedDigest"`
}

// UiHost is a trusted review host's entry to the core adapter service. It
// runs in the host process with the project's configuration; browser code
// only ever sees the returned UiReviewV1.
type UiHost struct {
	Root         string
	ChangeID     string
	CurrentSpecs bool
	Capabilities UiHostCapabilities
	// Output receives the adapter's own output, never the renderer.
	Output io.Writer
}

var (
	errUIHostNotGranted  = errors.New("the review host does not grant this UI action")
	errUIHostNeedsDigest = errors.New("a UI action needs the digest of the review it acts on")
)

// Discover refreshes the selected scopes' inventories and returns the
// refreshed review.
//
// @implements req.uiverification.f90c05a7d12f
// @implements req.uiverification.60bc8df8a692
func (host UiHost) Discover(action UiHostAction) (UiReviewV1, error) {
	return host.run("discover", host.Capabilities.Discover, action)
}

// Capture runs the selected captures and returns the refreshed review.
func (host UiHost) Capture(action UiHostAction) (UiReviewV1, error) {
	return host.run("capture", host.Capabilities.Capture, action)
}

// run checks the capability and the expected digest, and calls the same
// service as the command line.
func (host UiHost) run(operation string, granted bool, action UiHostAction) (UiReviewV1, error) {
	switch {
	case !granted:
		return UiReviewV1{}, errUIHostNotGranted
	case action.ExpectedDigest == "":
		return UiReviewV1{}, errUIHostNeedsDigest
	}
	parsed, err := withConfig(options{root: host.Root, changeID: host.ChangeID, specs: host.CurrentSpecs})
	if err != nil {
		return UiReviewV1{}, err
	}
	output := host.Output
	if output == nil {
		output = io.Discard
	}
	result, err := runUIService(uiServiceRequest{
		root: host.Root, scope: resolveScope(parsed), operation: operation, selections: action.Selections,
		expectDigest: action.ExpectedDigest, phase: "implementation", output: output,
	})
	return result.Review, err
}
