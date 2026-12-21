// Command goquality provides repository-local quality gates for Go source.
package main

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

const requiredCoverage = 100

// corePackage is the Go verifier core, which must be fully covered. The
// coverage run tests every Go package once, with the race detector, and
// counts only the core's statements.
const corePackage = "github.com/stele-build/stele/internal/stele/"

// coveragePackages are the packages the coverage run tests besides the core,
// whose tests run in shards.
var coveragePackages = []string{"./cmd/...", "./tools/..."}

// corePackagePath is the core's package directory, where its tests run.
const corePackagePath = "./internal/stele"

// The race detector slows the suite several times over, and the maintainer's
// Mac also runs CI and other builds: Go's default ten-minute limit would stop
// a slow machine, not a hung test. A shard runs about a quarter of the core's
// tests, so twenty minutes leaves several times its usual run.
const (
	packageTimeout = "30m"
	shardTimeout   = "20m"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(arguments []string, stdout, stderr io.Writer) int {
	if len(arguments) != 1 {
		if !writef(stderr, "usage: goquality <format|coverage>\n") {
			return 2
		}
		return 2
	}

	switch arguments[0] {
	case "format":
		return checkFormat(stderr)
	case "coverage":
		return checkCoverage(stdout, stderr)
	default:
		if !writef(stderr, "unknown quality check %q\n", arguments[0]) {
			return 2
		}
		return 2
	}
}

func checkFormat(stderr io.Writer) int {
	var paths bytes.Buffer
	command := exec.Command("gofmt", "-l", "cmd", "internal", "tests", "tools")
	command.Stdout = &paths
	command.Stderr = stderr
	if err := command.Run(); err != nil {
		return commandExitCode(err)
	}

	unformatted := strings.TrimSpace(paths.String())
	if unformatted == "" {
		return 0
	}
	if !writef(stderr, "Go files need formatting:\n%s\n", unformatted) {
		return 2
	}
	return 1
}

func checkCoverage(stdout, stderr io.Writer) int {
	temporaryDirectory, err := os.MkdirTemp("", "stele-coverage-")
	if err != nil {
		writef(stderr, "%v\n", err)
		return 2
	}
	defer func() {
		_ = os.RemoveAll(temporaryDirectory) // Cleanup is best-effort after the verdict is known.
	}()

	profiles, code := testCore(temporaryDirectory, stdout, stderr)
	if code != 0 {
		return code
	}
	rest := filepath.Join(temporaryDirectory, "rest.coverage")
	arguments := append([]string{"test", "-race", "-timeout=" + packageTimeout, "-coverprofile=" + rest},
		coveragePackages...)
	command := exec.Command("go", arguments...)
	command.Stdout = stdout
	command.Stderr = stderr
	if err := command.Run(); err != nil {
		return commandExitCode(err)
	}

	covered, total, err := readCoverage(append(profiles, rest)...)
	if err != nil {
		writef(stderr, "%v\n", err)
		return 2
	}
	if total == 0 || covered != total {
		percentage := 0.0
		if total > 0 {
			percentage = float64(covered) / float64(total) * requiredCoverage
		}
		message := "Go verifier core statement coverage is %.2f%% (%d/%d); required: 100%%.\n"
		if !writef(stderr, message, percentage, covered, total) {
			return 2
		}
		return 1
	}

	if !writef(stdout, "Go verifier core statement coverage: 100.0%% (%d/%d).\n", covered, total) {
		return 2
	}
	return 0
}

// testCore builds the core's race-enabled, coverage-instrumented test binary
// once, then runs its tests in shards at the same time, each writing its own
// coverage profile. One package's tests run one at a time inside its test
// binary, so the shards are what lets the core use more than one core.
func testCore(directory string, stdout, stderr io.Writer) ([]string, int) {
	binary := filepath.Join(directory, "stele.test")
	build := exec.Command("go", "test", "-c", "-race", "-cover", "-o", binary, corePackagePath)
	build.Stdout, build.Stderr = stdout, stderr
	if err := build.Run(); err != nil {
		return nil, commandExitCode(err)
	}
	var listed bytes.Buffer
	list := exec.Command(binary, "-test.list", ".")
	list.Dir, list.Stdout, list.Stderr = corePackagePath, &listed, stderr
	if err := list.Run(); err != nil {
		return nil, commandExitCode(err)
	}
	shards := shardTests(testNames(listed.String()), shardCount(runtime.NumCPU()))
	profiles := make([]string, len(shards))
	codes := make([]int, len(shards))
	outputs := make([]bytes.Buffer, len(shards))
	var running sync.WaitGroup
	for index, names := range shards {
		profiles[index] = filepath.Join(directory, fmt.Sprintf("shard-%d.coverage", index+1))
		running.Add(1)
		go func() {
			defer running.Done()
			started := time.Now()
			shard := exec.Command(binary, "-test.run", "^("+strings.Join(names, "|")+")$",
				"-test.coverprofile", profiles[index], "-test.timeout", shardTimeout)
			shard.Dir, shard.Stdout, shard.Stderr = corePackagePath, &outputs[index], &outputs[index]
			if err := shard.Run(); err != nil {
				codes[index] = commandExitCode(err)
			}
			fmt.Fprintf(&outputs[index], "core shard %d/%d: %d tests in %s\n", index+1, len(shards), len(names),
				time.Since(started).Round(time.Second))
		}()
	}
	running.Wait()
	worst := 0
	for index := range shards {
		if codes[index] != 0 {
			_, _ = stderr.Write(outputs[index].Bytes())
		} else {
			_, _ = stdout.Write(lastLine(outputs[index].String()))
		}
		worst = max(worst, codes[index])
	}
	return profiles, worst
}

// testNames keeps the test functions of a test binary's -test.list output.
func testNames(listed string) []string {
	names := make([]string, 0)
	for line := range strings.SplitSeq(listed, "\n") {
		if strings.HasPrefix(line, "Test") {
			names = append(names, strings.TrimSpace(line))
		}
	}
	slices.Sort(names)
	return names
}

// Use half the processors, up to four shards. A three-core hosted Mac needs
// two shards to finish the race-enabled suite within the per-shard timeout.
func shardCount(processors int) int {
	if processors == 3 {
		return 2
	}
	if processors >= 8 {
		return 4
	}
	return max(processors/2, 1)
}

// shardTests deals the sorted names round-robin into at most count shards,
// leaving out empty ones.
func shardTests(names []string, count int) [][]string {
	shards := make([][]string, min(count, len(names)))
	for index, name := range names {
		shards[index%len(shards)] = append(shards[index%len(shards)], name)
	}
	return shards
}

// lastLine returns the last line of an output, with its newline.
func lastLine(output string) []byte {
	trimmed := strings.TrimRight(output, "\n")
	return []byte(trimmed[strings.LastIndex(trimmed, "\n")+1:] + "\n")
}

// readCoverage counts the core's covered and total statements over every
// profile. A block that several profiles hold, such as a shard's, counts once,
// and as covered when any profile ran it.
func readCoverage(paths ...string) (int, int, error) {
	blocks := map[string]coverageBlock{}
	for _, path := range paths {
		profile, err := os.Open(path)
		if err != nil {
			return 0, 0, fmt.Errorf("open coverage profile: %w", err)
		}
		parseErr := readBlocks(profile, corePackage, blocks)
		closeErr := profile.Close()
		if parseErr != nil {
			return 0, 0, parseErr
		}
		if closeErr != nil {
			return 0, 0, fmt.Errorf("close coverage profile: %w", closeErr)
		}
	}
	covered, total := countBlocks(blocks)
	return covered, total, nil
}

// coverageBlock is one block of a coverage profile: its statements, and
// whether any run executed it.
type coverageBlock struct {
	statements int
	executed   bool
}

// parseCoverage counts the covered and total statements of the files whose
// import path starts with prefix.
func parseCoverage(profile io.Reader, prefix string) (int, int, error) {
	blocks := map[string]coverageBlock{}
	if err := readBlocks(profile, prefix, blocks); err != nil {
		return 0, 0, err
	}
	covered, total := countBlocks(blocks)
	return covered, total, nil
}

// readBlocks adds the blocks of one profile whose import path starts with
// prefix.
func readBlocks(profile io.Reader, prefix string, blocks map[string]coverageBlock) error {
	scanner := bufio.NewScanner(profile)
	if !scanner.Scan() || !strings.HasPrefix(scanner.Text(), "mode:") {
		return fmt.Errorf("coverage profile has no mode header")
	}
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) < 3 {
			return fmt.Errorf("invalid coverage record %q", scanner.Text())
		}
		if !strings.HasPrefix(fields[0], prefix) {
			continue
		}
		statements, err := strconv.Atoi(fields[len(fields)-2])
		if err != nil {
			return fmt.Errorf("parse statement count: %w", err)
		}
		executions, err := strconv.Atoi(fields[len(fields)-1])
		if err != nil {
			return fmt.Errorf("parse execution count: %w", err)
		}
		block := blocks[fields[0]]
		blocks[fields[0]] = coverageBlock{statements: statements, executed: block.executed || executions > 0}
	}
	if err := scanner.Err(); err != nil {
		return fmt.Errorf("read coverage profile: %w", err)
	}
	return nil
}

func countBlocks(blocks map[string]coverageBlock) (int, int) {
	covered, total := 0, 0
	for _, block := range blocks {
		total += block.statements
		if block.executed {
			covered += block.statements
		}
	}
	return covered, total
}

func commandExitCode(err error) int {
	var exitError *exec.ExitError
	if errors.As(err, &exitError) {
		return exitError.ExitCode()
	}
	return 2
}

func writef(writer io.Writer, format string, arguments ...any) bool {
	_, err := fmt.Fprintf(writer, format, arguments...)
	return err == nil
}
