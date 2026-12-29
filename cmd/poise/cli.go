package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/stele-build/stele/internal/poise"
	assets "github.com/stele-build/stele/poise"
)

type (
	object       = map[string]any
	installation struct {
		Home, Path, Version, Platform, Node, Exe string
		root, adapter, script, parser, syntax    string
		timeout                                  time.Duration
		Bundled                                  bool
	}
)

const help = `Poise · trace rules to code and tests

  poise init [PATH] [--ci] | init --example hotel|anchors|journeys|chat [PATH]
  ` + linkUsage + `
  poise discover FILE ...
  poise link --rule ID --platform NAME [--code FILE#NAME] [--test FILE#NAME] [--check ID] [--journey ID]
  poise inspect [ROOT ...]
  poise show [FILE.md] [--rule ID] [--expand] [--run FILE | --last] [--markdown | --json]
  poise check [ROOT ...] [--full | --affected [--dry-run]] [--save] [--base REF]
  poise check [ROOT] --require-review ID [--archive-base REF] [--save]
  poise replay [--root DIR] (--last | --run REPORT)
  poise coverage [--rule ID | --file PATH] [--run FILE | --last]
  poise reconcile [ROOT] [--outcomes] [--base REF | --base-dir PATH] [--apply]
  poise outcomes JOURNEY --json
  poise adapter guide [NAME] | list | add NAME [--from FILE] | create NAME
  poise journey add ID --runner NAME --test "FILE#TEST" [--rule ID]
  poise screen ID [--name NAME] [--parent ID] [--design URL] [--platform NAME --step ID [--cue EVENT]]
  poise screens [ROOT ...] [--screen ID] [--platform NAME] [--journey ID] [--rule ID] [--feature ID] [--run MANIFEST]
  poise change TITLE --rule ID --text TEXT | change TITLE --base REF
  poise change open ID --title TITLE [--rule ID --text TEXT] [--base REF]
  poise change resolve ID OTHER --as ID --title TITLE [--rule ID --text TEXT]
  poise change apply ID [--from PARENT] [--dry-run] | close ID --reason TEXT | archive ID [--dry-run]
  poise changes [--all] [--check] [--last]
  poise review [ID] [--last | --run FILE | --watch --json | --merged-in REF]
  poise approve [ID] [--key PATH] [--revision DIGEST]
  poise request-changes ID --key PATH --reason TEXT --revision DIGEST
  poise reviews init --remote URL | reviews sync ID
  poise doctor | --version

Add --json for structured output. Exit 0 for success, 1 for failed checks or review, 2 for invalid input.
Standalone runtime options: --root DIR, --adapter EXE, --adapter-script FILE, --discovery EXE SCRIPT --.`

func terminal() func(string, string) (string, error) {
	for _, f := range []*os.File{os.Stdin, os.Stderr} {
		info, err := f.Stat()
		if err != nil || info.Mode()&os.ModeCharDevice == 0 {
			return nil
		}
	}
	input := bufio.NewReader(os.Stdin)
	return func(message, prompt string) (string, error) {
		_, _ = fmt.Fprint(os.Stderr, message, prompt)
		answer, err := input.ReadString('\n')
		return strings.TrimRight(answer, "\r\n"), err
	}
}

func (p installation) verify(dir string) func(object) (object, error) {
	return func(req object) (object, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		var m object
		if err := exchange(ctx, dir, p.Path, nil, req, &m); err != nil {
			return nil, err
		}
		m["version"] = p.Version
		return m, nil
	}
}

func (p installation) client(dir, cmd string, out io.Writer, jsonMode bool) (poise.Client, error) {
	c := poise.Client{Languages: languages(dir), Confirm: terminal(), Assets: assets.Files}
	if jsonMode {
		c.Notify = func(m object) error { return json.NewEncoder(out).Encode(m) }
	}
	exe, script := p.adapter, p.script
	if p.parser != "" {
		c.Discover = discovery(dir, p.parser, p.syntax)
	}
	if p.Home != "" {
		c.Discover = discovery(dir, p.Exe, filepath.Join(p.Home, "discovery.mjs"))
		c.Verify = p.verify(dir)
		exe, script = p.Exe, filepath.Join(p.Home, "native-adapter.mjs")
	}
	var err error
	if (cmd == "check" || cmd == "approve") && exe != "" {
		c.Execute, c.Identity, err = executable(dir, exe, script)
		if err == nil {
			c.Execute = withDeadline(c.Execute, p.timeout)
		}
	}
	return c, err
}

func (p installation) project(dir, cmd string, args []string, jsonMode bool) (object, error) {
	if cmd == "init" {
		if p.root != "" {
			args = append(args, p.root)
		}
		return structured(projectCommand(cmd, args))
	}
	if cmd == "show" && slices.Contains(args, "--markdown") {
		if jsonMode && p.Home != "" {
			return nil, fmt.Errorf("%s", poise.ShowUsage)
		}
		args = slices.DeleteFunc(slices.Clone(args), func(a string) bool { return a == "--markdown" })
	}
	if p.root != "" {
		args = append(args, "--root", dir)
	}
	if p.Home != "" {
		p.parser, p.syntax = p.Exe, filepath.Join(p.Home, "discovery.mjs")
	}
	if p.parser != "" {
		args = append([]string{"--discovery", p.parser, p.syntax, "--"}, args...)
	}
	return structured(projectCommand(cmd, args))
}

func structured(view any, err error) (object, error) {
	if err != nil {
		return nil, err
	}
	data, err := json.Marshal(view)
	if err != nil {
		return nil, err
	}
	var obj object
	err = json.Unmarshal(data, &obj)
	return obj, err
}

