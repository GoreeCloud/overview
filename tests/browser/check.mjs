// Opens the real program in a real browser and checks what a person would meet.
// Usage: node check.mjs PROGRAM ENGINE...
import assert from "node:assert/strict";
import { spawn } from "node:child_process";
import { once } from "node:events";

const [program, ...engines] = process.argv.slice(2);
const playwright = await import(process.env.PLAYWRIGHT_MODULE || "playwright-core");
let port = 18790, checks = 0, failures = 0;
const running = new Set();
// A failed check must not leave a program behind, which would stall CI.
process.on("exit", () => running.forEach((child) => child.kill()));

async function start(...options) {
  port += 1;
  const child = spawn(program, ["serve", "--port", String(port), ...options], { stdio: ["ignore", "pipe", "inherit"] });
  running.add(child);
  await once(child.stdout, "data"); // Printed once it is listening.
  return { url: `http://localhost:${port}/`, stop: async () => { child.kill(); await once(child, "exit"); running.delete(child); } };
}

async function open(browser, server, width, colorScheme) {
  const context = await browser.newContext({ viewport: { width, height: 800 } });
  const page = await context.newPage();
  await page.emulateMedia({ colorScheme });
  page.problems = [];
  page.on("pageerror", (e) => page.problems.push(String(e)));
  page.on("console", (m) => { if (m.type() === "error") page.problems.push(m.text()); });
  // Say exactly what the page's security policy blocked.
  await page.addInitScript(() => document.addEventListener("securitypolicyviolation", (e) => {
    // Read only: even copying a menu makes WebKit send another message.
    const target = e.target instanceof Element ? e.target.outerHTML.split(">")[0].slice(0, 200) + ">" : e.target.nodeName;
    console.error(`blocked by policy: ${e.effectiveDirective} ${e.blockedURI} on ${target}`);
  }));
  page.on("request", (r) => { if (!r.url().startsWith(server.url)) page.problems.push("outside request: " + r.url()); });
  await page.goto(server.url);
  await restoreDevice(page, colorScheme);
  return page;
}

// WebKit on Linux styles the inside of its own menus with inline styles, which
// the page's policy blocks. The menu still works and the page has no inline
// style, so the policy stays strict and exactly this pair of messages is excused.
function problems(page) {
  if (page.context().browser().browserType().name() !== "webkit") return page.problems;
  const own = 'blocked by policy: style-src-attr inline on <select id="kind">';
  let excused = page.problems.filter((p) => p === own).length;
  return page.problems.filter((p) => p !== own && !(p.startsWith("Refused to apply a stylesheet because its hash") && excused-- > 0));
}

// The test tool's Firefox forgets the emulated device theme when a page loads.
// Switching away and back sets it again. Other engines are tested as they load.
async function restoreDevice(page, colorScheme) {
  if (page.context().browser().browserType().name() !== "firefox") return;
  await page.emulateMedia({ colorScheme: colorScheme === "dark" ? "light" : "dark" });
  await page.emulateMedia({ colorScheme });
}

// Runs in the page. Returns text that is hard to read and controls that are hard to touch.
function measure() {
  const light = (color) => {
    const [r, g, b] = color.match(/[\d.]+/g).slice(0, 3).map((v) => (v /= 255) <= 0.03928 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4);
    return 0.2126 * r + 0.7152 * g + 0.0722 * b;
  };
  const behind = (node) => {
    for (; node; node = node.parentElement) {
      const color = getComputedStyle(node).backgroundColor;
      if (color !== "transparent" && !/, 0\)$/.test(color)) return color;
    }
    return "rgb(255, 255, 255)";
  };
  const shown = (node) => node.getClientRects().length > 0;
  const faint = [], small = [];
  for (const node of document.querySelectorAll("body *")) {
    if (!shown(node) || ![...node.childNodes].some((c) => c.nodeType === 3 && c.data.trim())) continue;
    const pair = [light(getComputedStyle(node).color), light(behind(node))].sort((a, b) => b - a);
    const ratio = (pair[0] + 0.05) / (pair[1] + 0.05);
    if (ratio < 4.5) faint.push(`${node.textContent.trim().slice(0, 30)} ${ratio.toFixed(2)}`);
  }
  for (const node of document.querySelectorAll("button, select, input")) {
    if (shown(node) && node.getBoundingClientRect().height < 43.5) small.push(node.id || node.textContent);
  }
  return { faint, small, wide: document.documentElement.scrollWidth > innerWidth };
}

