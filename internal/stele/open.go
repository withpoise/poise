package stele

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"syscall"
	"time"
)

// defaultReviewHostIdleTimeout stops a `stele open` host nobody uses.
const defaultReviewHostIdleTimeout = 30 * time.Minute

var (
	// openRendererFiles are the embedded renderer files, nil in a build
	// without a renderer. Tests replace them.
	openRendererFiles = reviewUIFiles
	// openSignalContext ends on Ctrl-C or SIGTERM. Tests replace it.
	openSignalContext = func() (context.Context, context.CancelFunc) {
		return signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	}
	// launchBrowser asks the system browser to open a URL, passed as one
	// argument and never through a shell. Tests replace it.
	launchBrowser = func(address string) error {
		command := exec.Command(choose(runtime.GOOS == "darwin", "open", "xdg-open"), address)
		if err := command.Start(); err != nil {
			return err
		}
		go func() { _ = command.Wait() }()
		return nil
	}
)

var errNoReviewRenderer = errors.New("this build has no review renderer, so it cannot open the full review; " +
	"use `stele review --json` for the review snapshot, or `stele mcp` for an MCP client")

// openCommand composes the selected review, serves it from a local review
// host, prints the URL, opens it in the system browser unless --no-browser
// is given, and runs until interrupted or idle.
//
// @implements req.reviewhost.e83f5975e78a
// @implements req.reviewhost.789807549cb3
// @implements req.reviewhost.a6a545131bdd
func openCommand(parsed options, stdout, stderr io.Writer) int {
	renderer := fullReviewRenderer(openRendererFiles)
	if renderer == nil {
		return writeCommandError(stderr, errNoReviewRenderer)
	}
	if parsed.idleTimeout < 0 {
		return writeCommandError(stderr, errors.New("--idle-timeout must not be negative"))
	}
	backend, err := newDiskMCPReviewBackend(parsed.root)
	if err != nil {
		return writeCommandError(stderr, err)
	}
	snapshot, err := backend.GetReview(context.Background(), openReviewInput(parsed))
	if err != nil {
		return writeCommandError(stderr, err)
	}
	ctx, stop := openSignalContext()
	defer stop()
	host, err := startReviewHost(ctx, reviewHostConfig{
		backend: backend, scope: snapshot.Scope, selection: snapshot.Selection, renderer: renderer,
		idleTimeout: parsed.idleTimeout,
	})
	if err != nil {
		return writeCommandError(stderr, err)
	}
	address := host.pageURL(snapshot.Phase)
	_, _ = fmt.Fprintln(stdout, address)
	_, _ = fmt.Fprintf(stderr, "stele: serving the %s review of %s on 127.0.0.1 only; press Ctrl-C to stop\n",
		snapshot.Phase, scopeLabel(snapshot.Scope))
	if !parsed.noBrowser {
		if err := launchBrowser(address); err != nil {
			_, _ = fmt.Fprintf(stderr, "stele: could not open a browser (%v); open the URL above\n", err)
		}
	}
	<-host.done
	_, _ = fmt.Fprintf(stderr, "stele: stopped the review host: %s\n", host.reason)
	return 0
}

// openReviewInput is the review `stele open` selects, as `stele review`
// would select it.
func openReviewInput(parsed options) mcpReviewInput {
	scope := ReviewScope{Kind: "change", ID: parsed.changeID}
	if parsed.specs {
		scope = ReviewScope{Kind: "specs", ID: "specs"}
	}
	path := parsed.reviewPath
	if path != "" && !filepath.IsAbs(path) {
		path = filepath.ToSlash(filepath.Clean(path))
	}
	return mcpReviewInput{Phase: parsed.reviewPhase, Scope: scope, Selection: ReviewSelection{
		Path: path, RequirementID: parsed.requirementID, ScenarioID: parsed.reviewScenarioID,
	}}
}

func scopeLabel(scope ReviewScope) string {
	return choose(scope.Kind == "specs", "the current specifications", "change "+scope.ID)
}
