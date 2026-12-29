package main

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/stele-build/stele/internal/poise"
)

const linkUsage = `poise link FILE.md:LINE --code FILE[#EXPORT] --test "FILE[#TEST TITLE]" [--id ID] [--dry-run]`

var lineRef = regexp.MustCompile("^(.+):([1-9][0-9]*)$")

func discovery(dir, exe, script string) poise.Discovery {
	return func(req poise.Scan) (poise.Findings, error) {
		var out poise.Findings
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		if !filepath.IsAbs(exe) || !filepath.IsAbs(script) {
			return out, fmt.Errorf("use absolute discovery executable and script paths")
		}
		if err := exchange(ctx, dir, exe, []string{script}, req, &out); err != nil {
			return out, err
		}
		if out.Schema != 1 {
			return out, fmt.Errorf("unsupported discovery schema")
		}
		if out.Error != "" {
			return out, errors.New(out.Error)
		}
		return out, nil
	}
}

type projectFlags map[string][]string

func (f projectFlags) one(key string) string {
	if len(f[key]) == 0 {
		return ""
	}
	return f[key][0]
}

func parseProject(command string, args []string) (projectFlags, error) {
	flags := projectFlags{}
	allowed := map[string]bool{"--root": true, "--json": false}
	usage := poise.ShowUsage
	if command == "link" {
		allowed["--code"], allowed["--test"], allowed["--id"], allowed["--dry-run"] = true, true, true, false
		usage = "Usage: " + linkUsage
	} else {
		allowed["--rule"], allowed["--run"], allowed["--last"], allowed["--expand"] = true, true, false, false
	}
	for i := 0; i < len(args); i++ {
		key, value := args[i], "yes"
		takes, known := allowed[key]
		switch {
		case !strings.HasPrefix(key, "-") && key != "":
			key, value = "file", key
		case !known:
			return nil, errors.New(usage)
		case takes:
			i++
			if i == len(args) || args[i] == "" || strings.HasPrefix(args[i], "-") {
				return nil, errors.New(usage)
			}
			value = args[i]
		}
		if len(flags[key]) > 0 && key != "--code" && key != "--test" {
			return nil, errors.New(usage)
		}
		flags[key] = append(flags[key], value)
	}
	return flags, nil
}

func projectCommand(command string, args []string) (any, error) {
	if command == "init" {
		return setup(args)
	}
	var exe, script string
	if len(args) >= 4 && args[0] == "--discovery" && args[3] == "--" {
		exe, script, args = args[1], args[2], args[4:]
	}
	f, err := parseProject(command, args)
	if err != nil {
		return nil, err
	}
	dir := f.one("--root")
	if dir == "" {
		dir = "."
	}
	var scan poise.Discovery
	if exe != "" {
		scan = discovery(dir, exe, script)
	}
	if command == "show" {
		if f["--last"] != nil && f["--run"] != nil {
			return nil, errors.New(poise.ShowUsage)
		}
		return poise.Show(dir, poise.ShowOptions{
			File: f.one("file"), Rule: f.one("--rule"), Last: f["--last"] != nil,
			Run: f.one("--run"), Languages: languages(dir), Expand: f["--expand"] != nil, Discover: scan,
		})
	}
	ref := lineRef.FindStringSubmatch(f.one("file"))
	if ref == nil || f["--code"] == nil || f["--test"] == nil {
		return nil, errors.New("usage: " + linkUsage)
	}
	line, err := strconv.Atoi(ref[2])
	if err != nil {
		return nil, err
	}
	return poise.Link(dir, poise.LinkOptions{
		File: ref[1], Line: line, ID: f.one("--id"), Code: f["--code"],
		Tests: f["--test"], DryRun: f["--dry-run"] != nil, Discover: scan,
	})
}
