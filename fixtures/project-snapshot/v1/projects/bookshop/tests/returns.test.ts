import assert from "node:assert/strict";
import { test } from "node:test";
import { returns } from "../src/returns.ts";

// @verifies scn.returns.6d7e8f9a0b1c.unit
test("accept a timely return", () => {
  assert.equal(returns(), true);
});
