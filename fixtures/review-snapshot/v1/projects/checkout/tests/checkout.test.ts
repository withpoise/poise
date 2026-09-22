import assert from "node:assert/strict";
import { test } from "node:test";
import { validateBasket } from "../src/checkout/validate.ts";

// @verifies scn.checkout.2b3c4d5e6f7a.unit
test("places a valid order", () => {
  validateBasket(["book"]);
});

// @verifies scn.checkout.3c4d5e6f7a8b.unit
test("rejects an empty basket", () => {
  assert.throws(() => validateBasket([]), /empty/);
});
