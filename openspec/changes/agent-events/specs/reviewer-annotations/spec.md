<!-- stele: spec v1 -->
## Purpose

Let a person leave short notes on a change, a requirement, a scenario, a scenario step, or any text while reviewing, as context a coding agent picks up while it works with them. A note is held by the host the person works with, never in the repository, and never decides anything.

## ADDED Requirements

### Requirement: Hold annotations outside the repository
Verification-ID: req.reviewerannotations.33e524f14215

An annotation SHALL be a JSON object `{ "id", "change"?, "anchor", "note", "author", "createdAt" }`, where `anchor` is `{ "kind", "id"?, "path", "line"?, "quote"?, "prefix"?, "suffix"? }`, `kind` is `change`, `requirement`, `scenario`, `step`, or `text`, `id` is the Verification-ID the anchor belongs to, `path` is a slash path relative to the project root, `quote` is the annotated text with the `prefix` and `suffix` text around it, `author` is the reviewer name of the surface that created it, and `createdAt` is the UTC time in RFC 3339 with milliseconds.

Stele SHALL hold a project's annotations in one JSON document `{ "schemaVersion": 1, "annotations": [...] }`, listed oldest first, in a file named for the hexadecimal SHA-256 digest of the project's absolute root path with symbolic links resolved, in the user's state directory and never inside the project: `~/Library/Application Support/Stele/annotations/` on macOS, `$XDG_STATE_HOME/stele/annotations/` on Linux (`~/.local/state` when the variable is unset), and `Stele/annotations/` below the user configuration directory elsewhere. Every change to the document SHALL be written under a project lock through a temporary file and a rename. A project without a document has no annotations. A document that cannot be read or has another schema version SHALL be refused by name and left unchanged. Annotations SHALL never be written to, read from, or committed with the project.

#### Scenario: Store an annotation outside the project
Verification-ID: scn.reviewerannotations.1d30e412a708

- **WHEN** an annotation is created for a project whose state directory is a temporary directory
- **THEN** the document named for the project's root digest exists in that directory and lists the annotation, and no file below the project's root was created or changed

#### Scenario: Keep the annotations of two projects apart
Verification-ID: scn.reviewerannotations.1af282d01644

- **WHEN** an annotation is created in one project and another project's annotations are listed
- **THEN** the other project lists none, and each project's document has its own file name

#### Scenario: Refuse a store that cannot be read
Verification-ID: scn.reviewerannotations.9183b796842e

- **WHEN** a project's document holds text that is not JSON, and another's names schema version `2`
- **THEN** listing and creating refuse each, name the file, and leave both files byte-identical

### Requirement: Create annotations that name real text
Verification-ID: req.reviewerannotations.1f52e798d1f0

Stele SHALL create an annotation only when its anchor fits its kind and names something that exists: a `requirement` anchor needs the Verification-ID of a requirement and a `scenario` or `step` anchor that of a scenario, a `change` anchor needs the annotation's `change` to be an active change, and a `text` anchor may carry a Verification-ID. A Verification-ID SHALL be declared by the current specifications or by an active change, the annotation's own `change` when it names one; otherwise creating SHALL be refused naming it. The `path` SHALL be a relative path that stays inside the project, also through a symbolic link; an absolute path, a path that leaves the project, and a link that resolves outside it SHALL be refused. A `line` SHALL be a positive whole number, a `quote` at most 2,000 characters, a `prefix` and a `suffix` at most 500 characters each, and the note 1 to 4,000 characters of plain text. A refused annotation SHALL write nothing. A created one SHALL get a new unique `id`, the time, and the author the creating surface names.

#### Scenario: Annotate a scenario step
Verification-ID: scn.reviewerannotations.60ac5e4984fc

- **WHEN** a reviewer annotates a step of a scenario of a change, naming the scenario's Verification-ID, the file, the step's line, the step's text as the quote, and the note "Say which input is rejected"
- **THEN** the annotation is stored with a new `id`, the time, and the reviewer's name, and listing the change's annotations returns it

#### Scenario: Refuse an unknown Verification-ID
Verification-ID: scn.reviewerannotations.8921350d881b

- **WHEN** an annotation names a Verification-ID that no specification or active change declares, and another names a requirement's ID with kind `scenario`
- **THEN** both are refused, the first naming the unknown ID, and the store is unchanged

#### Scenario: Refuse a path outside the project
Verification-ID: scn.reviewerannotations.f89977291f6a

- **WHEN** an annotation names the path `../notes.md`, another an absolute path, and a third a project file that is a symbolic link to a file outside the project
- **THEN** all three are refused and nothing is stored

