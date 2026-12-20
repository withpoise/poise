//go:build integration

package tests

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// These tests guard this repository's two CI gates and the workflow that the
// user guide offers. They read the fixed structure of these files line by
// line, because the repository has no YAML library, and fail loudly when that
// structure changes. They are ordinary tests: YAML and documentation cannot
// carry Stele anchors.

const (
	selfGateRun   = "run: npm run verify:self"
	changeGateRun = "run: npm run check:changes"
	guideCheckRun = "run: npx stele check --all --summary-file artifacts/stele-summary.md " +
		"--summary-base \"${GITHUB_BASE_REF:+origin/$GITHUB_BASE_REF}\""
	fullHistory       = "fetch-depth: 0"
	guideNodeLine     = "node-version: 24"
	guidePackages     = "packages: read"
	guideInstallToken = "NODE_AUTH_TOKEN: ${{ secrets.STELE_PACKAGES_TOKEN }}"
	linuxRunner       = "runs-on: ubuntu-latest"
	selfGateJob       = "  self-verify:"
	changeGateJob     = "  check-changes:"
	stepCondition     = "if:"
	continueOnErr     = "continue-on-error"
	trustedPRGuard    = "if: github.event_name == 'push' || " +
		"github.event.pull_request.head.repo.full_name == github.repository"
	summaryJob     = "  pr-summary:"
	githubJob      = "  stele-github:"
	githubJobGuard = "if: ${{ !cancelled() && github.event_name == 'pull_request' && " +
		"github.event.pull_request.head.repo.full_name == github.repository }}"
	summaryJobGuard = "if: ${{ !cancelled() && github.event_name == 'pull_request' && " +
		"github.event.pull_request.head.repo.full_name == github.repository && !github.event.pull_request.draft }}"
	summaryMarker     = "<!-- stele-summary -->"
	summaryForkGuard  = "github.event.pull_request.head.repo.full_name == github.repository"
	summaryUpload     = "uses: actions/upload-artifact@v7"
	summaryDownload   = "uses: actions/download-artifact@v8"
	summaryArtifact   = "name: stele-pr-summary"
	summaryOptOut     = "--step-summary=never"
	macRunner         = "runs-on: macos-26"
	summaryPermission = "pull-requests: write"
	summaryOrdering   = `for file in "${files[@]}"; do if grep -q '^### ' "$file"; then cat "$file"; echo; fi; done`
	scriptBase        = "--summary-base"
	scriptBaseBranch  = "process.env.GITHUB_BASE_REF"
)

