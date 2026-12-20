#!/usr/bin/env bash
# Prime npm with the two locked packages from this repository's release.
# The workflow token can read these archives without package publishing access.
set -euo pipefail

version=$(node -p "require('./package-lock.json').packages['node_modules/stele-published'].version")
platform=$(node -p 'process.platform + "-" + process.arch')
spec="jensvansteen-stele-spec-$version.tgz"
native="jensvansteen-stele-$platform-$version.tgz"
assets=$(mktemp -d "${RUNNER_TEMP:-${TMPDIR:-/tmp}}/stele-ci.XXXXXXXX")
trap 'rm -f "$assets/$spec" "$assets/$native"; rmdir "$assets"' EXIT

gh release download "v$version" --repo "$GITHUB_REPOSITORY" \
  --pattern "$spec" --pattern "$native" --dir "$assets"
unset GH_TOKEN

node - "$assets/$spec" "$assets/$native" "$platform" <<'NODE'
const { createHash } = require('node:crypto')
const { readFileSync } = require('node:fs')
const { packages } = require('./package-lock.json')
const [spec, native, platform] = process.argv.slice(2)
for (const [file, name] of [[spec, 'stele-published'], [native, '@jensvansteen/stele-' + platform]]) {
  const digest = createHash('sha512').update(readFileSync(file)).digest('base64')
  if ('sha512-' + digest !== packages['node_modules/' + name].integrity) {
    throw new Error('Release archive does not match package-lock.json for ' + name)
  }
}
NODE

npm cache add "$assets/$spec" "$assets/$native"
npm ci --prefer-offline --no-audit
node_modules/.bin/stele --version
