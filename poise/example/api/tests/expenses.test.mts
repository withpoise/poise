import test from "node:test";
import assert from "node:assert/strict";
import { splitExpense, balance } from "../src/expenses.mts";

test("payer second covers the extra cent", () => {
  const people = ["Leo", "Maya", "Ari"];
  const amounts = (cents: number) => splitExpense("hotel", cents, people, "Maya").shares.map(s => s.cents);
  assert.deepEqual(amounts(1000), [333, 334, 333]);
  assert.deepEqual(amounts(999), [333, 333, 333]);
  assert.throws(() => amounts(1001), /Policy needed/);
});

test("Leo sees his share of this bill", () => {
  const bill = { id: "hotel", shares: [{ person: "Leo", cents: 333 }, { person: "Maya", cents: 334 }] };
  assert.deepEqual(balance(bill, "Leo"), { expense: "hotel", cents: 333 });
});

test("shared bill reaches Leo", () => {
  const bill = splitExpense("hotel", 1000, ["Leo", "Maya", "Ari"], "Maya");
  assert.equal(bill.shares[1].cents, 334);
  assert.deepEqual(balance(bill, "Leo"), { expense: "hotel", cents: 333 });
});
