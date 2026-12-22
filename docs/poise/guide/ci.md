# Run in CI

Use the same pinned CLI and linked tests on your machine and in GitHub Actions. Start with the [hotel example](/guide/quickstart) after you’ve repaired the split.

## Add the workflow

From the project root, run the following command and review the new file.

```sh
npx poise init --ci
```

Poise writes `.github/workflows/poise.yml`. It preserves an existing Poise configuration and refuses to replace a different workflow at that path.

The generated job uses Node.js 24 on Ubuntu. It runs on pushes, pull requests and manual dispatch. The essential steps are easy to repeat locally.

```sh
npm ci --include=dev --ignore-scripts
./node_modules/.bin/poise doctor
./node_modules/.bin/poise check --json
```

Commit the workflow, `package.json`, `package-lock.json`, `.poise/config.json`, declarations, documents, code and tests. Exclude `node_modules/` and `.poise/.local/`.

## Read the result

Use the command’s exit code to gate the job. A successful rule verifier alone is insufficient. A journey can still fail, or changed wording may require review. The JSON field `passed` reports the combined outcome.

On a test branch, repeat the [deliberate regression](/guide/quickstart#break-the-rule). Confirm that GitHub shows a failed check, then restore the organiser comparison and check again. To block merging on failure, select this job as a required check in your repository settings.

## Adapt to your project

Add setup steps for any required services, browser binaries or build outputs. The starter skips npm lifecycle scripts. Review what your own dependencies require. Run only trusted projects with appropriate permissions and keep secrets out of untrusted pull request jobs.

For a comparison with an earlier revision, fetch the base commit in CI and pass its Git reference to [`poise check --base`](/reference/cli#compare-revisions).
