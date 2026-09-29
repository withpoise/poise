import { test } from "@playwright/test";

test.describe("checkout", () => {
  test("pays", async ({ page }) => {
    // @verifies scn.checkout.5e6f7a8b9c0d.e2e
    await test.step("opens the cart", async () => {});
    await test.step(`step ${1}`, async () => {});
  });
});
