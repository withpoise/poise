import assert from "node:assert/strict";
import { test } from "node:test";
import { authorizeCard } from "../src/payment/authorize.ts";

// @verifies scn.payment.6f7a8b9c0d1e.unit
test("declines an expired card", () => {
  assert.equal(authorizeCard(new Date(0), new Date(1)), false);
});
