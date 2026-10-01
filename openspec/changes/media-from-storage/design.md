## Context

See `proposal.md` for why. Today, after `stored-media` and `browser-workspace-host`:

- `ReviewMedia` (`review_host_media.go`) collects the references a scope makes to a digest and eagerly reads the first local file that qualifies into `match.local`; without one, `match.served` is the first reference and `match.storage` the project's `artifactStorage`.
- `reviewHostHandler.media` (`review_host.go`) serves `match.local` when present and otherwise calls `reviewStoredMedia.fetch` (`review_host_storage.go`), which checks configuration and credentials, serializes fetches per digest, reuses a verified file already in the session directory, and records a failure per digest. `status` reports `local`, `storage`, or `unavailable` from that memory and sends no request. The session directory is removed on stop, interrupt, and idle timeout.
- Scoped and `--workspace` hosts share `reviewHostHandler`, its `stored` session, and the `media/` and `api/media/` routes.
- `stele.config.json` `review` is decoded strictly by `parseReviewPeople` (`review_host_remote.go`) on every command; it holds only `remote.people`. `stele open` options are checked in `checkOpenOptions` and `openCommand` (`open.go`).
- `readArtifactCredentials(artifactLookup)` and `reviewMediaUnavailable` already decide, without a request, whether storage is configured and credentials are present.

## Goals / Non-Goals

**Goals:**

- A reviewer can choose that what the browser shows is what the bucket holds, with local files used only for objects never stored.
- The choice is per host invocation and per project, with the command line winning.
- A misconfigured storage choice fails loudly at startup instead of quietly serving local files.
- No change to `local` mode, to snapshots, or to the renderer contract beyond one optional status field.

**Non-Goals:**

- Prefetching, a persistent cache across sessions, or restoring fetched files into the workspace.
- A `storage-only` mode that never serves local files (see Open Questions).
- Changing upload behavior, keys, or the `artifact-storage` capability.
- Renderer presentation of the source; the status route already lets a renderer show it.

## Decisions

### 1. Two values, one setting, command line overrides

`--media local|storage` and `review.media` (`"local"` | `"storage"`). Resolution is: the option when given, otherwise the setting, otherwise `local`. `review.media` is validated with the rest of `review` on every command, so a typo surfaces in any command with exit code `2`, like other configuration errors.

- *Alternative: `--media-from-storage` boolean.* Cannot override a configured `storage` back to `local` without a second flag.
- *Alternative: a setting under `artifactStorage`.* That section describes the bucket and uploads, shared by CI; where the review host reads media is a reviewing preference, next to `review.remote`.

### 2. Storage first, local only on `404`

In `storage` mode the host resolves a medium in this order: a verified session file; else one fetch; on `200` with verified bytes, serve them; on `404`, serve the qualifying local file (digest-checked, as today); on anything else (`403`, `5xx`, network error, redirect, oversize, digest mismatch, unserved type), the medium is unavailable with `storage-failed`. `ReviewMedia` stops reading the local file eagerly in `storage` mode, so a medium served from storage never reads the workspace copy.

- Falling back on every failure would hide exactly what a reviewer chose `storage` to see: a bucket that is unreachable, unreadable to their key, or holding wrong bytes.
- *Alternative: fall back to local on any failure.* Friendlier offline, but indistinguishable from `local` mode in the browser unless the renderer reads the status; offline reviewers can use `local`.
- *Alternative: storage only, never local.* Breaks review of fresh, not yet uploaded evidence (a local `stele test` run before its upload, or with `upload: manual`); the maintainer asked for local on absence.

### 3. Refuse an unusable `storage` choice at startup

`stele open` checks configuration and credentials with the existing no-request checks before it resolves the renderer, listens, or prints a URL, so the refusal is testable without an embedded renderer. Exit code `2`, a message naming `artifactStorage` or the missing variables and, for credentials, pointing to an environment file loaded into the command's environment. Credentials expiring later (session tokens) are runtime `storage-failed`, not a startup error.

- *Alternative: start and report `credentials-missing` per medium.* That is the `local` fallback's behavior; for an explicit `storage` choice it would show an empty review with no explanation in today's renderer.

### 4. Status from session memory, never a request

The status route keeps sending no request in both modes, as `stored-media` requires. In `storage` mode, `source` is `storage` for a medium held from storage or not yet asked for (it will be fetched first), `local` after a `404` with a qualifying local file, and `unavailable` with the existing reasons otherwise; `stored` is present once the session knows (`true` held, `false` after `404`). The session remembers the last `404` per digest for the status only; the media route fetches again on the next request, so an object the run action uploads during the session is then served from storage.

- *Alternative: a presigned `HEAD` in the status route for a definitive `stored` before the first view.* Contradicts the `stored-media` rule that the status sends no request, needs a second presigned method, and adds a request per status call; the renderer asks for the status after the medium loads or fails, when the session already knows.
- *Alternative: the status fetches the object.* Downloads a large recording just to answer a status call.

### 5. Same cache, same session

Fetched objects stay in the existing session directory, keyed by digest, reused for every later request and range, and removed on stop. Nothing new is written into the project or outside the session directory.

## Risks / Trade-offs

- [The first view of every medium waits for a full download, even when a local copy exists] → The reviewer chose it; later views and ranges come from the session file; `local` remains the default.
- [Offline or with an expired key, `storage` mode shows nothing] → Intended and visible through `storage-failed`; the guide says to use `local` offline.
- [A `404` is retried on every media request] → One request per view of an object that is not stored, bounded by what the reviewer opens; keeps a mid-session upload visible.
- [Config validation on every command rejects a bad `review.media`] → Same as `review.remote`; the message names the setting.
- [Archive order] → This change adds requirements to the in-flight `review-host` capability and builds on `stored-media`'s stored media requirement; archive it after both.

## Open Questions

- Should the status in `storage` mode carry `stored` before the first view (via a `HEAD`), as the request suggested `stored: true|false` always? This plan reports it once the session has asked the bucket, keeping the no-request rule of `stored-media`; confirm or ask for the `HEAD`.
- Should non-`404` storage failures fall back to local files with a warning instead of making the medium unavailable? This plan does not fall back.
