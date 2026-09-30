import assert from "node:assert/strict";
import path from "node:path";
import test from "node:test";
import { fileURLToPath } from "node:url";
import { createMarkdownRenderer, type MarkdownRenderer } from "vitepress";

const ROOT: string = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");

// A version 2 specification: identities and a link are hidden comments, and
// the Targets: line stays visible behavior scope.
const specification: string = [
  "<!-" + "- stele: spec v2; targets: ios, android -->",
  "## ADDED Requirements",
  "",
  "### Requirement: Remove an item",
  "<!-" + "- id: req.cart.4d5e6f7a8b9c -->",
  "<!-" + "- relies-on: req.cart.2b3c4d5e6f7a (Add items) -->",
  "Targets: ios",
  "",
  "The cart SHALL remove an item.",
  "",
  "#### Scenario: Remove one",
  "<!-" + "- id: scn.cart.5e6f7a8b9c0d -->",
  "- **WHEN** a user removes the item",
  "- **THEN** the cart is empty",
  "",
].join("\n");

/** Returns what a reader sees of rendered HTML: its text without comments and tags. */
function visibleText(html: string): string {
  return html.replaceAll(/<!--.*?-->/gsv, "").replaceAll(/<[^>]*>/gv, " ").replaceAll(/\s+/gv, " ");
}

// @verifies scn.specannotation.cef3e06a8ba8.integration
void test("renders a version 2 specification as prose", async (): Promise<void> => {
  const renderer: MarkdownRenderer = await createMarkdownRenderer(path.join(ROOT, "docs"));
  const html: string = renderer.render(specification);
  assert.doesNotMatch(html, /&lt;!--/v, "a comment was escaped into text");
  assert.match(html, /<!-- id: req\.cart\.4d5e6f7a8b9c -->/v, "the identity did not stay a comment");
  const text: string = visibleText(html);
  for (const shown of ["Requirement: Remove an item", "Scenario: Remove one", "The cart SHALL remove an item.",
    "Targets: ios", "a user removes the item"]) {
    assert.ok(text.includes(shown), `the rendered text lacks ${shown}: ${text}`);
  }
  for (const hidden of ["req.cart.4d5e6f7a8b9c", "req.cart.2b3c4d5e6f7a", "scn.cart.5e6f7a8b9c0d", "relies-on",
    "Add items", "stele:"]) {
    assert.ok(!text.includes(hidden), `the rendered text shows ${hidden}: ${text}`);
  }
});
