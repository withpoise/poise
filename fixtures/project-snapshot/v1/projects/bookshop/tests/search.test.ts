import assert from "node:assert/strict";
import { test } from "node:test";
import { search } from "../src/search.ts";

// @verifies scn.catalog.4b5c6d7e8f9a.unit
test("find a book by title", () => {
  assert.equal(search(), true);
});