func TestContinuousIntegrationRunsBothGates(t *testing.T) {
	root := testRepositoryRoot(t)
	workflow := readText(t, filepath.Join(root, ".github", "workflows", "ci.yml"))
	if problems := ciGateProblems(workflow); len(problems) > 0 {
		t.Fatalf("ci.yml: %s", strings.Join(problems, "; "))
	}
	for name, broken := range map[string]string{
		"without verify:self":    strings.Replace(workflow, selfGateRun, "run: true", 1),
		"without the check step": strings.Replace(workflow, changeGateRun, "run: true", 1),
		"without the self job":   strings.Replace(workflow, selfGateJob, "  other:", 1),
		"without the check job":  strings.Replace(workflow, changeGateJob, "  other:", 1),
		"on a local runner":      replaceInJob(workflow, changeGateJob, macRunner, "runs-on: [self-hosted, stele-mac]"),
		"on GitHub's Linux":      replaceInJob(workflow, selfGateJob, macRunner, linuxRunner),
		"in a matrix":            replaceInJob(workflow, selfGateJob, macRunner, "runs-on: ${{ matrix.os }}"),
		"with a weaker job condition": replaceInJob(workflow, changeGateJob, trustedPRGuard,
			"if: github.event_name == 'push'"),
		"without the fork guard": replaceInJob(workflow, selfGateJob, trustedPRGuard, ""),
		"allowed to fail": strings.Replace(workflow, changeGateRun,
			changeGateRun+"\n        continue-on-error: true", 1),
		"skipped by a condition": strings.Replace(workflow, selfGateRun,
			selfGateRun+"\n        if: github.event_name == 'push'", 1),
		"without pull requests": strings.Replace(workflow, "  pull_request:", "  workflow_dispatch:", 1),
		"without main pushes":   strings.Replace(workflow, "    branches: [main]", "    branches: [dev]", 1),
		"without the step summary": strings.Replace(workflow, changeGateRun,
			changeGateRun+"\n        env:\n          STELE_ARGS: "+summaryOptOut, 1),
		"without the comment job": strings.Replace(workflow, summaryJob, "  other-summary:", 1),
		"with a secret in the comment job": replaceInJob(workflow, summaryJob, "GH_TOKEN: ${{ github.token }}",
			"GH_TOKEN: ${{ secrets.STELE_RELEASE_TOKEN }}"),
		"with wider comment permissions": replaceInJob(workflow, summaryJob, "contents: read", "contents: write"),
		"without the GitHub job":         strings.Replace(workflow, githubJob, "  other-github:", 1),
		"with a secret in the GitHub job": replaceInJob(workflow, githubJob, "GITHUB_TOKEN: ${{ github.token }}",
			"GITHUB_TOKEN: ${{ secrets.STELE_RELEASE_TOKEN }}"),
		"with wider GitHub permissions": replaceInJob(workflow, githubJob, "contents: read", "contents: write"),
		"with the GitHub job for forks": replaceInJob(workflow, githubJob,
			" && github.event.pull_request.head.repo.full_name == github.repository", ""),
		"without publishing":            replaceInJob(workflow, githubJob, "github publish --from", "true"),
		"with the comment job on Linux": replaceInJob(workflow, summaryJob, macRunner, linuxRunner),
		"commenting on drafts": replaceInJob(workflow, summaryJob,
			" && !github.event.pull_request.draft", ""),
		"without the summary upload": replaceInJob(workflow, changeGateJob, summaryArtifact, "name: other"),
		"with an old download": replaceInJob(workflow, summaryJob, summaryDownload,
			"uses: actions/download-artifact@v4"),
		"checking out one commit": replaceInJob(workflow, changeGateJob, fullHistory, "fetch-depth: 1"),
		"posting summaries in name order": replaceInJob(workflow, summaryJob, summaryOrdering,
			`for file in "${files[@]}"; do cat "$file"; echo; done`),
	} {
		if len(ciGateProblems(broken)) == 0 {
			t.Errorf("the ci.yml guard misses a workflow %s", name)
		}
	}

	script := readText(t, filepath.Join(root, "scripts", "check-changes.mjs"))
	if problems := checkChangesScriptProblems(script); len(problems) > 0 {
		t.Fatalf("check-changes.mjs: %s", strings.Join(problems, "; "))
	}
	for name, broken := range map[string]string{
		"without the base":        strings.ReplaceAll(script, scriptBase, "--other"),
		"without the base branch": strings.ReplaceAll(script, scriptBaseBranch, "process.env.OTHER"),
	} {
		if len(checkChangesScriptProblems(broken)) == 0 {
			t.Errorf("the check-changes.mjs guard misses a script %s", name)
		}
	}

	var manifest struct {
		Scripts map[string]string `json:"scripts"`
	}
	readJSONFile(t, filepath.Join(root, "package.json"), &manifest)
	if manifest.Scripts["stele"] != "npm run build --silent && ./dist/stele" ||
		manifest.Scripts["verify:self"] != "npm run build --silent && stele check --specs" ||
		manifest.Scripts["check:changes"] != "npm run build --silent && node scripts/check-changes.mjs" {
		t.Fatalf("package.json gate scripts: stele = %q, verify:self = %q, check:changes = %q",
			manifest.Scripts["stele"], manifest.Scripts["verify:self"], manifest.Scripts["check:changes"])
	}
}

