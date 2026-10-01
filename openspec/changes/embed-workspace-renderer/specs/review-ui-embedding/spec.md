<!-- stele: spec v1 -->
## ADDED Requirements

### Requirement: Embed the browser workspace renderer
Verification-ID: req.reviewuiembedding.f0696ddccc66
A Stele release build SHALL embed the pinned renderer's `workspace` entry beside its `full` entry: `workspace/index.js`, `workspace/stylex.css`, `workspace/manifest.json`, and every asset that manifest lists, each matching its pinned digest. The renderer pin SHALL list exactly the `compact`, `full`, `mcp`, and `workspace` entries, and its workspace entry SHALL contain those three files and otherwise only `assets/` files; a pin or release archive that does not SHALL fail the build before any executable is produced. Installed Stele SHALL serve `stele open --workspace` without `--renderer` from the embedded workspace entry, without npm or network access. `--renderer DIR` SHALL still select a local renderer build instead of the embedded one. A build without an embedded renderer SHALL refuse `stele open --workspace` without `--renderer` before listening, with exit code `2` and a message naming `--renderer`.

#### Scenario: Open the embedded workspace from an installed release
Verification-ID: scn.reviewuiembedding.026de439a264
- **WHEN** Stele installed from a release package with the embedded renderer, with no npm and no network access, runs `stele open --workspace --no-browser` in a project
- **THEN** it prints the workspace URL, and the page, `workspace/index.js`, and `workspace/stylex.css` load from the host with bytes matching the pinned workspace digests

#### Scenario: Refuse a renderer pin without a workspace entry
Verification-ID: scn.reviewuiembedding.cff3974e3e08
- **WHEN** the renderer pin lists only the `compact`, `full`, and `mcp` entries, its workspace entry lacks `index.js`, `stylex.css`, or `manifest.json` or names a file outside `assets/`, or the release archive lacks a pinned workspace file
- **THEN** the release check fails and names the problem, and no executable is built

#### Scenario: Prefer a local renderer over the embedded one
Verification-ID: scn.reviewuiembedding.11272fd6979e
- **WHEN** a build with the embedded renderer runs `stele open --workspace --renderer DIR` with a local renderer build whose workspace files differ from the embedded ones
- **THEN** the host serves the workspace files from DIR

#### Scenario: Refuse the workspace in a build without a renderer
Verification-ID: scn.reviewuiembedding.044c138db60c
- **WHEN** a build without an embedded renderer runs `stele open --workspace` without `--renderer`
- **THEN** the command names `--renderer`, opens no port, starts no browser, and exits with code `2`
