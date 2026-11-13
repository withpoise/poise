# Planned-screens release handoff (maintainer only)

## Decision and current pins

Release order: **adapters → review UI → core with the new renderer pin**. Do not publish core with its old embedded UI and call the coordinated feature complete.

- Adapter discovery already conforms to its installed core 0.1.0-rc.15 contract: a member may omit designs. Ship the Paper/Figma acceptance first; existing hosts can immediately show missing coverage.
- The UI can ship against its existing core 0.1.0-rc.28 snapshot fixtures. It preserves supplied messages; it does not parse UI plans or require a new response field. Keep that pin and all canonical fixture provenance unchanged for this release.
- Current core embeds `review-ui-v0.1.0-rc.15`, revision db71be1. It must be repinned to the newly released renderer archive before the coordinated core release. The new archive digest, per-file manifest and merge revision do not exist yet; never substitute a feature-branch source SHA, fabricated digest or an unverified local build in the production pin.
- Core's invalid-plan HTTP 400 is explicitly approved by jensvs on 13 November. No-plan remains HTTP 404. This error semantics update needs the new core binary; the UI release alone cannot make an older host diagnose invalid fields.

Candidate versions after checking unused tags: adapters **0.1.3**, renderer **0.1.0-rc.16**, core **0.1.0-rc.35**. These are a handoff proposal, not reservations or releases; use a later unused candidate if another thread has taken one. The package versions on these feature branches are intentionally not bumped: release prep belongs on each final reviewed merge revision.

All commands below are for jensvs AFTER review/merge. The agent does not merge, create tags/releases, publish packages or open PRs.

## 1. Adapters

In a clean reviewed stele-adapters main checkout, update every public `packages/*/package.json` version together to the chosen adapter version (do not change package scope/registry). Regenerate the pnpm lockfile, then:

```sh
export MISE_GO_VERSION=1.24.13 MISE_GOLANGCI_LINT_VERSION=2.13.2
pnpm install --frozen-lockfile
pnpm verify
node tooling/release.ts --tag v0.1.3
# Commit/review version preparation before tagging the resulting main revision.
git tag -a v0.1.3 -m v0.1.3
git push origin refs/tags/v0.1.3
```

The existing tag workflow is the ONLY package publisher and targets GitHub Packages. Do not invoke npm publish manually. Use stele-build/stele-adapters as the repository for Actions inspection. Verify the published Paper/Figma version using the package visibility/check step documented in tooling/release.ts. The default consumer Stele pin need not change for planned-screen discovery; updating it later is a separate full artifact install/conformance check, not a fabricated pin to this core branch.

## 2. Private review UI archive

Use a clean reviewed stele-ui main checkout (leave `.planned-screens-evidence/` in the development worktree, not the release checkout). Prepare the chosen renderer version in `packages/review-ui/package.json`, both root version entries in its package-lock.json, and `releaseVersion` in `packages/review-ui/scripts/release.mts`. Before releasing, update the release tool's legacy repository string from jensvansteen/stele-ui to stele-build/stele-ui. Keep the package private and preserve its existing core artifact pin. Commit/review that preparation.

With a private-release read credential supplied through existing credential tooling as GH_TOKEN (never print or save it):

```sh
git tag -a review-ui-v0.1.0-rc.16 -m review-ui-v0.1.0-rc.16
cd packages/review-ui
npm ci
npm run check
node --test test/package/release.test.mts
npm run release:preflight
ps_release_dir=$(mktemp -d)
npm pack --ignore-scripts --pack-destination "$ps_release_dir" --cache "$ps_release_dir/npm-cache"
ps_ui_archive="$ps_release_dir/stele-review-ui-0.1.0-rc.16.tgz"
ps_ui_sha=$(shasum -a 256 "$ps_ui_archive" | awk '{print $1}')
npm run release:verify -- "$ps_ui_archive" "$ps_ui_sha"
git push origin refs/tags/review-ui-v0.1.0-rc.16
gh release create review-ui-v0.1.0-rc.16 "$ps_ui_archive" --repo stele-build/stele-ui --verify-tag --prerelease --title review-ui-v0.1.0-rc.16 --notes "SHA-256: $ps_ui_sha"
```

