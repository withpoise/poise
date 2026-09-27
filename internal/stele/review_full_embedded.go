//go:build reviewui

package stele

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"time"
)

func init() {
	makeFullReviewOpener = func(parent context.Context, renderer fs.FS) fullReviewOpener {
		return func(ctx context.Context, backend mcpReviewBackend, input mcpOpenFullInput) (mcpOpenFullOutput, error) {
			return startEmbeddedFullReview(parent, ctx, backend, input, renderer)
		}
	}
}

// @implements req.mcpreview.934577649ea6
func startEmbeddedFullReview(
	parent, requestCtx context.Context,
	backend mcpReviewBackend,
	input mcpOpenFullInput,
	renderer fs.FS,
) (mcpOpenFullOutput, error) {
	snapshot, err := currentFullReview(requestCtx, backend, input)
	if err != nil {
		return mcpOpenFullOutput{}, err
	}
	if err := parent.Err(); err != nil {
		return mcpOpenFullOutput{}, err
	}
	js, err := fs.ReadFile(renderer, "reviewui/dist/full/index.js")
	if err != nil {
		return mcpOpenFullOutput{}, fmt.Errorf("read embedded full review JavaScript: %w", err)
	}
	css, err := fs.ReadFile(renderer, "reviewui/dist/full/stylex.css")
	if err != nil {
		return mcpOpenFullOutput{}, fmt.Errorf("read embedded full review stylesheet: %w", err)
	}
	working, err := os.MkdirTemp("", "stele-full-review-")
	if err != nil {
		return mcpOpenFullOutput{}, err
	}
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.RemoveAll(working)
		}
	}()
	if err := os.WriteFile(filepath.Join(working, "index.js"), js, 0o600); err != nil {
		return mcpOpenFullOutput{}, err
	}
	if err := os.WriteFile(filepath.Join(working, "stylex.css"), css, 0o600); err != nil {
		return mcpOpenFullOutput{}, err
	}
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return mcpOpenFullOutput{}, err
	}
	secret := make([]byte, 32)
	if _, err := rand.Read(secret); err != nil {
		_ = listener.Close()
		return mcpOpenFullOutput{}, err
	}
	token := hex.EncodeToString(secret)
	origin := "http://" + listener.Addr().String()
	server := &http.Server{
		Handler: newScopedLocalReviewHandler(
			backend, snapshot.Scope, snapshot.Selection, working, origin, token, snapshot.Digest,
		),
		ReadHeaderTimeout: 5 * time.Second,
	}
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		_ = server.Serve(listener)
	}()
	go func() {
		select {
		case <-parent.Done():
			shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			_ = server.Shutdown(shutdown)
			cancel()
		case <-finished:
		}
		<-finished
		_ = os.RemoveAll(working)
	}()
	cleanup = false
	return mcpOpenFullOutput{
		URL:   origin + "/" + token + "/?phase=" + url.QueryEscape(snapshot.Phase),
		Phase: snapshot.Phase, Scope: snapshot.Scope, Selection: snapshot.Selection,
		Revision: snapshot.Revision, Digest: snapshot.Digest,
	}, nil
}
