import assert from "node:assert/strict";
import { test } from "node:test";
import { loadBooks, sortByTitle } from "../src/catalog/list.ts";

// @verifies scn.catalog.2b3c4d5e6f7a.unit
test("lists books by title", () => {
  assert.deepEqual(sortByTitle(loadBooks(["Ulysses", "Emma"])), ["Emma", "Ulysses"]);
});

// @verifies scn.catalog.3c4d5e6f7a8b.unit
test("shows an empty catalog", () => {
  assert.deepEqual(loadBooks([]), []);
});