#### Scenario: Refuse a note or text that does not fit
Verification-ID: scn.reviewerannotations.de9b889d7a21

- **WHEN** an annotation has an empty note, a note of 4,001 characters, or a quote of 2,001 characters
- **THEN** each is refused and nothing is stored

### Requirement: Re-resolve an annotation's anchor against the current text
Verification-ID: req.reviewerannotations.d9fc0d8a4669

Listing annotations SHALL add to each one `current`: `{ "status", "path", "line", "text", "fallback"? }`, found from the working tree and never written back. The block of a requirement or scenario SHALL be found by its Verification-ID, wherever its specification file is now. With a `quote`, Stele SHALL look for it inside that block, or in the anchor's `path` when the anchor has no Verification-ID, counting only occurrences whose preceding text ends with the `prefix` and whose following text starts with the `suffix` when those are set. An occurrence on the stored `line` (or any occurrence when no line is stored) gives status `matches`; one elsewhere, the nearest to the stored line, gives `moved` with its line; `text` is the quoted line or lines. Without a match, when the Verification-ID resolves, the status SHALL be `changed`, `fallback` the anchor's block kind (`requirement` or `scenario`), `line` the block's heading line, and `text` the block's current text. An anchor whose Verification-ID no longer resolves, or whose file does not exist or lies outside the project, SHALL be `missing`. An anchor without a Verification-ID whose file exists but holds no match SHALL be `changed` with an empty `text`. An anchor without a quote SHALL match while its block or file exists.

#### Scenario: Follow text that moved
Verification-ID: scn.reviewerannotations.490fa97d793c

- **WHEN** lines are added above an annotated step, the step's text occurs twice in the file, and the stored prefix and suffix belong to the second occurrence
- **THEN** the annotation is listed with status `moved`, the line of the second occurrence, and that text, and the stored annotation is unchanged

#### Scenario: Fall back to the scenario when the quote changed
Verification-ID: scn.reviewerannotations.44cc651fc761

- **WHEN** an annotated step is reworded so the quote no longer occurs, and the scenario moved to another specification file
- **THEN** the annotation is listed with status `changed`, fallback `scenario`, the scenario's current path and heading line, and the scenario's current text

#### Scenario: Flag an anchor whose file and ID are gone
Verification-ID: scn.reviewerannotations.f1a918fbffd9

- **WHEN** the file of a `text` anchor is deleted, and a scenario anchor's scenario is removed from every specification while its file remains
- **THEN** the first is listed with status `missing`, the second with status `missing`, and both keep their stored anchors

### Requirement: Never let an annotation decide anything
Verification-ID: req.reviewerannotations.00552ac9c79a

An annotation SHALL be context for an agent and nothing else. No operation on annotations SHALL write an approval, a review decision, a UI mapping approval, an archive, an event, or any file of the project. No digest, review snapshot, plan approval, attention item, verdict, or exit code of `check`, `verify`, `validate`, `test`, or `review` SHALL depend on annotations. Every document that lists annotations, from the workspace host, the command line, and MCP, SHALL carry `notice`: "An annotation is context for an agent, never a decision. It changes no stage."

#### Scenario: Leave digests and verdicts unchanged
Verification-ID: scn.reviewerannotations.2edbd2c01957

- **WHEN** annotations are created, listed, and cleared for a change while its review digest and the verdict of `stele check --change` are compared before, during, and after
- **THEN** the digest, the verdict, and the exit code are identical every time, and no approval or event file was written

#### Scenario: Say what an annotation is
Verification-ID: scn.reviewerannotations.e01101b78bb3

- **WHEN** annotations are listed through the workspace host, `stele annotations --json`, and MCP
- **THEN** each document carries the notice that an annotation is context for an agent, never a decision, and changes no stage

### Requirement: Serve annotations to the browser workspace
Verification-ID: req.reviewerannotations.8463e7479c27

The workspace host SHALL serve `GET api/annotations` with the optional query parameter `change`, answering `{ "schemaVersion": 1, "notice", "annotations" }` with each annotation's `current`; `POST api/annotations` with `{ change?, anchor, note, reviewer? }`, which creates an annotation whose author is the host's reviewer name (the mapped name on a remote host, the given or Git user name otherwise) and answers it; `DELETE api/annotations?id=ID`, which removes one annotation; and `POST api/annotations/clear` with exactly one of `{ change }` or `{ ids }`, which removes the change's annotations or the named ones and answers `{ "cleared": [...] }`. These routes SHALL apply the guards of the other mutating routes: a request that is not same-origin, a `POST` that is not JSON, and, on a remote host, a login that maps to no person SHALL be refused, the last with `403`. A refused annotation SHALL answer `400 bad_request` naming the reason, and an unknown annotation ID `404`. The routes SHALL be listed in the session's routes.