async function sample(browser, width, scheme) {
  const server = await start("--sample");
  // The second read of each source brings the changes and the first failure.
  for (let tries = 0; ; tries += 1) {
    const { sources } = await (await fetch(server.url + "api/v1/overview")).json();
    if (sources[0].changes.length === 2 && sources[2].state === "delayed") break;
    assert(tries < 100, "sample data never settled");
    await new Promise((resolve) => setTimeout(resolve, 100));
  }
  const page = await open(browser, server, width, scheme);
  await page.waitForSelector("#changes li");
  assert.equal(await page.locator("#changes li").count(), 2);

  assert.equal(await page.isVisible("#sample"), true, "sample data must be labeled");
  const other = scheme === "dark" ? "light" : "dark";
  const themeIs = async (name) => {
    try {
      await page.waitForFunction((t) => document.documentElement.dataset.gcTheme === t, name, { timeout: 5000 });
    } catch {
      const seen = await page.evaluate(() => ({
        page: document.documentElement.dataset.gcTheme, stored: localStorage.getItem("theme"),
        deviceDark: matchMedia("(prefers-color-scheme: dark)").matches, deviceLight: matchMedia("(prefers-color-scheme: light)").matches,
      }));
      assert.fail(`theme should be ${name} at ${width} pixels with a ${scheme} device: ${JSON.stringify(seen)}`);
    }
  };
  await themeIs(scheme);
  await page.emulateMedia({ colorScheme: other }); // The device switches while the page is open.
  await themeIs(other);
  await page.emulateMedia({ colorScheme: scheme });
  await themeIs(scheme);
  const states = await page.locator("#sources .state").allInnerTexts();
  assert.deepEqual(states, ["Up to date", "Incomplete", "Last update failed", "Access refused", "Unavailable"]);
  assert.equal(await page.locator("#attention li").count(), 6);
  assert.match(await page.innerText("#changes li:first-child"), /Open issues and pull requests: \d+ → \d+ · Sample code host/);
  assert.match(await page.innerText("#quiet"), /forgotten when Overview stops/);
  assert.deepEqual(await page.evaluate(measure), { faint: [], small: [], wide: false });

  const names = () => page.getByRole("rowheader").allInnerTexts();
  // The narrow layout changes how the table is displayed, and some browsers then
  // stop treating it as a table unless every part states its role.
  assert.equal(await page.locator("table:not([role]), table :is(thead, tbody, tr, th, td):not([role])").count(), 0, "table roles");
  assert.equal((await names()).length, 4);
  await page.fill("#search", "CED");
  assert.deepEqual(await names(), ["sample-cedar"]);
  assert.equal(await page.innerText("#count"), "1 of 4 match");
  await page.fill("#search", "nothing");
  assert.equal(await page.isVisible("#table"), false);
  await page.fill("#search", "");

  await page.selectOption("#kind", { label: "Devices from Sample network" });
  assert.match(await page.innerText("#table tbody tr"), /41%/, "percentages are shown as such");
  await page.selectOption("#kind", { index: 0 });

  // The keyboard alone: skip link first, then sorting without losing the place.
  await page.evaluate(() => { document.activeElement.blur(); getSelection().removeAllRanges(); });
  await page.reload();
  await restoreDevice(page, scheme);
  await themeIs(scheme);
  await page.waitForSelector("#table tbody tr");
  const first = () => page.evaluate(() => document.activeElement.className);
  await page.keyboard.press("Tab");
  // Safari's default is to reach links with Option and Tab.
  if (browser.browserType().name() === "webkit" && await first() !== "skip") await page.keyboard.press("Alt+Tab");
  assert.equal(await first(), "skip", "the skip link comes first");
  const column = page.locator('[data-column="open-items"]');
  await column.focus();
  await column.press("Enter");
  assert.equal(await page.locator('th[aria-sort="descending"]').innerText().then((t) => t.startsWith("Open issues")), true);
  assert.equal(await page.evaluate(() => document.activeElement.dataset.column), "open-items", "focus is kept after sorting");
  assert.equal((await names())[0], "sample-drift-with-a-much-longer-repository-name");

  await page.click("#theme");
  await themeIs(other);
  await page.emulateMedia({ colorScheme: other });
  await page.emulateMedia({ colorScheme: scheme });
  await page.waitForTimeout(100);
  assert.equal(await page.getAttribute("html", "data-gc-theme"), other, "the person's choice wins over the device");
  assert.deepEqual((await page.evaluate(measure)).faint, []);
  await page.reload();
  assert.equal(await page.getAttribute("html", "data-gc-theme"), other, "the chosen theme is remembered");
  assert.deepEqual(problems(page), []);

  // Losing the program must not look like good news, or empty the page.
  await page.waitForSelector("#table tbody tr");
  await server.stop();
  await page.evaluate(() => document.dispatchEvent(new Event("visibilitychange")));
  await page.waitForFunction(() => document.getElementById("offline").textContent !== "");
  assert.match(await page.innerText("#offline"), /stopped responding/);
  assert.equal(await page.isVisible("#content"), true);
  await page.context().close();
  checks += 1;
}

async function empty(browser) {
  const server = await start();
  const page = await open(browser, server, 375, "light");
  await page.waitForSelector("#empty:visible");
  assert.equal(await page.isVisible("#content"), false);
  assert.deepEqual(await page.evaluate(measure), { faint: [], small: [], wide: false });
  assert.deepEqual(problems(page), []);
  await page.context().close();
  await server.stop();
  checks += 1;
}

assert(engines.length > 0, "name at least one engine");
for (const engine of engines) {
  const browser = await playwright[engine].launch();
  console.log(engine, browser.version());
  const runs = [[320, "light"], [375, "dark"], [1280, "light"]].map(([width, scheme]) => [`${width} ${scheme}`, () => sample(browser, width, scheme)]);
  for (const [name, run] of [...runs, ["no sources", () => empty(browser)]]) {
    try {
      await run();
    } catch (error) {
      failures += 1;
      console.error(`FAILED ${engine}, ${name}:`, error);
    }
  }
  await browser.close();
}
console.log(`${checks} page checks passed, ${failures} failed`);
process.exit(failures ? 1 : 0);
