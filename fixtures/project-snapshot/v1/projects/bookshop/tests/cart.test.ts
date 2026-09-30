import assert from "node:assert/strict";
import { test } from "node:test";
import { addBook } from "../src/cart/add.ts";

// @verifies scn.cart.5e6f7a8b9c0d.unit
test("adds a listed book once", () => {
  assert.deepEqual(addBook(["Emma"], "Emma", ["Emma"]), ["Emma"]);
});
