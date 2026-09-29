import { describe, expect, it, test } from "vitest";

const TITLE = "reads a constant title";

// @verifies scn.cart.1a2b3c4d5e6f.unit
describe("cart", () => {
  // @verifies scn.cart.2b3c4d5e6f7a.unit Adds one item
  test("adds an item", () => {
    expect(1).toBe(1);
  });
  it("removes an item", async () => {});
  describe.skip("totals", () => {
    test.only("sums prices", () => {});
  });
  test(TITLE, () => {});
  test(`uses ${TITLE}`, () => {});
  test.each([1, 2])("adds %i items", (count) => {});
  describe.each(["a", "b"])("with %s", (name) => {
    test("works", () => {});
  });
  test.for([1])("handles %i", () => {});
});

describe(() => {
  test("inside an untitled group", () => {});
});

// @verifies scn.cart.3c4d5e6f7a8b.unit
void test("void test", () => {});
await it("awaited it", () => {});
test.todo("later");

// @verifies scn.cart.4d5e6f7a8b9c.unit Not a test
const helper = () => {};
