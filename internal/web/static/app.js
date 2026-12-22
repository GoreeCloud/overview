"use strict";
// Every value from the API is added as text, never as markup.
const $ = (id) => document.getElementById(id);
const REFRESH = 30000;
const STATES = {
  waiting: ["Waiting", ""], current: ["Up to date", "good"], partial: ["Incomplete", "warn"],
  delayed: ["Last update failed", "warn"], stale: ["Out of date", "bad"],
  denied: ["Access refused", "bad"], unavailable: ["Unavailable", "bad"],
};
let data = null, loadedAt = 0, timer = 0, busy = false;
let allChanges = false;
let sort = { column: "name", down: false };

function el(tag, text, className) {
  const node = document.createElement(tag);
  if (text !== undefined) node.textContent = text;
  if (className) node.className = className;
  return node;
}

function ago(iso) {
  const seconds = Math.round((Date.now() - new Date(iso)) / 1000);
  if (Math.abs(seconds) < 45) return "just now";
  const format = new Intl.RelativeTimeFormat("en", { numeric: "auto" });
  for (const [unit, size] of [["year", 31536000], ["month", 2592000], ["day", 86400], ["hour", 3600], ["minute", 60]]) {
    if (Math.abs(seconds) >= size) return format.format(-Math.round(seconds / size), unit);
  }
  return format.format(-1, "minute");
}

function time(iso) {
  const node = el("time", ago(iso));
  node.dateTime = iso;
  node.title = new Date(iso).toLocaleString();
  return node;
}

function row(label, tone, name, ...details) {
  const item = el("li");
  item.append(el("span", label, "state " + tone));
  const body = el("div");
  body.append(el("p", name, "name"));
  for (const parts of details) {
    const line = el("p", undefined, "more");
    line.append(...parts);
    body.append(line);
  }
  item.append(body);
  return item;
}

function drawAttention() {
  const items = [];
  for (const s of data.sources) {
    const [label, tone] = STATES[s.state] || ["Unknown", ""];
    if (s.state !== "current" && s.state !== "waiting") items.push(row(label, tone, s.name, [s.detail || ""]));
    if (s.not_saved) items.push(row("Not saved", "bad", s.name, ["The last update couldn't be saved. Check the data folder and free space."]));
    for (const e of s.entities) {
      if (e.status === "attention" || e.status === "unknown") {
        items.push(row(e.status === "attention" ? "Attention" : "Unknown", e.status === "attention" ? "warn" : "", e.name, [e.reason + " · " + s.name]));
      }
    }
  }
  $("attention").replaceChildren(...items);
  $("calm").hidden = items.length > 0;
  // Never claim health that no source has judged.
  $("calm").textContent = data.sources.some((s) => s.state === "waiting")
    ? "Still waiting for the first answer from some sources."
    : "No source reported a problem. Sources that don't report health aren't assessed.";
}

function describe(change, source) {
  const kind = source.kinds.find((k) => k.name === change.kind);
  if (change.what === "added") return [`Added to ${kind.label} · ${source.name}`];
  if (change.what === "removed") return [`No longer in ${kind.label} · ${source.name}`];
  const metric = { name: { label: "Name", type: "text" }, status: { label: "Status", type: "text" } }[change.metric]
    || kind.metrics.find((m) => m.name === change.metric);
  // The earlier time adds nothing to "Last push: 5 minutes ago".
  const values = metric.type === "time" ? [show(change.after, "time")]
    : [show(change.before, metric.type), " → ", show(change.after, metric.type)];
  return [metric.label + ": ", ...values, " · " + source.name];
}

function drawChanges() {
  const all = data.sources.flatMap((s) => s.changes.map((c) => ({ c, s }))).sort((a, b) => new Date(b.c.at) - new Date(a.c.at));
  $("changes").replaceChildren(...all.slice(0, allChanges ? all.length : 8).map(({ c, s }) => {
    const item = el("li"), when = el("span", undefined, "when"), body = el("div"), line = el("p", undefined, "more");
    when.append(time(c.at));
    line.append(...describe(c, s));
    body.append(el("p", c.name, "name"), line);
    item.append(when, body);
    return item;
  }));
  $("more").hidden = allChanges || all.length <= 8;
  $("more").textContent = `Show all ${all.length}`;
  $("quiet").hidden = data.saved && all.length > 0;
  $("quiet").textContent = (all.length ? "" : "No changes seen yet. ")
    + (data.saved ? "" : "Changes are forgotten when Overview stops, unless you start it with a data folder.");
}

function drawSources() {
  $("sources").replaceChildren(...data.sources.map((s) => {
    const [label, tone] = STATES[s.state] || ["Unknown", ""];
    const when = s.last_success ? ["Last read ", time(s.last_success)] : ["Nothing read yet"];
    if (s.state === "denied") when.splice(0, when.length, "Nothing kept");
    return row(label, tone, s.name, [s.scope], when);
  }));
}

function kinds() {
  return data.sources.flatMap((s) => s.kinds.map((k) => ({
    key: s.id + "/" + k.name, source: s, kind: k, rows: s.entities.filter((e) => e.kind === k.name),
  })));
}

function drawKinds() {
  const all = kinds(), select = $("kind"), chosen = select.value;
  select.replaceChildren(...all.map((k) => {
    const option = el("option", `${k.kind.label} from ${k.source.name}`);
    option.value = k.key;
    return option;
  }));
  if (all.some((k) => k.key === chosen)) select.value = chosen;
}

