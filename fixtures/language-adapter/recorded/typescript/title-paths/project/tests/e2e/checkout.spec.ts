import { test } from "@playwright/test";
// @verifies scn.demo.000000000011
test.describe("Checkout", { tag: "@smoke" }, () => {
  // @verifies scn.demo.000000000012
  test.describe.serial("Payment", () => {
    test.describe(() => {
      // @verifies scn.demo.000000000013
      test("pays @fast", async () => {
        // @verifies scn.demo.000000000014
        await test.step("fills the card", async () => {});
      });
    });
  });
});
