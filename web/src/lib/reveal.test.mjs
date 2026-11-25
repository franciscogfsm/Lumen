import assert from "node:assert/strict";
import test from "node:test";
import { revealCut } from "./reveal.ts";

test("cuts back to a word boundary", () => {
  assert.equal(revealCut("hello brave world", 8), 5); // "hello" while "brave" is mid-reveal
  assert.equal(revealCut("hello brave world", 12), 11);
});

test("shows everything once the reveal reaches the end", () => {
  assert.equal(revealCut("hello", 5), 5);
  assert.equal(revealCut("hello", 9.7), 5);
});

test("a single long word reveals by characters", () => {
  assert.equal(revealCut("supercalifragilistic", 4.6), 4);
  assert.equal(revealCut("", 0), 0);
});
