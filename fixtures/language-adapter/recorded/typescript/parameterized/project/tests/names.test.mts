import test from "node:test";
const size = 2;
// @verifies scn.demo.aaaaaaaaaaaa
test(`adds ${size} todos`, () => {});
// @verifies scn.demo.bbbbbbbbbbbb
test.each([[1], [2]])("adds %i todos", () => {});
// @verifies scn.demo.cccccccccccc
test(`adds todos`, () => {});