Download into a fresh directory, verify the same SHA-256 and release manifest again. Do not npm-publish this private renderer. Existing tags/assets are immutable.

## 3. Core repin and release

After the UI release exists, in a clean reviewed core main checkout download its exact archive using interactive zsh/gh. Replace `internal/stele/review-ui.pin.json` using only the verified bytes and actual release manifest:

```sh
ps_ui_dir=$(mktemp -d)
gh release download review-ui-v0.1.0-rc.16 --repo stele-build/stele-ui --pattern stele-review-ui-0.1.0-rc.16.tgz --dir "$ps_ui_dir"
export PS_UI_ARCHIVE="$ps_ui_dir/stele-review-ui-0.1.0-rc.16.tgz"
python3 - <<'PYCODE'
import hashlib, json, os, subprocess
from pathlib import Path
archive = Path(os.environ['PS_UI_ARCHIVE'])
manifest = json.loads(subprocess.check_output(['tar', '-xOzf', str(archive), 'package/review-ui.manifest.json']))
assert manifest['version'] == '0.1.0-rc.16'
assert manifest['supportedReviewSnapshotVersions'] == [1]
pin = {'repository': 'stele-build/stele-ui', 'tag': 'review-ui-v' + manifest['version'],
       'asset': archive.name, 'assetSha256': hashlib.sha256(archive.read_bytes()).hexdigest(), 'manifest': manifest}
Path('internal/stele/review-ui.pin.json').write_text(json.dumps(pin, indent=2) + '\n')
PYCODE
node scripts/review-ui-release.mts verify "$PS_UI_ARCHIVE"
```

Check the annotated tag's peeled commit equals `manifest.buildRevision`; the release build also enforces this. Prepare the chosen core package version and lockfile together, move the Unreleased notes to that version, and commit/review the repin/version preparation. Run the full gate, docs build and normal release workflow (which additionally verifies the pinned renderer, private archive and installed-package browser harness):

```sh
export MISE_GO_VERSION=1.24.13 MISE_GOLANGCI_LINT_VERSION=2.13.2
npm ci
npm run verify
npm run docs:build
# Only after all release checks and review have passed on the exact main commit:
git tag -a v0.1.0-rc.35 -m v0.1.0-rc.35
git push origin refs/tags/v0.1.0-rc.35
```

Inspect the existing core release workflow in stele-build/stele; do not publish packages by hand. Its embedded-renderer release checks require the existing STELE_RELEASE_TOKEN CI secret, never a credential committed to this pin. After release, perform a real consumer smoke journey: a Paper/Figma screen with `{}` appears missing in both variants, required gaps emit UI_DESIGN_MISSING, adding a real frame behaves normally, no-plan shows its reason, and invalid design.digest is named in the error.

## Deferred pin updates

No UI or adapters → new-core pin bump is necessary to break a schema dependency: the inventory/snapshot shapes did not change. If desired AFTER the core release, repin each consumer to its actual released spec/platform archive digests and merge SHA, use its normal installer, sync fixtures from that pinned artifact only, and rerun conformance/fixtures checks. Never hand-edit canonical fixture files. Core → new-UI pin is the required coordinated-release step and cannot be truthfully filled before that release exists.

## Core candidate coordination

The existing local Stele PM handoff `agp-nested-junit-rc34.md` targets the AGP fix at core rc.34. Keep that hotfix candidate available; the coordinated planned-screens core release is proposed for rc.35 (or the next unused candidate jensvs selects). No version is reserved, tagged or published here. Do not delay the independent AGP hotfix for the private renderer release.