function show(value, type) {
  if (value === undefined) return el("span", "Not reported", "more");
  if (type === "time") return time(value);
  if (type === "flag") return el("span", value ? "Yes" : "No");
  if (type === "percent") return el("span", value + "%", "number");
  if (type === "count") return el("span", value.toLocaleString(), "number");
  return el("span", value);
}

function drawTable() {
  const view = kinds().find((k) => k.key === $("kind").value);
  if (!view) return;
  const columns = [{ name: "name", label: "Name" }, ...view.kind.metrics];
  if (!columns.some((c) => c.name === sort.column)) sort = { column: "name", down: false };
  const key = (e) => (sort.column === "name" ? e.name : (e.values || {})[sort.column]);
  const wanted = $("search").value.trim().toLowerCase();
  const rows = view.rows.filter((e) => e.name.toLowerCase().includes(wanted)).sort((a, b) => {
    const x = key(a), y = key(b);
    // Missing values stay last in both directions.
    if (x === undefined || y === undefined) return (x === undefined) - (y === undefined);
    const order = typeof x === "string" ? x.localeCompare(y, "en", { numeric: true }) : x - y;
    return (sort.down ? -order : order) || a.name.localeCompare(b.name, "en", { numeric: true });
  });

  const focused = document.activeElement && document.activeElement.dataset.column;
  const head = el("tr");
  head.role = "row";
  for (const c of columns) {
    const cell = el("th");
    cell.scope = "col";
    cell.role = "columnheader";
    const active = c.name === sort.column;
    if (active) cell.ariaSort = sort.down ? "descending" : "ascending";
    const button = el("button", c.label + (active ? (sort.down ? " ↓" : " ↑") : ""));
    button.type = "button";
    button.dataset.column = c.name;
    button.addEventListener("click", () => {
      sort = { column: c.name, down: active ? !sort.down : c.type !== "text" && c.type !== undefined };
      drawTable();
    });
    cell.append(button);
    head.append(cell);
  }
  $("table").tHead.replaceChildren(head);
  if (focused) head.querySelector(`[data-column="${CSS.escape(focused)}"]`)?.focus();

  $("table").tBodies[0].replaceChildren(...rows.map((e) => {
    const line = el("tr"), name = el("th");
    line.role = "row";
    name.scope = "row";
    name.role = "rowheader";
    if (e.link) {
      const link = el("a", e.name);
      link.href = e.link;
      link.rel = "noreferrer";
      name.append(link);
    } else name.textContent = e.name;
    line.append(name);
    for (const m of view.kind.metrics) {
      const cell = el("td");
      cell.role = "cell";
      cell.dataset.label = m.label;
      cell.append(show((e.values || {})[m.name], m.type));
      line.append(cell);
    }
    return line;
  }));
  $("caption").textContent = `${view.kind.label} from ${view.source.name}`;
  $("table").hidden = rows.length === 0;
  $("count").textContent = view.rows.length === 0 ? "Nothing to show from this source."
    : wanted ? `${rows.length} of ${view.rows.length} match` : `${view.rows.length} in total`;
}

function draw() {
  $("loading").hidden = true;
  $("sample").hidden = !data.sample;
  $("empty").hidden = data.sources.length > 0;
  $("content").hidden = data.sources.length === 0;
  $("updated").replaceChildren("Checked ", time(new Date(loadedAt).toISOString()));
  if (data.sources.length === 0) return;
  drawAttention();
  drawChanges();
  drawSources();
  drawKinds();
  drawTable();
}

async function load() {
  if (busy) return;
  busy = true;
  clearTimeout(timer);
  try {
    const reply = await fetch("/api/v1/overview", { cache: "no-store", signal: AbortSignal.timeout(10000) });
    if (!reply.ok) throw new Error();
    const next = await reply.json();
    if (next.schema !== 1) throw new Error();
    data = next;
    loadedAt = Date.now();
    $("offline").textContent = "";
    draw();
  } catch {
    $("loading").hidden = true;
    $("offline").textContent = data
      ? `Overview stopped responding. This page shows what it knew at ${new Date(loadedAt).toLocaleTimeString()}.`
      : "Overview isn't responding. Check that it's still running.";
  }
  busy = false;
  timer = setTimeout(load, data && data.sources.some((s) => s.state === "waiting") ? 2000 : REFRESH);
}

// The choice is a convenience: private windows may refuse storage.
function theme(next) {
  document.documentElement.dataset.gcTheme = next;
  $("theme").textContent = next === "dark" ? "Light theme" : "Dark theme";
}
let saved = null;
try { saved = localStorage.getItem("theme"); } catch { /* not kept */ }
if (saved !== "dark" && saved !== "light") saved = null;
const system = matchMedia("(prefers-color-scheme: dark)");
const follow = () => { if (!saved) theme(system.matches ? "dark" : "light"); };
if (saved) theme(saved);
follow();
system.addEventListener("change", follow); // Many devices switch in the evening.
$("theme").addEventListener("click", () => {
  const next = document.documentElement.dataset.gcTheme === "dark" ? "light" : "dark";
  saved = next;
  theme(next);
  try { localStorage.setItem("theme", next); } catch { /* not kept */ }
});
$("more").addEventListener("click", () => { allChanges = true; drawChanges(); $("changes-title").focus(); });
$("kind").addEventListener("change", drawTable);
$("search").addEventListener("input", drawTable);
document.addEventListener("visibilitychange", () => { if (!document.hidden) load(); });
load();