func TestContinuousIntegrationGuideOffersTheGate(t *testing.T) {
	guide := readText(t, filepath.Join(testRepositoryRoot(t), "docs", "guide", "continuous-integration.md"))
	if problems := guideWorkflowProblems(guide); len(problems) > 0 {
		t.Fatalf("continuous-integration.md: %s", strings.Join(problems, "; "))
	}
	for name, broken := range map[string]string{
		"without the check":         strings.Replace(guide, guideCheckRun, "run: npm test", 1),
		"with another Node":         strings.Replace(guide, guideNodeLine, "node-version: 22", 1),
		"with no YAML block":        strings.ReplaceAll(guide, "```yaml", "```text"),
		"without the marker":        strings.ReplaceAll(guide, summaryMarker, "<!-- other -->"),
		"without permission":        strings.Replace(guide, "  "+summaryPermission, "  pull-requests: read", 1),
		"posting from forks":        strings.Replace(guide, " && "+summaryForkGuard, "", 1),
		"without the history":       strings.Replace(guide, fullHistory, "fetch-depth: 1", 1),
		"without package access":    strings.Replace(guide, "  "+guidePackages, "  packages: none", 1),
		"without the install token": strings.Replace(guide, guideInstallToken, "CI: true", 1),
	} {
		if len(guideWorkflowProblems(broken)) == 0 {
			t.Errorf("the guide guard misses a workflow %s", name)
		}
	}
}

// replaceInJob replaces the first occurrence of old within one job.
func replaceInJob(workflow, job, old, replacement string) string {
	original := strings.TrimRight(block(workflow, job), "\n")
	return strings.Replace(workflow, original, strings.Replace(original, old, replacement, 1), 1)
}

// ciGateProblems lists what is missing from the two gates of ci.yml: each
// runs in its own job on GitHub-hosted macOS for trusted pull requests and
// pushes to main.
// Forked PRs cannot receive the private renderer token, and the gate steps
// cannot be skipped or allowed to fail without failing their jobs.
func ciGateProblems(workflow string) []string {
	problems := make([]string, 0)
	triggers := block(workflow, "on:")
	if !containsLine(triggers, "  pull_request:") {
		problems = append(problems, "no pull_request trigger")
	}
	if !strings.Contains(triggers, "  push:\n    branches: [main]\n") {
		problems = append(problems, "no trigger for pushes to main")
	}
	jobs := block(workflow, "jobs:")
	for _, gate := range []struct{ job, run, name string }{
		{selfGateJob, selfGateRun, "verify:self"},
		{changeGateJob, changeGateRun, "the check"},
	} {
		job := block(jobs, gate.job)
		if job == "" {
			problems = append(problems, "no "+strings.TrimSpace(gate.job)+" job")
			continue
		}
		if !containsLine(job, macRunner) || strings.Contains(job, "matrix") {
			problems = append(problems, gate.name+" does not run on hosted macOS only")
		}
		found := false
		for _, step := range jobSteps(job) {
			if !containsLine(step, gate.run) {
				continue
			}
			found = true
			if strings.Contains(step, stepCondition) || strings.Contains(step, continueOnErr) {
				problems = append(problems, gate.name+" may be skipped or fail without failing its job")
			}
		}
		if !found {
			problems = append(problems, "the "+strings.TrimSpace(gate.job)+" job does not "+gate.run)
		}
		if strings.Contains(job, summaryOptOut) {
			problems = append(problems, gate.name+" turns the step summary off")
		}
		jobHeader, _, _ := strings.Cut(job, "steps:")
		guardCount := 0
		for line := range strings.SplitSeq(jobHeader, "\n") {
			if strings.HasPrefix(strings.TrimSpace(line), stepCondition) {
				if strings.TrimSpace(line) != trustedPRGuard {
					problems = append(problems, "the "+strings.TrimSpace(gate.job)+" job has an unsafe condition")
				}
				guardCount++
			}
		}
		if guardCount != 1 {
			problems = append(problems, "the "+strings.TrimSpace(gate.job)+" job lacks exactly one trusted PR guard")
		}
	}
	problems = append(problems, summaryJobProblems(jobs)...)
	return append(problems, githubJobProblems(jobs)...)
}

