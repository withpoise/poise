<!-- stele: spec v1 -->
## ADDED Requirements

### Requirement: Serve the single-review renderer's listed assets
Verification-ID: req.reviewuiembedding.78f7f969a9cc
The single-review host, started by `stele open` or `stele_open_full_review`, SHALL serve under `full/assets/` only the files that the `full` renderer entry's `manifest.json` lists as `assets/<name>` with an allowed extension, each with the content type of its extension (`font/woff2` for `woff2`), under the same guards and content security policy as every other response. A renderer entry without a `manifest.json` SHALL list no assets. Before listening, the host SHALL require every listed asset to be a regular file inside the renderer, and SHALL refuse a manifest that lists another kind of path. Release builds SHALL embed the pinned `full` entry's `manifest.json` and every file under `assets/` beside its entry files, each matching its pinned digest, and the release check SHALL refuse a `full` entry with a file that is not an entry file, a manifest, an asset, or a type declaration.

#### Scenario: Serve the fonts a single-review page names
Verification-ID: scn.reviewuiembedding.3b740ce6a8a2
- **WHEN** the single-review host runs over a renderer whose `full` manifest lists `assets/InterVariable.woff2` and the page requests it, an unlisted asset in the same directory, and a path that leaves the directory
- **THEN** the host serves the listed font with content type `font/woff2` and the content security policy that allows fonts from the host only, and answers not found for the others

#### Scenario: Refuse an unusable asset manifest
Verification-ID: scn.reviewuiembedding.c40d46e9cf94
- **WHEN** the `full` entry's manifest lists a missing file, a path with a directory or `..`, a file type that is not allowed, or a symbolic link that leaves the renderer
- **THEN** the host names the problem and does not listen

#### Scenario: Embed the single-review fonts in a release
Verification-ID: scn.reviewuiembedding.3d736acc1cc0
- **WHEN** a release build embeds a pinned renderer whose `full` entry lists fonts, or the pin names a stray file in its `full` entry
- **THEN** the embedded `full` entry holds its manifest, fonts, and license with the pinned bytes, and the release check fails on the stray file before any executable is produced
