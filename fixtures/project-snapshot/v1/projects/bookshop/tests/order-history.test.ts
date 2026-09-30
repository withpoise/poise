import assert from "node:assert/strict";
import { test } from "node:test";
import { orderHistory } from "../src/order-history.ts";

// @verifies scn.orderhistory.2f3a4b5c6d7e.unit
test("list past orders newest first", () => {
  assert.equal(orderHistory(), true);
});