// githubJobProblems lists what is missing from the job that publishes to
// GitHub: it runs on hosted macOS after check-changes for trusted pull requests,
// with only the job token and the permissions its publications need, and
// never with a repository secret.
func githubJobProblems(jobs string) []string {
	problems := make([]string, 0)
	job := block(jobs, githubJob)
	if job == "" {
		return []string{"no stele-github job"}
	}
	if !containsLine(job, macRunner) || !containsLine(job, "needs: check-changes") || !containsLine(job,
		githubJobGuard) {
		problems = append(problems,
			"the stele-github job does not run on hosted macOS after check-changes for trusted pull requests")
	}
	permissions := strings.TrimSpace(block(job, "    permissions:"))
	if permissions != "permissions:\n      checks: write\n      contents: read\n      issues: write\n"+
		"      pull-requests: write" {
		problems = append(problems, "the stele-github job has other permissions than it needs")
	}
	if strings.Contains(job, "secrets.") || !strings.Contains(job, "GITHUB_TOKEN: ${{ github.token }}") {
		problems = append(problems, "the stele-github job does not use only the job token")
	}
	if strings.Contains(jobs, "name: stele-binary") ||
		!containsLine(job, `run: go build -trimpath -o "$RUNNER_TEMP/stele" ./cmd/stele`) {
		problems = append(problems, "the publishing job must build locally without sharing the embedded renderer")
	}
	if !strings.Contains(job, "github publish --from") {
		problems = append(problems, "the stele-github job does not publish")
	}
	return problems
}

// summaryJobProblems lists what is missing from the job that posts the pull
// request summary: it runs on hosted macOS for trusted, non-draft pull requests,
// after check-changes uploads the summaries, with only the job token and the
// permission to comment, and never with a repository secret.
func summaryJobProblems(jobs string) []string {
	problems := make([]string, 0)
	if !containsLine(block(jobs, changeGateJob), summaryUpload) ||
		!containsLine(block(jobs, changeGateJob), summaryArtifact) {
		problems = append(problems, "check-changes does not upload the pull request summaries")
	}
	if !containsLine(block(jobs, changeGateJob), fullHistory) {
		problems = append(problems, "check-changes checks out without the history its summaries compare with")
	}
	job := block(jobs, summaryJob)
	if job == "" {
		return append(problems, "no pr-summary job")
	}
	if !containsLine(job, macRunner) || !containsLine(job, "needs: check-changes") {
		problems = append(problems, "the pr-summary job does not run on hosted macOS after check-changes")
	}
	if !containsLine(job, summaryJobGuard) {
		problems = append(problems, "the pr-summary job lacks the trusted, non-draft pull request guard")
	}
	permissions := strings.TrimSpace(block(job, "    permissions:"))
	if permissions != "permissions:\n      contents: read\n      "+summaryPermission {
		problems = append(problems, "the pr-summary job has other permissions than contents: read and "+
			summaryPermission)
	}
	if strings.Contains(job, "secrets.") {
		problems = append(problems, "the pr-summary job receives a secret")
	}
	if !containsLine(job, summaryDownload) || !strings.Contains(job, summaryMarker) {
		problems = append(problems, "the pr-summary job does not download the summaries and post them with the marker")
	}
	if !containsLine(job, summaryOrdering) {
		problems = append(problems, "the pr-summary job does not post the full summaries before the one-line ones")
	}
	return problems
}