func (p installation) dispatch(cmd string, args []string, out io.Writer, jsonMode bool) (object, error) {
	if cmd == "--version" {
		return object{"version": p.Version}, nil
	}
	if cmd == "doctor" {
		info := object{"version": p.Version, "platform": p.Platform, "bundled": p.Bundled}
		if p.Home != "" {
			info["node"], info["verifier"] = p.Node, p.Version
		}
		return info, nil
	}
	roots, err := poise.Roots(cmd, args)
	if err != nil {
		return nil, err
	}
	dir := "."
	if p.root != "" {
		if len(roots) > 0 {
			return nil, fmt.Errorf("choose --root or a positional path")
		}
		dir = p.root
	}
	if len(roots) > 0 {
		dir = roots[0]
	}
	if cmd == "init" && (len(args) == 0 || args[0] != "--example") || cmd == "link" && !slices.Contains(args,
		"--platform") || cmd == "show" {
		return p.project(dir, cmd, args, jsonMode)
	}
	if len(roots) > 1 {
		return p.multiple(roots, cmd, args, out, jsonMode)
	}
	c, err := p.client(dir, cmd, out, jsonMode)
	if err != nil {
		return nil, err
	}
	if cmd == "inspect" && c.Discover == nil {
		return structured(poise.Inspect(dir))
	}
	return c.Command(dir, cmd, args, jsonMode)
}

var version = "dev"

func run(args []string, out, diagnostics io.Writer) int {
	if len(args) == 0 {
		_ = json.NewEncoder(diagnostics).Encode(object{"error": "Use poise --help to list commands."})
		return 2
	}
	p := installation{Version: version, Platform: runtime.GOOS + "-" + runtime.GOARCH}
	p.timeout = 10 * time.Minute
	if len(args) >= 2 && args[0] == "--package" {
		if json.Unmarshal([]byte(args[1]), &p) != nil || p.Home == "" {
			return 2
		}
		args = args[2:]
	}
	if len(args) > 0 && args[0] == "replay" {
		return replay(args[1:], out, diagnostics)
	}
	if p.Home == "" {
		var err error
		args, err = p.standalone(args)
		if err != nil {
			_ = json.NewEncoder(diagnostics).Encode(object{"error": err.Error()})
			return 2
		}
	}
	return p.invoke(args, out, diagnostics)
}

func (p installation) invoke(args []string, out, diagnostics io.Writer) int {
	jsonMode := slices.Contains(args, "--json") || p.Home == "" && !slices.Contains(args, "--markdown")
	args = slices.DeleteFunc(slices.Clone(args), func(a string) bool { return a == "--json" })
	if len(args) == 0 || slices.Contains([]string{"help", "--help", "-h"}, args[0]) {
		_, _ = fmt.Fprintln(out, help)
		return 0
	}
	cmd, params := args[0], args[1:]
	result, err := p.dispatch(cmd, params, out, jsonMode)
	if err != nil {
		message := err.Error()
		if p.Home != "" && (strings.HasPrefix(message, "no evidence linked") || strings.HasPrefix(message,
			"inputs changed")) {
			message = strings.ToUpper(message[:1]) + message[1:]
		}
		if jsonMode {
			_ = json.NewEncoder(diagnostics).Encode(object{"error": message})
		} else {
			_, _ = fmt.Fprintln(diagnostics, "Poise ·", err)
		}
		return 2
	}
	if jsonMode {
		enc := json.NewEncoder(out)
		enc.SetEscapeHTML(false)
		if err = enc.Encode(result); err != nil {
			return 2
		}
	} else {
		_, _ = fmt.Fprintln(out, render(cmd, params, result))
	}
	return poise.ExitCode(cmd, result)
}

func withDeadline(a poise.Adapter, timeout time.Duration) poise.Adapter {
	return func(ctx context.Context, r poise.Request) (poise.Response, error) {
		limited, cancel := context.WithTimeout(ctx, timeout)
		defer cancel()
		return a(limited, r)
	}
}

func (p *installation) standalone(args []string) ([]string, error) {
	p.adapter, p.script = os.Getenv("POISE_ADAPTER"), os.Getenv("POISE_ADAPTER_SCRIPT")
	flags := map[string]*string{"--root": &p.root}
	var deadline string
	if args[0] == "check" || args[0] == "approve" {
		flags["--adapter"], flags["--adapter-script"], flags["--timeout"] = &p.adapter, &p.script, &deadline
	}
	out := []string{args[0]}
	for i := 1; i < len(args); i++ {
		flag := args[i]
		if flag == "--discovery" && i+3 < len(args) && args[i+3] == "--" {
			p.parser, p.syntax = args[i+1], args[i+2]
			i += 3
			continue
		}
		dest, ok := flags[flag]
		if !ok {
			out = append(out, flag)
			continue
		}
		i++
		if dest == nil || i >= len(args) || args[i] == "" || strings.HasPrefix(args[i], "-") {
			return nil, fmt.Errorf("missing value or repeated %s", flag)
		}
		*dest = args[i]
		flags[flag] = nil
	}
	if deadline != "" {
		duration, err := time.ParseDuration(deadline)
		if err != nil || duration <= 0 {
			return nil, fmt.Errorf("invalid --timeout")
		}
		p.timeout = duration
	}
	return out, nil
}

func (p installation) multiple(roots []string, cmd string, args []string, out io.Writer, asJSON bool) (object, error) {
	clients := make([]poise.Client, 0, len(roots))
	for _, root := range roots {
		item, err := p.client(root, cmd, out, asJSON)
		if err != nil {
			return nil, err
		}
		clients = append(clients, item)
	}
	return poise.MultiProject(roots, clients, cmd, args)
}
