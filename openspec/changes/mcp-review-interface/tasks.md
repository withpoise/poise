## 1. Shared review model

- [ ] 1.1 Land or extract the bounded excerpt and review-composition primitives from `editor-review-experience` into transport-neutral `internal/stele` services, add `@implements` anchors for the review-service requirements, and verify the existing LSP/index tests plus new composer tests pass.
- [ ] 1.2 Define `ReviewSnapshotV1`, focused selection, action, availability, status, and canonical serialization types; verify scenario, change aggregation, unavailable excerpt, deterministic ordering, and repeated-digest unit cases pass.
- [ ] 1.3 Implement snapshot digesting over canonical reviewed inputs and derived state while excluding volatile and review-record fields; verify mutations to every included input invalidate the digest and identical inputs do not.

## 2. Human review and approval services

- [ ] 2.1 Add the versioned `artifacts/review.json` reader, atomic writer, scoped decision history, and current/stale projection; verify approve, changes-requested, narrower-scope, and stale-input unit cases pass.
- [ ] 2.2 Project current change-level human review into `VerificationStages.Review` without changing deterministic verdicts; verify change approval, narrow decisions, requested changes, and stale approval report cases pass.
- [ ] 2.3 Refactor verification-plan approval into a shared atomic service used by the existing CLI, preserve current terminal behavior, add `mcp-ui` provenance, and verify all existing approval tests plus selected-entry and stale multi-entry cases pass.

## 3. Review CLI

- [ ] 3.1 Add `stele review` option parsing and focused selection validation while keeping `cmd/stele/main.go` a composition root; verify direct CLI unit cases cover change, specs, path, requirement, scenario, ambiguity, and outside-root errors.
- [ ] 3.2 Emit canonical review JSON to stdout or `--output-file` and add `@verifies` anchors for the installed-command scenarios; verify the built executable end-to-end tests assert bytes, diagnostics, and exit codes.

## 4. MCP server and tools

- [ ] 4.1 Add and pin the official MCP Go SDK, implement `stele mcp --root <path>` over stdio with stdout reserved for protocol messages, and verify initialization, tool discovery, framing, cancellation plumbing, and stderr logging through a paired MCP client.
- [ ] 4.2 Implement `stele_list_reviews`, `stele_get_review`, and `stele_open_review` with stable input/output schemas and configured-root containment; verify Apps and non-Apps clients receive the same canonical structured data.
- [ ] 4.3 Implement `stele_run_evidence` through the shared exact runner with progress, single-project exclusion, cancellation, and refreshed snapshots; verify a real child process stops without partial evidence and successful runs merge outcomes.
- [ ] 4.4 Implement `stele_approve_plan` and `stele_record_review` with explicit IDs, reviewer validation, expected-digest checks, project locking, and atomic refresh responses; verify selected approval, state separation, requested changes, and two-client stale conflicts.

## 5. MCP Apps interface

- [ ] 5.1 Add and pin `@modelcontextprotocol/ext-apps` 2.x, create the `ui://stele/review/v1` resource and browser build pipeline, embed generated assets in the executable without committing generated output, and verify package, Go embed, and resource MIME tests pass.
- [ ] 5.2 Build the pure `ReviewSnapshotV1` renderer with readable Markdown, collapsed technical IDs, independent status groups, bounded implementation/test excerpts, unavailable states, and inline/fullscreen layouts; verify deterministic DOM fixtures and restricted-Markdown security cases pass.
- [ ] 5.3 Implement the MCP Apps bridge for initialization, tool input/results, `tools/call`, progress, display-mode/theme updates, and model-context updates, with optional ChatGPT compatibility isolated behind feature detection; verify the official basic-host-compatible harness completes the bridge contract.
- [ ] 5.4 Add semantic controls, visible focus, keyboard navigation, reduced-motion behavior, and status text that does not rely on color; verify automated keyboard and light/dark theme end-to-end cases pass.

## 6. End-to-end review journey

- [ ] 6.1 Add a packaged-server MCP Apps end-to-end fixture that opens a change, expands technical details, runs one scenario, approves selected plan entries, records a human decision, refreshes each state, and carries all UI evidence anchors; verify the complete flow passes through the rendered interface.
- [ ] 6.2 Run the same journey in an available real MCP Apps-capable ChatGPT/Codex host, record it directly to `$(rec-path stele-mcp-review)`, and verify `record-url` returns the tailnet URL for the final report.

## 7. Documentation and packaging

- [ ] 7.1 Document `stele review`, `stele mcp`, the six tools, local host configuration, reviewer identity, persisted review records, plan approval versus human review, and the unsupported hosted-transport boundary; verify `npm run docs:build` succeeds.
- [ ] 7.2 Include the MCP Apps source/build inputs and embedded resource in npm/native packaging, exclude generated browser output from commits, and verify the external packed-package smoke test can start the MCP server and read the UI resource.

## 8. Final verification

- [ ] 8.1 Run `openspec validate mcp-review-interface --strict`, `stele validate --change mcp-review-interface`, and `npm run verify`; fix every failure and verify all three commands pass.
- [ ] 8.2 Review the generated evidence matrix, confirm all 28 scenarios have current passing evidence at their approved levels, and include the real-host recording URL in the implementation handoff.
