package stele

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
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
// @implements req.workspacehost.f0f1862cd007
// @implements req.reviewhost.f008b6398556
func openCommand(parsed options, stdout, stderr io.Writer) int {
	mediaStorage, err := openMediaSource(parsed)
	if err != nil {
		return writeCommandError(stderr, err)
	}
	renderer, rendererDir, err := openRenderer(parsed)
	if err != nil {
		return writeCommandError(stderr, err)
	}
	if parsed.idleTimeout < 0 {
		return writeCommandError(stderr, errors.New("--idle-timeout must not be negative"))
	}
	remote, err := openRemote(parsed)
	if err != nil {
		return writeCommandError(stderr, err)
	}
	backend, err := newDiskMCPReviewBackend(parsed.root)
	if err != nil {
		return writeCommandError(stderr, err)
	}
	config := reviewHostConfig{
		backend: backend, renderer: renderer, rendererDir: rendererDir, idleTimeout: parsed.idleTimeout,
		workspace: parsed.workspace, root: backend.root, port: parsed.port, remote: remote,
		mediaStorage: mediaStorage,
	}
	serving := "the project workspace"
	if remote != nil {
		serving += " for " + remote.origin + " through Tailscale Serve"
	}
	var snapshot ReviewSnapshotV1
	if !parsed.workspace {
		if snapshot, err = backend.GetReview(context.Background(), openReviewInput(parsed)); err != nil {
			return writeCommandError(stderr, err)
		}
		config.scope, config.selection = snapshot.Scope, snapshot.Selection
		serving = "the " + snapshot.Phase + " review of " + scopeLabel(snapshot.Scope)
	}
	ctx, stop := openSignalContext()
	defer stop()
	host, err := startReviewHost(ctx, config)
	if err != nil {
		return writeCommandError(stderr, err)
	}
	address := choose(parsed.workspace, host.workspaceURL(), host.pageURL(snapshot.Phase))
	_, _ = fmt.Fprintln(stdout, address)
	_, _ = fmt.Fprintf(stderr, "stele: serving %s on 127.0.0.1 only; press Ctrl-C to stop\n", serving)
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

var errWorkspaceSelection = errors.New("--workspace serves the whole project; it cannot be combined with " +
	"--change, --specs, --phase, --path, --requirement, or --scenario")

// checkOpenOptions refuses a workspace host with a review selection, a
// port outside 1 to 65535, and an unknown media source, and marks a
// workspace host as selecting no scope.
//
// @implements req.workspacehost.f0f1862cd007
// @implements req.reviewhost.f008b6398556
func checkOpenOptions(flags *flag.FlagSet, parsed *options) error {
	var err error
	flags.Visit(func(set *flag.Flag) {
		switch set.Name {
		case "change", "specs", "phase", "path", "requirement", "scenario":
			if parsed.workspace {
				err = errWorkspaceSelection
			}
		case "port":
			if parsed.port < 1 || parsed.port > 65535 {
				err = errors.New("--port must be between 1 and 65535")
			}
		case "origin":
			if !parsed.workspace {
				err = errors.New("--origin needs --workspace")
			}
		case "media":
			parsed.mediaSetting = "--media"
			if !validMediaSource(parsed.media) {
				err = fmt.Errorf("--media must be %q or %q", reviewMediaLocal, reviewMediaStorage)
			}
		}
	})
	parsed.withoutScope = parsed.withoutScope || parsed.workspace
	return err
}

// openRenderer is the renderer entry `stele open` serves: the embedded
// entry, or the entry directory of a local build given with --renderer,
// resolved once.
//
// @implements req.workspacehost.53b2c305f484
// @implements req.reviewuiembedding.f0696ddccc66
func openRenderer(parsed options) (fs.FS, string, error) {
	entry := choose(parsed.workspace, workspaceRendererEntry, "full")
	if parsed.rendererDir == "" {
		if openRendererFiles == nil && parsed.workspace {
			return nil, "", errNoWorkspaceBuildRenderer
		}
		if openRendererFiles == nil {
			return nil, "", errNoReviewRenderer
		}
		embedded := choose(parsed.workspace, workspaceReviewRendererDir, fullReviewRendererDir)
		renderer, _ := fs.Sub(openRendererFiles, embedded) // A constant valid path never fails.
		if _, err := fs.Stat(renderer, "index.js"); parsed.workspace && err != nil {
			return nil, "", errNoWorkspaceRenderer
		}
		return renderer, "", nil
	}
	directory, err := absolutePath(parsed.rendererDir)
	if err == nil {
		directory, err = filepath.EvalSymlinks(filepath.Join(directory, entry))
	}
	if err != nil {
		return nil, "", fmt.Errorf("the renderer directory %s has no %s entry", parsed.rendererDir, entry)
	}
	return os.DirFS(directory), directory, nil
}

var errNoWorkspaceBuildRenderer = errors.New("this build has no review renderer, so it cannot open the workspace; " +
	"pass --renderer DIR with the dist directory of a @stele/review-ui build that has a workspace entry, " +
	"or install a Stele release, which embeds one")

var errNoWorkspaceRenderer = errors.New("the embedded review renderer has no workspace entry; " +
	"pass --renderer DIR with the dist directory of a @stele/review-ui build that has one")

// openMediaSource reports whether the host serves media from artifact
// storage first, and refuses that choice, without a request, when the
// project configures no artifact storage or the environment lacks
// credentials. There is no silent fallback to local files.
//
// @implements req.reviewhost.f008b6398556
func openMediaSource(parsed options) (bool, error) {
	if parsed.media != reviewMediaStorage {
		return false, nil
	}
	chosen := parsed.mediaSetting + " storage"
	if parsed.mediaSetting == "review.media" {
		chosen = `review.media "storage" in stele.config.json`
	}
	failure := reviewMediaUnavailable(parsed.artifactStorage)
	switch {
	case failure == nil:
		return true, nil
	case failure.reason == reviewMediaNotConfigured:
		return false, fmt.Errorf("%s needs artifactStorage in stele.config.json to fetch media from; configure "+
			"the bucket, or pass --media local to serve the workspace files", chosen)
	default:
		return false, fmt.Errorf("%s needs %s in the environment of stele open, for example loaded from a "+
			"private environment file; or pass --media local to serve the workspace files", chosen,
			strings.Join(missingArtifactCredentials(), " and "))
	}
}

// openRemote is the remote access --origin asks for, with the people of the
// project's configuration, or nil without --origin.
//
// @implements req.workspacehost.5be97a2ac66f
func openRemote(parsed options) (*reviewHostRemote, error) {
	if parsed.origin == "" {
		return nil, nil
	}
	origin, err := parseRemoteOrigin(parsed.origin)
	if err != nil {
		return nil, err
	}
	if len(parsed.remotePeople) == 0 {
		return nil, errors.New("--origin needs review.remote.people in stele.config.json, which maps each " +
			"tailnet login allowed to review to an approver name")
	}
	return &reviewHostRemote{origin: origin, people: parsed.remotePeople}, nil
}