#### Scenario: Create, list, and delete an annotation in the workspace
Verification-ID: scn.reviewerannotations.5a585a5efdf3

- **WHEN** the browser posts an annotation on a requirement of a change, lists the change's annotations, and deletes the annotation by its ID
- **THEN** the post answers the annotation, the list holds it with its `current`, the delete answers success, a second delete answers `404`, and a final list is empty

#### Scenario: Record the remote reviewer as the author
Verification-ID: scn.reviewerannotations.22cae7d14676

- **WHEN** the browser posts an annotation through the remote origin with a tailnet login that `review.remote.people` maps to a person, and another with an unlisted login
- **THEN** the first annotation's author is the mapped name, and the second is refused with `403` and stores nothing

#### Scenario: Clear a change's annotations or chosen ones
Verification-ID: scn.reviewerannotations.c090af1c316a

- **WHEN** the browser clears annotations by one annotation's ID, then by a change, and then with both fields and with neither
- **THEN** the first two answers list exactly what they removed and leave the other changes' annotations, and the last two are refused with `400 bad_request`

#### Scenario: Refuse a request from another site
Verification-ID: scn.reviewerannotations.367f8602cc92

- **WHEN** a `DELETE` and a clearing `POST` arrive with another origin, and a `POST` arrives that is not JSON
- **THEN** each is refused and no annotation is removed or created

#### Scenario: Refuse an annotation that names nothing real
Verification-ID: scn.reviewerannotations.90466ea98869

- **WHEN** the browser posts an annotation with an unknown Verification-ID, and another with a path outside the project
- **THEN** each answer is `400 bad_request` and the store is unchanged

### Requirement: Work with annotations from the command line
Verification-ID: req.reviewerannotations.229328f3af60

`stele annotations [--change ID] [--json]` SHALL list the project's annotations, or a change's, oldest first, each with where it is now and whether its text still matches; with `--json` it prints the document the workspace host serves. `stele annotations clear` with exactly one of `--change ID` or `--id ID` (repeatable) SHALL remove the change's annotations or the named ones and say how many it removed. An unknown ID SHALL exit with code `1` naming it and remove nothing; an invalid invocation, including both selectors or neither, SHALL exit with code `2`. The command SHALL read and write only the project's annotation document.

#### Scenario: List annotations from the command line
Verification-ID: scn.reviewerannotations.968691f8f34e

- **WHEN** `stele annotations --change C` runs, with and without `--json`, in a project with annotations on two changes, one whose text no longer matches
- **THEN** both outputs hold only that change's annotations, the human output marks the one that no longer matches, and the JSON output carries the notice and each annotation's `current`

#### Scenario: Clear annotations from the command line
Verification-ID: scn.reviewerannotations.8eac89fff78c

- **WHEN** `stele annotations clear` runs with `--id` twice, with an unknown `--id`, with `--change`, and with both options
- **THEN** the first removes both named annotations, the second exits with code `1` and removes nothing, the third removes the change's remaining annotations, and the fourth exits with code `2`

### Requirement: Let agents list and clear annotations over MCP
Verification-ID: req.reviewerannotations.88617b413906

The local MCP server SHALL offer a read-only tool `stele_list_annotations` with the optional input `change`, returning the document the workspace host serves: the open notes with their anchors, the quoted text, and the current text at each anchor, with the status that flags an anchor whose text no longer matches. It SHALL offer `stele_clear_annotations` with exactly one of `change` or `ids`, returning `{ "cleared": [...] }`, so an agent clears the notes it addressed. The MCP server SHALL offer no tool that creates an annotation.

#### Scenario: Read the open notes through MCP
Verification-ID: scn.reviewerannotations.fbf7af32d745

- **WHEN** an MCP client calls `stele_list_annotations` for a change with one annotation whose quote still occurs and one whose quote was reworded
- **THEN** the result lists both with their anchors and quotes, the first with status `matches` and its current text, the second with status `changed` and the block's current text

#### Scenario: Clear the notes an agent addressed
Verification-ID: scn.reviewerannotations.495ca8b3ba78

- **WHEN** an MCP client clears one annotation by ID, tries to clear an unknown ID, and lists the tools
- **THEN** the first call answers the cleared ID, the second is refused naming the ID, and the tool list has no tool that creates an annotation
