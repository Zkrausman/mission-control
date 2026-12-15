const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const vm = require("node:vm");
const test = require("node:test");

const root = path.resolve(__dirname, "..");
const html = fs.readFileSync(path.join(root, "internal/dashboard/static/index.html"), "utf8");
const css = fs.readFileSync(path.join(root, "internal/dashboard/static/styles.css"), "utf8");
const script = fs.readFileSync(path.join(root, "internal/dashboard/static/mobile-nav.js"), "utf8");

test("mobile navigation keeps the desktop section links in an accessible disclosure", () => {
  assert.match(html, /<details id="mobile-navigation" class="mobile-navigation" open>/);
  assert.match(html, /<summary>Sections<\/summary>/);
  assert.match(html, /<nav aria-label="Dashboard sections">/);
  assert.ok((html.match(/class="nav-link/g) || []).length >= 10);
  assert.match(html, /<script src="\/mobile-nav\.js" defer><\/script>/);
});

test("mobile navigation starts collapsed on narrow screens and closes after selection", () => {
  let mobile = true;
  const listeners = new Map();
  const linkListeners = new Map();
  const navigation = {
    open: true,
    querySelectorAll: () => [{ addEventListener: (name, callback) => linkListeners.set(name, callback) }],
  };
  const media = {
    get matches() { return mobile; },
    addEventListener: (name, callback) => listeners.set(name, callback),
  };
  vm.runInNewContext(script, {
    document: { getElementById: (id) => id === "mobile-navigation" ? navigation : null },
    window: { matchMedia: () => media },
  });

  assert.equal(navigation.open, false);
  mobile = false;
  listeners.get("change")();
  assert.equal(navigation.open, true);
  mobile = true;
  listeners.get("change")();
  assert.equal(navigation.open, false);
  navigation.open = true;
  linkListeners.get("click")();
  assert.equal(navigation.open, false);
});

test("mobile rules include safe-area padding, readable notes, and 44px controls", () => {
  assert.match(css, /@media\(max-width:760px\)\{[\s\S]*?env\(safe-area-inset-top\)/);
  assert.match(css, /\.section-note[^}]*font-size:14px/);
  assert.match(css, /\.brand\{min-width:0;min-height:44px/);
  assert.match(css, /\.mobile-navigation-panel\{display:block;position:absolute/);
  assert.match(css, /button,\.nav-link[^}]*min-height:44px/);
  assert.match(css, /summary,select[^}]*min-height:44px/);
  assert.match(css, /\.settings-grid \.clear-button\{min-height:44px\}/);
  assert.match(css, /html\{--mobile-safe-inset-top:max\(8px,env\(safe-area-inset-top\)\);scroll-padding-top:calc\(60px \+ var\(--mobile-safe-inset-top\)\)\}/);
  assert.match(css, /\.skip-link:focus\{position:fixed;top:var\(--mobile-safe-inset-top\);[^}]*z-index:40/);
  assert.match(css, /@media\(display-mode:standalone\) and \(max-width:760px\)\{\.sidebar\{top:env\(safe-area-inset-top\)/);
  assert.doesNotMatch(css, /overflow-x\s*:\s*hidden/);
});
