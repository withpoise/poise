package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunRejectsInvalidCommands(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name      string
		arguments []string
		message   string
	}{
		{name: "missing", message: "usage:"},
		{name: "unknown", arguments: []string{"unknown"}, message: "unknown quality check"},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			var stderr bytes.Buffer
			if exitCode := run(test.arguments, &bytes.Buffer{}, &stderr); exitCode != 2 {
				t.Fatalf("exit code = %d, want 2", exitCode)
			}
			if !strings.Contains(stderr.String(), test.message) {
				t.Fatalf("stderr = %q, want text %q", stderr.String(), test.message)
			}
		})
	}
}

func TestParseCoverage(t *testing.T) {
	t.Parallel()

	profile := strings.NewReader("mode: atomic\ncore/example.go:1.1,2.2 3 1\ncore/example.go:4.1,5.2 2 0\n" +
		"other/tool.go:1.1,2.2 7 0\n")
	covered, total, err := parseCoverage(profile, "core/")
	if err != nil {
		t.Fatal(err)
	}
	if covered != 3 || total != 5 {
		t.Fatalf("coverage = %d/%d, want 3/5", covered, total)
	}
}

func TestParseCoverageRejectsInvalidProfiles(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name    string
		profile string
	}{
		{name: "missing header"},
		{name: "short record", profile: "mode: set\ninvalid\n"},
		{name: "invalid statements", profile: "mode: set\nexample.go:1.1,2.2 nope 1\n"},
		{name: "invalid executions", profile: "mode: set\nexample.go:1.1,2.2 1 nope\n"},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			if _, _, err := parseCoverage(strings.NewReader(test.profile), ""); err == nil {
				t.Fatal("parseCoverage() error = nil, want an error")
			}
		})
	}
}

func TestShardsDealTestsRoundRobin(t *testing.T) {
	t.Parallel()

	names := testNames("TestB\nBenchmarkX\nTestA\nExampleY\nTestC\nok  \t0.1s\n")
	if strings.Join(names, ",") != "TestA,TestB,TestC" {
		t.Fatalf("names = %v", names)
	}
	shards := shardTests(names, 2)
	if len(shards) != 2 || strings.Join(shards[0], ",") != "TestA,TestC" || strings.Join(shards[1], ",") != "TestB" {
		t.Fatalf("shards = %v", shards)
	}
	if shards := shardTests(names[:1], 4); len(shards) != 1 {
		t.Fatalf("an empty shard was kept: %v", shards)
	}
	for processors, want := range map[int]int{1: 1, 2: 1, 3: 1, 4: 2, 6: 3, 8: 4, 16: 4} {
		if got := shardConcurrency(processors); got != want {
			t.Fatalf("shardConcurrency(%d) = %d, want %d", processors, got, want)
		}
	}
	if got := string(lastLine("one\ntwo\n")); got != "two\n" {
		t.Fatalf("lastLine = %q", got)
	}
}

func TestShardProfilesCountEachBlockOnce(t *testing.T) {
	t.Parallel()

	directory := t.TempDir()
	write := func(name, content string) string {
		path := filepath.Join(directory, name)
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		return path
	}
	first := write("first", "mode: atomic\n"+corePackage+"a.go:1.1,2.2 3 1\n"+corePackage+"a.go:4.1,5.2 2 0\n")
	second := write("second", "mode: atomic\n"+corePackage+"a.go:1.1,2.2 3 0\n"+corePackage+"a.go:4.1,5.2 2 4\n"+
		"other/tool.go:1.1,2.2 7 0\n")
	covered, total, err := readCoverage(first, second)
	if err != nil || covered != 5 || total != 5 {
		t.Fatalf("coverage = %d/%d, %v; want 5/5", covered, total, err)
	}
	if _, _, err := readCoverage(filepath.Join(directory, "missing")); err == nil {
		t.Fatal("a missing profile was read")
	}
	if _, _, err := readCoverage(write("broken", "no header\n")); err == nil {
		t.Fatal("a profile without a header was read")
	}
}