// checkChangesScriptProblems lists what is missing from the script of the
// check-changes gate: in a pull request, it compares each change's summary
// with the base branch.
func checkChangesScriptProblems(script string) []string {
	if !strings.Contains(script, scriptBase) || !strings.Contains(script, scriptBaseBranch) {
		return []string{"the script does not compare the summaries with the pull request's base branch"}
	}
	return nil
}

// guideWorkflowProblems lists what is missing from the guide's workflow.
func guideWorkflowProblems(guide string) []string {
	_, workflow, found := strings.Cut(guide, "```yaml\n")
	if !found {
		return []string{"no YAML workflow block"}
	}
	workflow, _, _ = strings.Cut(workflow, "```")
	problems := make([]string, 0)
	if !containsLine(workflow, guideCheckRun) {
		problems = append(problems, "the workflow does not run npx stele check --all")
	}
	if !containsLine(workflow, fullHistory) {
		problems = append(problems, "the workflow does not check out the history the summary compares with")
	}
	if !containsLine(workflow, guidePackages) || !containsLine(workflow, guideInstallToken) {
		problems = append(problems, "the workflow cannot install Stele from GitHub Packages")
	}
	if !containsLine(workflow, guideNodeLine) {
		problems = append(problems, "the workflow does not use Node 24")
	}
	if !containsLine(workflow, summaryPermission) || !strings.Contains(workflow, summaryMarker) ||
		!strings.Contains(workflow, summaryForkGuard) {
		problems = append(problems, "the workflow does not post the summary comment for trusted pull requests only")
	}
	return problems
}

// block returns the lines from a heading line to the next line with the same
// or less indentation.
func block(content, heading string) string {
	lines := strings.Split(content, "\n")
	indent := len(heading) - len(strings.TrimLeft(heading, " "))
	for index, line := range lines {
		if line != heading {
			continue
		}
		end := index + 1
		for end < len(lines) && (strings.TrimSpace(lines[end]) == "" ||
			len(lines[end])-len(strings.TrimLeft(lines[end], " ")) > indent) {
			end++
		}
		return strings.Join(lines[index:end], "\n") + "\n"
	}
	return ""
}

// jobSteps splits a job into its steps, each starting at "      - ".
func jobSteps(job string) []string {
	steps := make([]string, 0)
	for line := range strings.SplitSeq(job, "\n") {
		if strings.HasPrefix(line, "      - ") {
			steps = append(steps, "")
		}
		if len(steps) > 0 {
			steps[len(steps)-1] += line + "\n"
		}
	}
	return steps
}

// runsOnlyOn reports whether the content has a runs-on line and every one of
// them is wanted.
func runsOnlyOn(content, wanted string) bool {
	found := false
	for line := range strings.SplitSeq(content, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "runs-on:") {
			if trimmed != wanted {
				return false
			}
			found = true
		}
	}
	return found
}

// containsLine reports whether a line, without its indentation and after an
// optional list marker, is exactly the wanted text and is not a comment.
func containsLine(content, wanted string) bool {
	for line := range strings.SplitSeq(content, "\n") {
		trimmed := strings.TrimPrefix(strings.TrimSpace(line), "- ")
		if trimmed == strings.TrimSpace(wanted) {
			return true
		}
	}
	return false
}

func readText(t *testing.T, path string) string {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(content)
}

