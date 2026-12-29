package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/stele-build/stele/internal/poise"
)

const maxOutput = 16 << 20

type bounded struct{ data bytes.Buffer }

func (b *bounded) Write(p []byte) (int, error) {
	if b.data.Len()+len(p) > maxOutput {
		return 0, fmt.Errorf("adapter output exceeds %d bytes", maxOutput)
	}
	return b.data.Write(p)
}

func adapterID(paths []string) (string, error) {
	h := sha256.New()
	for _, path := range paths {
		st, e := os.Stat(path)
		if e != nil {
			return "", e
		}
		if !st.Mode().IsRegular() {
			return "", fmt.Errorf("expected ordinary file %s", path)
		}
		f, e := os.Open(path)
		if e != nil {
			return "", e
		}
		_, _ = fmt.Fprintf(h, "%q/%d/", path, st.Size())
		_, e = io.Copy(h, f)
		_ = f.Close()
		if e != nil {
			return "", e
		}
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}

func executable(dir, program, script string) (poise.Adapter, string, error) {
	if program == "" {
		return nil, "", fmt.Errorf("set --adapter or POISE_ADAPTER to a trusted executable")
	}
	file, err := exec.LookPath(program)
	if err != nil {
		return nil, "", err
	}
	file, err = filepath.Abs(file)
	if err != nil {
		return nil, "", err
	}
	var args []string
	if script != "" {
		script, err = filepath.Abs(script)
		if err != nil {
			return nil, "", err
		}
		args = []string{script}
	}
	identity, err := adapterID(append([]string{file}, args...))
	if err != nil {
		return nil, "", err
	}
	return func(ctx context.Context, req poise.Request) (poise.Response, error) {
		var resp poise.Response
		err := exchange(ctx, dir, file, args, req, &resp)
		return resp, err
	}, identity, nil
}

func exchange(ctx context.Context, dir, file string, args []string, req, resp any) error {
	input, e := json.Marshal(req)
	if e != nil {
		return e
	}
	cmd := exec.CommandContext(ctx, file, args...)
	cmd.Dir = dir
	for _, entry := range os.Environ() {
		if !strings.HasPrefix(entry, "POISE_REVIEW_") && !strings.HasPrefix(entry, "NODE_TEST_CONTEXT=") &&
			!strings.HasPrefix(entry, "POISE_INTEGRATION=") {
			cmd.Env = append(cmd.Env, entry)
		}
	}
	cmd.WaitDelay = 2 * time.Second
	var stdout, stderr bounded
	cmd.Stdin = bytes.NewReader(input)
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if e = cmd.Run(); e != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("adapter failed: %w %.800s", e, stderr.data.String())
	}
	if e = json.Unmarshal(stdout.data.Bytes(), resp); e != nil {
		return fmt.Errorf("invalid adapter response: %w", e)
	}
	return nil
}
