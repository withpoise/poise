// Command poise inspects projects, executes trusted adapters and replays reports.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/stele-build/stele/internal/poise"
	"github.com/stele-build/stele/poise/ci"
)

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

func readEvidence(root, report string) (poise.Evidence, error) {
	if report == "" {
		return poise.LastEvidence(root)
	}
	raw, err := os.ReadFile(report)
	if err != nil {
		return poise.Evidence{}, err
	}
	var e poise.Evidence
	err = json.Unmarshal(raw, &e)
	return e, err
}

func setup(args []string) (poise.Setup, error) {
	var dir, workflow string
	for _, arg := range args {
		switch {
		case arg == "--json":
		case arg == "--ci" && workflow == "":
			workflow = ci.Workflow
		case dir == "" && arg != "" && arg[0] != '-':
			dir = arg
		default:
			return poise.Setup{}, fmt.Errorf("usage: poise init [PATH] [--ci]")
		}
	}
	if dir == "" {
		dir = "."
	}
	return poise.Init(dir, workflow)
}

func replay(args []string, out, diagnostics io.Writer) int {
	report, err := replayReport(args)
	if err != nil {
		_ = json.NewEncoder(diagnostics).Encode(object{"schema": 1, "error": err.Error()})
		return 2
	}
	if json.NewEncoder(out).Encode(report) != nil {
		return 2
	}
	if !report.Passed {
		return 1
	}
	return 0
}

func replayReport(args []string) (poise.Result, error) {
	flags := flag.NewFlagSet("replay", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.Bool("json", true, "JSON output")
	last := flags.Bool("last", false, "last saved evidence")
	report := flags.String("run", "", "trusted check JSON")
	root := flags.String("root", ".", "project directory")
	if err := flags.Parse(args); err != nil {
		return poise.Result{}, err
	}
	if flags.NArg() != 0 || *last == (*report != "") {
		return poise.Result{}, fmt.Errorf("usage: poise replay [--root DIR] (--last | --run REPORT)")
	}
	graph, err := poise.Inspect(*root)
	if err != nil {
		return poise.Result{}, err
	}
	evidence, err := readEvidence(*root, *report)
	if err != nil {
		return poise.Result{}, err
	}
	return poise.Replay(graph, evidence)
}
