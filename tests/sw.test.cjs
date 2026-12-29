const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const { test } = require("node:test");

test("service worker keeps app precache and skips EPUB/PDF downloads", () => {
  const sw = fs.readFileSync(path.join(__dirname, "../web/static/js/sw.js"), "utf8");
  assert.match(sw, /web\/sw\.custom\.js/);
  assert.match(sw, /amarraSwFetchBefore/);
  assert.match(sw, /download\|pdf/);
  assert.match(sw, /workspace\.js/);
  assert.match(sw, /book\.css/);
});
