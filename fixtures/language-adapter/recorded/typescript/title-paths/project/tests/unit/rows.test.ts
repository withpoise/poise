import { describe, it } from "vitest";
describe.each(rows)("row %s", (row) => {
  // @verifies scn.demo.000000000021
  it("adds", () => {});
});
describe(`${name} suite`, () => {
  // @verifies scn.demo.000000000022
  it("removes", () => {});
});
// @verifies scn.demo.000000000023
it("after the blocks", () => {});
