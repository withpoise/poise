import { expect, test } from "@playwright/test";
// @verifies scn.checkout.cd8888601042.e2e
test("pays", async ({}, info) => {
  await info.attach("receipt", { path: "package.json", contentType: "application/json" });
  await info.attach("note", { body: "not a file", contentType: "text/plain" });
});
// @verifies scn.checkout.3f23f09f9d3c.e2e
test("declines", async () => { expect(1).toBe(2); });
// @verifies scn.checkout.6c726fdb1df2.e2e
test("refunds", async () => { test.skip(); });
if (process.env.STELE_NEVER_SET) {
  // @verifies scn.checkout.875b8f957071.e2e
  test("hidden", async () => {});
}
// @verifies scn.checkout.f9747018487b.e2e
test.describe("Wallet", { tag: "@smoke" }, () => {
  test.describe(() => {
    test("tops up @fast", async () => {});
  });
});
