import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
function tree(value) {
  return typeof value === "string"
    ? null
    : Object.fromEntries(Object.entries(value).map(([k, v]) => [k, tree(v)]));
}
const load = (name) =>
  tree(
    JSON.parse(
      readFileSync(
        new URL(`../src/locales/${name}.json`, import.meta.url),
        "utf8",
      ),
    ),
  );
assert.deepEqual(load("zh-CN"), load("en-US"));
console.log("Locale keys match");
