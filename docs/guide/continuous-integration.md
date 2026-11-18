# Continuous integration

Run one command in CI to gate every pull request on your specifications, plans, anchors, and evidence:

```bash
npx stele check --all
```

`stele check --all` checks Verification-IDs and annotations, and runs `stele validate` over the current specifications and every active change. It exits with one code for all of them. See [`stele check`](/reference/cli#stele-check) for its steps.

## GitHub Actions

Stele is installed from GitHub Packages, so the repository needs the `.npmrc` from [Getting started](/guide/getting-started#set-up-a-project) and a classic PAT with `read:packages` and access to all five packages: `@jensvansteen/stele-spec` and its platform packages `@jensvansteen/stele-darwin-arm64`, `-darwin-x64`, `-linux-arm64`, and `-linux-x64`. Store that token in `STELE_PACKAGES_TOKEN` and supply it as `NODE_AUTH_TOKEN` for npm installs. The packages remain under the `jensvansteen` user even though the source repositories moved to `stele-build`; the organization repository's `GITHUB_TOKEN` does not provide that cross-owner package access. Stele's own release workflow uses a classic PAT with both `read:packages` and `write:packages`, also supplied as `GH_TOKEN` for package-visibility checks. See [release secrets](https://github.com/stele-build/stele/blob/main/CONTRIBUTING.md#releases) for the separate package and private-source tokens.

Copy this workflow to `.github/workflows/stele.yml`:

```yaml
name: Stele

on:
  pull_request:
  push:
    branches: [main]

permissions:
  contents: read
  # Installs Stele from GitHub Packages.
  packages: read
  # Only for the summary comment; remove it and the last step to skip it.
  pull-requests: write

jobs:
  stele:
    runs-on: ubuntu-latest
    steps:
      # The summary compares the pull request with its base branch, which
      # needs the history back to where the branch started.
      - uses: actions/checkout@v7
        with:
          fetch-depth: 0
      - uses: actions/setup-node@v7
        with:
          node-version: 24
          cache: npm
      # Go projects: Stele runs Go evidence tests with the Go toolchain.
      # - uses: actions/setup-go@v7
      #   with:
      #     go-version-file: go.mod
      #     cache: true
      # The committed .npmrc points @jensvansteen at GitHub Packages and reads
      # the token from NODE_AUTH_TOKEN.
      - run: npm ci
        env:
          NODE_AUTH_TOKEN: ${{ secrets.STELE_PACKAGES_TOKEN }}
      # Projects with browser e2e evidence, such as Playwright:
      # - uses: actions/cache@v6
      #   with:
      #     path: ~/.cache/ms-playwright
      #     key: playwright-${{ runner.os }}-${{ hashFiles('package-lock.json') }}
      # - run: npx playwright install --with-deps chromium
      - name: Check specifications, plans, anchors, and evidence
        run: npx stele check --all --summary-file artifacts/stele-summary.md --summary-base "${GITHUB_BASE_REF:+origin/$GITHUB_BASE_REF}"
      - name: Keep the verification report, evidence, and summary
        if: ${{ !cancelled() }}
        uses: actions/upload-artifact@v7
        with:
          name: stele-report
          path: |
            artifacts/verification-report.json
            artifacts/test-results.json
            artifacts/stele-summary.md
      - name: Post the Stele summary on the pull request
        if: ${{ !cancelled() && github.event_name == 'pull_request' && github.event.pull_request.head.repo.full_name == github.repository }}
        env:
          GH_TOKEN: ${{ github.token }}
          PR: ${{ github.event.pull_request.number }}
        run: |
          test -f artifacts/stele-summary.md || exit 0
          marker='<!-- stele-summary -->'
          { echo "$marker"; cat artifacts/stele-summary.md; } > "$RUNNER_TEMP/stele-comment.md"
          id=$(gh api --paginate "repos/$GITHUB_REPOSITORY/issues/$PR/comments" \
            --jq ".[] | select(.user.login == \"github-actions[bot]\" and (.body | startswith(\"$marker\"))) | .id" | head -n 1)
          if [ -n "$id" ]; then
            gh api --method PATCH "repos/$GITHUB_REPOSITORY/issues/comments/$id" -F body=@"$RUNNER_TEMP/stele-comment.md" > /dev/null
          else
            gh api --method POST "repos/$GITHUB_REPOSITORY/issues/$PR/comments" -F body=@"$RUNNER_TEMP/stele-comment.md" > /dev/null
          fi
```

- **Node 24** is the Node.js version Stele requires. `cache: npm` caches the npm download cache between runs.
- **Go projects** uncomment `actions/setup-go`, because Stele runs Go evidence tests with `go test`.
- **Browser e2e evidence**, such as Playwright tests, needs the browser on the runner. Uncomment the cache and the install step, and install only the browsers your tests use.
- **The report upload** runs even when the check fails, so the verification report, the evidence, and the summary of the failing run can be downloaded from the workflow run.
- **The summary comment** is optional. It needs `pull-requests: write` and posts only for pull requests from the same repository, because a forked pull request's token cannot comment. Without it, the summary still appears on the job page; see [Summary on the pull request](#summary-on-the-pull-request).

### Findings on the pull request

In GitHub Actions, Stele writes each finding and each failed test as a workflow annotation to standard error, such as:

```text
::error file=tests/todo.test.mts,line=14,title=ANCHOR_DANGLING::An anchor names an ID no specification declares. scn.todo.abcdef012345
```

GitHub shows these inline on the pull request diff, so reviewers see a missing ID, an unapproved plan entry, or a failed test at its line. Stele detects GitHub Actions from `GITHUB_ACTIONS=true`, and Gitea and Forgejo Actions set it too. Paths are relative to the checkout, also when you run Stele with `--root` in a subdirectory.

The annotations follow the report: the first five findings of each code, and one annotation that counts the rest; `--details` annotates every finding. GitHub itself shows only the first 10 errors and 10 warnings of a step inline; the job log and the report file keep the full list.

Annotations change nothing else: standard output, `--json`, report and evidence files, and exit codes are the same. `--quiet` and `--json` keep them. Turn them off with `--annotations=never`, or write them outside GitHub Actions with `--annotations=github`.

### Summary on the pull request

Each run of `check`, `validate`, or `verify` in GitHub Actions appends a Markdown summary to the job's page, the step summary. It leads with what each change does to behavior, so a reviewer sees the pull request's effect before its details:

- **Behavior delta.** Per capability, the requirements and scenarios the change adds (`+`), modifies (`~`), or removes (`−`), with unchanged scenarios of a modified requirement marked `=`. Stele compares Verification-IDs and text with the current specifications. Removed behavior is also listed as breaking.
- **Proof.** Per scenario, the plan approval and each evidence entry's level and status: passed, failed, stale, not run, or missing.
- **Attention.** Breaking changes, findings grouped by diagnostic code, failed tests by name and location, the number of stale tests, and UI capture counts per UI scope.
- **Verdict.** The same verdict and reasons as the terminal report, and the human review state, which never changes the verdict.

**The pull request's own changes first.** In a pull request, `--summary-base` compares the branch with its base branch. The changes whose `openspec/changes/<name>/` directory the pull request adds or edits get their full section; every other active change follows as one line with its verdict, so a change that fails the gate is still named. A change whose anchored code or tests the pull request edits is listed first among them, with the number of those files. `GITHUB_BASE_REF` is set only for pull requests, so a push to `main` gets an empty base and the full summary of every change. The base is passed through an environment variable in quotes, never through `${{ }}`, so a branch name cannot inject commands.

Stele needs the history back to the merge base, hence `fetch-depth: 0`. With the default shallow checkout, or a base that is not fetched, the summary starts with a line saying the pull request's changes could not be determined and shows every change; the log has a warning, and the exit code is unchanged.

`--summary-file PATH` writes the same summary to a file, which the workflow above posts as one pull request comment and updates on every push; the hidden `<!-- stele-summary -->` marker finds it again. Posting the comment stays in the workflow; if you prefer, post the file with `actions/github-script` instead of `gh`. Check runs, review comments, and labels go through [`stele github publish`](#check-runs-review-comments-and-labels), a separate step.

The summary is safe to post and fits GitHub's limits:

- It holds only Stele's own verdicts, states, counts, IDs, titles, test names, and paths. Test output and failure reasons, UI findings and images, attachments, review notes, environment values, and URLs are left out, because a comment is not covered by GitHub's secret masking. The job log and the uploaded report keep the detail.
- Titles are escaped, so a specification cannot inject HTML, links, or mentions.
- It is at most 64,000 bytes. Rows sit in collapsed sections, and when a large change does not fit, Stele leaves out rows from the end and says how many, and the command that shows them.
- It is byte-identical for identical inputs and has no timings.

Turn the step summary off with `--step-summary=never`. See [Pull request summary](/reference/cli#pull-request-summary) for the details.

### Check runs, review comments, and labels

`stele github publish --from DIR` publishes what the gates wrote to GitHub, in a job of its own that holds only the job token:

```yaml
  stele-github:
    needs: stele
    if: ${{ !cancelled() && github.event_name == 'pull_request' && github.event.pull_request.head.repo.full_name == github.repository }}
    runs-on: ubuntu-latest
    permissions:
      checks: write
      contents: read
      issues: write
      packages: read
      pull-requests: write
    steps:
      - uses: actions/checkout@v7
        with:
          fetch-depth: 0
      - uses: actions/setup-node@v7
        with:
          node-version: 24
      - run: npm ci
        env:
          NODE_AUTH_TOKEN: ${{ secrets.STELE_PACKAGES_TOKEN }}
      - uses: actions/download-artifact@v8
        with:
          name: stele-gate
          path: ${{ runner.temp }}/stele-gate
      - run: npx stele github publish --from "$RUNNER_TEMP/stele-gate"
        env:
          GITHUB_TOKEN: ${{ github.token }}
```

The gate job writes one report and one summary per scope, with the same name, such as `stele check --change NAME --report-file stele-gate/NAME.json --summary-file stele-gate/NAME.md` for each active change, and uploads the folder as the `stele-gate` artifact. Publishing then:

- **Check runs.** One check run per scope on the head commit: conclusion `success` for a passed verdict and `failure` otherwise, the summary as its text, and every finding with a source as an annotation on its specification or code line (50 per request, at most 500). A re-run updates the check run. With check runs you may turn the workflow annotations off with `--annotations=never`.
- **Review comments.** It reads the pull request's review comments and maps each comment on a specification line to the scenario or requirement whose block holds it, or to the file, or marks it outdated. The mapping is in the publication document (`--json` or `--output-file`); comment bodies are never copied. Review snapshots carry the same blocks as `sourceRange`, so a review UI maps threads the same way.
- **Labels.** It keeps `stele:plan-approved`, `stele:start-implementation`, `stele:changes-requested`, and `stele:archived` on the pull request in step with the approvals and [agent events](/reference/events) of the changes it touches, and never touches another label. Plan-approved and archived need every touched change; start-implementation and changes-requested need one.
- **Dispatch.** Labels added with the job token start no other workflow. With `"github": {"dispatch": true}` (and `contents: write`), each event file the push added is also sent as a `repository_dispatch` of type `stele.<kind>`, so a workflow such as a coding agent's can start on `stele.plan.approved`. Deduplicate by the payload's `event`: a re-run dispatches again.

Without `GITHUB_TOKEN`, outside GitHub Actions, or for a pull request from a fork, publishing sends nothing, says why, and exits `0`. `--dry-run` plans everything offline. The token is read only from the environment and replaced with `***` in every message. A failed request does not stop the others; the step then exits `2`. `"github": { "checkRuns", "comments", "labels", "dispatch" }` in `stele.config.json` turns each part on or off.

GitHub state never becomes a Stele decision: a GitHub approval, a label, or a comment approves nothing; labels follow Stele's own approvals and events.

The check run name and title, the label colors and descriptions, and how the comment mapping appears on GitHub are placeholders until the GitHub presentation is designed; the check run text is today's pull request summary.

## Keeping recordings and screenshots

Test recordings, traces, screenshots, and UI captures live in the job's workspace and disappear with it. With [`artifactStorage`](/reference/cli#artifact-storage) configured, Stele keeps every visual and evidence asset in a private S3-compatible bucket, once per content, so every specification can be reviewed with its visuals later: Playwright attachments, UI captures, diffs, recordings, accessibility and interaction outputs, design coverage thumbnails, committed baselines, and design images. `stele test`, `stele check`, and `stele ui` commands upload what they record at the end of the run; `stele artifacts push` uploads everything the records and plans reference, to backfill what a run could not store.

```json
"artifactStorage": { "type": "s3", "region": "eu-west-1", "bucket": "acme-stele-artifacts", "prefix": "ci/stele" }
```

```yaml
permissions:
  id-token: write
  contents: read
steps:
  - uses: aws-actions/configure-aws-credentials@v4
    with:
      role-to-assume: arn:aws:iam::123456789012:role/stele-artifacts
      aws-region: eu-west-1
  - run: npx stele check --change "$CHANGE"
  - if: always()
    run: npx stele artifacts push
```

- **Upload is automatic.** A failed upload never changes a test outcome or verdict: each artifact not stored is a warning on standard error and one `::warning` annotation, and the job's result stays the command's own. Set `"upload": "required"` to fail the job when anything is not stored, or `"upload": "manual"` to upload only with `stele artifacts push`.
- **Backfill, always.** The `if: always()` push stores what an interrupted or failing run could not; it sends only `HEAD` requests for what is already stored. It exits with code `1` when an artifact cannot be stored; add `continue-on-error: true` if storage should never block a merge.
- **Least privilege.** Grant `s3:PutObject` and `s3:GetObject` on `arn:aws:s3:::<bucket>/<prefix>/*`, and `s3:ListBucket` on the bucket with an `s3:prefix` condition for `<prefix>/`, so a missing object answers `404` rather than `403`. Stele needs no `s3:DeleteObject`, ACL, lifecycle, or policy permission. Prefer short-lived role credentials through OIDC to stored keys.
- **Links.** `npx stele artifacts url <digest> --expires 10m` prints a presigned link that the runner masks; Stele never writes a link to a record, report, summary, or annotation.
- **Other services.** Cloudflare R2 (`region: auto`) and MinIO (`pathStyle: true`) work with their `endpoint`; export the service's keys as `AWS_ACCESS_KEY_ID` and `AWS_SECRET_ACCESS_KEY`. A service that rejects `If-None-Match` or `x-amz-checksum-sha256` is detected and handled automatically; set `"compatibility": "plain"` for one that ignores them. See [push](/reference/cli#stele-artifacts).

### Hetzner Object Storage

Hetzner Object Storage is S3-compatible. Its endpoint includes the bucket's location, `https://<location>.your-objectstorage.com` with `fsn1` (Falkenstein), `nbg1` (Nuremberg), or `hel1` (Helsinki), and the location is also the signing region ([Hetzner: S3-compatible tools](https://docs.hetzner.com/storage/object-storage/getting-started/using-s3-api-tools/)):

```json
"artifactStorage": {
  "type": "s3",
  "endpoint": "https://fsn1.your-objectstorage.com",
  "region": "fsn1",
  "bucket": "acme-stele-artifacts",
  "prefix": "ci/stele",
  "pathStyle": true
}
```

Create S3 credentials for the project in the Hetzner Console, and store them as repository secrets exported as `AWS_ACCESS_KEY_ID` and `AWS_SECRET_ACCESS_KEY` in the job. Hetzner does not document whether `PUT` honors `If-None-Match` or checksum headers ([supported actions](https://docs.hetzner.com/storage/object-storage/supported-actions/)); the default `compatibility` falls back by itself when they are rejected, and `plain` is safe when in doubt.

### Viewing stored media locally

`stele open` serves each medium from your workspace when you have it, and otherwise fetches it from the bucket, verifies it, and serves it from its own address. It needs the same `artifactStorage` configuration and credentials in the environment of `stele open`, for example a read-only key for the prefix:

```bash
export AWS_ACCESS_KEY_ID=… AWS_SECRET_ACCESS_KEY=…
npx stele open --change my-change
```

Without credentials the review still opens; each missing medium says that credentials are needed instead of showing a broken image. See [Media from artifact storage](/guide/mcp-review#media-from-artifact-storage).

To review exactly what CI stored, rather than what your workspace holds, serve media from the bucket first. Keep the read-only key in a private environment file that is never committed, such as `~/.config/stele/acme.env` with `AWS_ACCESS_KEY_ID=…` and `AWS_SECRET_ACCESS_KEY=…` lines, and load it only into the environment of a subshell that runs the command. For a [remote review](/guide/mcp-review#remote-review-through-tailscale-serve) of the workspace:

```bash
( set -a; . ~/.config/stele/acme.env; set +a
  npx stele open --workspace --media storage --port 7420 --origin https://mac-mini.example.ts.net:7443 --no-browser )
```

With `--media storage`, the workspace file is used only for objects the bucket does not have, and `stele open` refuses to start without `artifactStorage` or credentials. Set `"review": { "media": "storage" }` in `stele.config.json` to make it the project's default; `--media local` overrides it offline.

### Keeping artifacts forever

Stele never deletes, overwrites, expires, or locks an object, and never changes a bucket's lifecycle, versioning, or Object Lock settings. To keep every specification browsable with its visuals:

- **Do not add a lifecycle expiration rule** to the prefix. A record's `remote` outlives any object the bucket expires, and the review then shows that medium as not stored.
- **Object Lock is optional and your decision.** It protects stored objects against deletion, including by someone with the bucket's keys. It must be enabled when the bucket is created and cannot be added later, and a compliance-mode retention cannot be ended early by anyone; governance mode can be lifted by an administrator ([Hetzner: Object Lock retention](https://docs.hetzner.com/storage/object-storage/howto-protect-objects/protect-object-lock-retention/)). Stele works with either mode and never enables it for you.
- Content-addressed keys make the bucket grow only with new content: identical recordings from any run, job, or branch share one object.

## Exit codes

| Code | Meaning |
|---:|---|
| `0` | Every check passed |
| `1` | A check failed: a finding such as an unapproved plan entry or a missing anchor, or a failed test |
| `2` | The command could not run: a bad option, an empty scope, or OpenSpec failing to start |

Gate on the exit code. The step fails on `1` and on `2`.

## Output in CI

- **Plain output.** Without a terminal, Stele prints plain, uncolored lines. It respects `NO_COLOR`, and `--color=never` forces plain output anywhere.
- **Progress** goes to standard error, one line per stage, per finished test file, and per failed test. Standard output holds only the report.
- **`--quiet`** prints only the verdict line and no progress. Annotations still appear.
- **`--json`** prints one deterministic document on standard output for tools. Read it, or the report file, for automation; never parse the human report, which may change between releases. See [Determinism in CI](/reference/cli#determinism-in-ci).

## Pinning

`stele-spec` is a development dependency pinned in `package-lock.json`, so `npm ci` installs the locked version and `npx stele` runs it. CI and every developer check with the same Stele and the same bundled OpenSpec. Upgrade Stele in a pull request, like any other dependency.

## Merge changes complete

`--all` checks every active change under `openspec/changes/` at the implementation stage. A change that is only planned, or implemented in part, fails the gate: its requirements have no anchors yet, or its plan is not approved. Every later pull request would fail too once such a change is on `main`.

So a change reaches `main` approved, implemented, and passing, in one pull request or at the end of a branch:

1. Plan the change on its branch, or in a draft pull request, and get its verification plan approved.
2. Implement it on the same branch until `npx stele check --change <change>` passes.
3. Merge. Archive the change afterwards, or in the same pull request.

Run `npx stele check --all` locally before you push to see what CI will report, and add `--summary-file summary.md --summary-base origin/main` to read the pull request summary it will post; locally, uncommitted and untracked files count as changed too.