const (
	publishRun     = `NPM_CONFIG_USERCONFIG="$RUNNER_TEMP/publish.npmrc" node scripts/publish-packages.mts release`
	visibilityRun  = "run: node scripts/package-visibility.mts"
	platformPack   = "node scripts/platform-packages.mts release"
	releaseCreate  = `gh release create "$GITHUB_REF_NAME" \`
	publishToken   = "NODE_AUTH_TOKEN: ${{ secrets.STELE_PACKAGES_TOKEN }}"
	registryLine   = `export const registry = "https://npm.pkg.github.com";`
	publishOrder   = "export const packageNames: readonly string[] = [...platforms.map(platformPackage), mainPackage];"
	tagMapping     = `const tag = version.includes("-") ? "next" : "latest";`
	publishLoop    = "for (const name of packageNames) {"
	registryOption = `return spawnSync("npm", [...arguments_, "--registry", registry], { encoding: "utf8" });`
)

// releaseFiles are the release workflow and the scripts that publish.
type releaseFiles struct{ workflow, publish, distribution string }

// @verifies scn.distribution.553b0099d9cc.unit
func TestReleaseWorkflowPublishesOnlyToGitHubPackages(t *testing.T) {
	root := testRepositoryRoot(t)
	files := releaseFiles{
		workflow:     readText(t, filepath.Join(root, ".github", "workflows", "release.yml")),
		publish:      readText(t, filepath.Join(root, "scripts", "publish-packages.mts")),
		distribution: readText(t, filepath.Join(root, "scripts", "distribution.mts")),
	}
	if problems := releaseProblems(files); len(problems) > 0 {
		t.Fatalf("release: %s", strings.Join(problems, "; "))
	}
	withWorkflow := func(old, replacement string) releaseFiles {
		broken := files
		broken.workflow = strings.Replace(files.workflow, old, replacement, 1)
		return broken
	}
	// npm ci also reads GitHub Packages with the package token, so the
	// mutation targets the publish step's token.
	publishStep := "      - name: Publish to GitHub Packages\n        env:\n          "
	visibilityStep := "      - name: Require every package to be private\n        env:\n" +
		"          GH_TOKEN: ${{ secrets.STELE_PACKAGES_TOKEN }}\n        " + visibilityRun + "\n"
	for name, broken := range map[string]releaseFiles{
		"requesting an OIDC token": withWorkflow("  packages: write\n", "  packages: write\n  id-token: write\n"),
		"without packages: write":  withWorkflow("  packages: write\n", "  packages: read\n"),
		"publishing to npmjs": withWorkflow(publishRun,
			publishRun+"\n          npm publish release/x.tgz --registry https://registry.npmjs.org"),
		"staging on npm":                withWorkflow(publishRun, publishRun+"\n          npm stage publish"),
		"on older macOS":                withWorkflow(macRunner, "runs-on: macos-15"),
		"on GitHub's Linux":             withWorkflow(macRunner, linuxRunner),
		"in a matrix":                   withWorkflow(macRunner, "runs-on: ${{ matrix.os }}"),
		"on any self-hosted runner":     withWorkflow(macRunner, "runs-on: self-hosted"),
		"without the platform packages": withWorkflow(platformPack, "true"),
		"without the publish step":      withWorkflow(publishRun, "true"),
		"with the org job token": withWorkflow(publishStep+publishToken,
			publishStep+"NODE_AUTH_TOKEN: ${{ secrets.GITHUB_TOKEN }}"),
		"without the package token": withWorkflow(publishStep+publishToken,
			publishStep+"NODE_AUTH_TOKEN: ${{ secrets.NPM_TOKEN }}"),
		"without the visibility check": withWorkflow(visibilityStep, ""),
		"with a skippable visibility check": withWorkflow(visibilityRun,
			visibilityRun+"\n        continue-on-error: true"),
		"checking visibility after the release": {strings.Replace(files.workflow, visibilityStep, "", 1) +
			visibilityStep, files.publish, files.distribution},
		"with another registry": {files.workflow, files.publish, strings.Replace(files.distribution,
			registryLine, `export const registry = "https://registry.npmjs.org";`, 1)},
		"publishing the main package first": {files.workflow, files.publish, strings.Replace(files.distribution,
			publishOrder, "export const packageNames: readonly string[] = "+
				"[mainPackage, ...platforms.map(platformPackage)];", 1)},
		"mapping a prerelease to latest": {
			files.workflow,
			strings.Replace(files.publish, tagMapping, `const tag = version.includes("-") ? "latest" : "next";`, 1),
			files.distribution,
		},
		"publishing without the registry": {
			files.workflow,
			strings.Replace(files.publish, registryOption,
				`return spawnSync("npm", arguments_, { encoding: "utf8" });`, 1),
			files.distribution,
		},
	} {
		if len(releaseProblems(broken)) == 0 {
			t.Errorf("the release guard misses a release %s", name)
		}
	}
	if !strings.Contains(files.workflow, visibilityStep) {
		t.Fatalf("release.yml does not contain the expected visibility step:\n%s", visibilityStep)
	}
}

// releaseProblems lists how the release could publish anywhere but GitHub
// Packages, out of order, under the wrong tag, from a runner other than the
// GitHub-hosted macOS, or without checking that every package is private before
// the GitHub Release exists.
func releaseProblems(files releaseFiles) []string {
	problems := make([]string, 0)
	workflow := files.workflow
	for _, forbidden := range []string{"id-token", "registry.npmjs.org", "npm publish", "npm stage", "self-hosted"} {
		if strings.Contains(workflow, forbidden) {
			problems = append(problems, "the workflow contains "+forbidden)
		}
	}
	if !containsLine(block(workflow, "permissions:"), "packages: write") {
		problems = append(problems, "the workflow lacks packages: write")
	}
	if !runsOnlyOn(workflow, macRunner) {
		problems = append(problems, "the workflow does not run only on hosted macOS")
	}
	position := map[string]int{}
	for index, step := range jobSteps(block(workflow, "jobs:")) {
		for _, marker := range []string{platformPack, publishRun, visibilityRun, releaseCreate} {
			if containsLine(step, marker) {
				position[marker] = index + 1
				if marker != releaseCreate && (strings.Contains(step, stepCondition+" ") ||
					strings.Contains(step, continueOnErr)) {
					problems = append(problems, "a publishing step may be skipped or fail without failing the job")
				}
			}
		}
		if containsLine(step, publishRun) && !containsLine(step, publishToken) {
			problems = append(problems, "the publish step does not use the package token")
		}
	}
	order := []string{platformPack, publishRun, visibilityRun, releaseCreate}
	for index, marker := range order {
		if position[marker] == 0 {
			problems = append(problems, "the workflow lacks "+marker)
		} else if index > 0 && position[marker] <= position[order[index-1]] {
			problems = append(problems, marker+" does not follow "+order[index-1])
		}
	}
	for _, line := range []string{tagMapping, publishLoop, registryOption} {
		if !containsLine(files.publish, line) {
			problems = append(problems, "publish-packages.mts lacks "+line)
		}
	}
	for _, line := range []string{registryLine, publishOrder} {
		if !containsLine(files.distribution, line) {
			problems = append(problems, "distribution.mts lacks "+line)
		}
	}
	return problems
}

// TestReleaseReusesOnlyCIsSuccessOnTheTaggedCommit keeps the release's gate:
// it may skip npm run verify only when CI succeeded on main for this exact
// commit, and runs the gate itself otherwise.
func TestReleaseReusesOnlyCIsSuccessOnTheTaggedCommit(t *testing.T) {
	workflow := readText(t, filepath.Join(testRepositoryRoot(t), ".github", "workflows", "release.yml"))
	for _, required := range []string{
		"actions/workflows/ci.yml/runs?head_sha=$GITHUB_SHA&branch=main&event=push&status=success",
		"- if: steps.ci.outputs.passed != 'true'\n        run: npm run verify",
		"git merge-base --is-ancestor \"$GITHUB_SHA\" origin/main",
	} {
		if !strings.Contains(workflow, required) {
			t.Errorf("release.yml lacks %q", required)
		}
	}
	if runs := strings.Count(workflow, "run: npm run verify\n"); runs != 1 {
		t.Errorf("release.yml runs npm run verify %d times, want exactly one conditional run", runs)
	}
}
