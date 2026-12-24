// ISO Builder wizard (brief section 5): eleven pages with Back/Next, resume from the project
// folder, a shared Selected apps box, the confirmation gate and the build page. All work is
// done by the Go side (app.go, internal/workflow); this file only renders and calls it.
const api = () => window.go?.main?.App;
const events = () => window.runtime;

const state = {
  dir: localStorage.getItem("isobuilder.dir") || "",
  project: null,
  page: 0, // 0 = start (environment check and open/create)
  findings: [],
  gate: null,
  ticked: false,
  building: false,
  log: [],
  stages: {},
  result: null,
  error: "",
  env: null, // Environment() from Go: WSL2 facts and suggested folders; null when not offered
};

const pages = [
  { n: 1, title: "Project and source ISO", render: pageSource },
  { n: 2, title: "Sources", render: pageSources },
  { n: 3, title: "Official Ubuntu apps", render: pageUbuntu },
  { n: 4, title: "GitHub apps", render: pageGitHub },
  { n: 5, title: "Included and options", render: pageOptions },
  { n: 6, title: "Customize", render: pageCustomize },
  { n: 7, title: "Theme addon", render: pageThemeAddon },
  { n: 8, title: "Kernel adjustments", render: pageKernel },
  { n: 9, title: "Review", render: pageReview },
  { n: 10, title: "Confirm recipe", render: pageGate },
  { n: 11, title: "Build", render: pageBuild },
  { n: 12, title: "Result", render: pageResult },
];
// Pages that load data from the engine when opened.
const P = { options: 5, customize: 6, kernel: 8, review: 9, gate: 10, build: 11, result: 12 };

function el(tag, attrs = {}, ...children) {
  const e = document.createElement(tag);
  for (const [k, v] of Object.entries(attrs || {})) {
    if (v === undefined || v === null || v === false) continue;
    if (k === "class") e.className = v;
    // Errors are already shown by call(); keep rejected promises out of the console.
    else if (k.startsWith("on")) e.addEventListener(k.slice(2), (ev) => { Promise.resolve().then(() => v(ev)).catch(() => {}); });
    else if (v === true) e.setAttribute(k, "");
    else e.setAttribute(k, v);
  }
  for (const c of children.flat()) {
    if (c === null || c === undefined || c === false) continue;
    e.append(c instanceof Node ? c : document.createTextNode(String(c)));
  }
  return e;
}

let uid = 0;
function field(label, input, hint) {
  const id = input.id || `f${++uid}`;
  input.id = id;
  return el("div", { class: "field" }, el("label", { for: id }, label), input, hint ? el("p", { class: "muted small" }, hint) : null);
}
function text(value, onchange, attrs = {}) {
  return el("input", { type: "text", value: value ?? "", ...attrs, onchange: (e) => onchange(e.target.value) });
}
function num(value, onchange, attrs = {}) {
  return el("input", { type: "number", value: value ?? 0, ...attrs, onchange: (e) => onchange(Number(e.target.value)) });
}
function check(label, checked, onchange, attrs = {}) {
  const id = `c${++uid}`;
  return el("div", { class: "check" },
    el("input", { type: "checkbox", id, checked: !!checked, ...attrs, onchange: (e) => onchange(e.target.checked) }),
    el("label", { for: id }, label));
}
function select(value, options, onchange) {
  return el("select", { onchange: (e) => onchange(e.target.value) },
    options.map((o) => el("option", { value: o, selected: o === value }, o)));
}
// A colour field. The browser's own picker gives "#rrggbb"; the project keeps "rrggbb".
function colour(value, onchange, label) {
  return el("input", { type: "color", value: `#${value}`, "aria-label": label, title: label, onchange: (e) => onchange(e.target.value.slice(1).toLowerCase()) });
}
// Collapsible sections remember whether they are open across re-renders.
const openSections = new Set(["Theme", "Music software"]);
function section(title, ...children) {
  return el("details", { open: openSections.has(title), "data-section": title },
    el("summary", {}, title), ...children);
}
function badge(kind, label) { return el("span", { class: `badge ${kind}` }, label ?? kind); }
function errorBox(msg) { return msg ? el("p", { class: "error", role: "alert" }, msg) : null; }

async function call(name, ...args) {
  state.error = "";
  try {
    return await api()[name](...args);
  } catch (e) {
    state.error = String(e?.message ?? e);
    render();
    document.querySelector("#page .error")?.scrollIntoView({ block: "nearest" }); // a button low on the page would otherwise seem to do nothing
    throw e;
  }
}

// Inside WSL2 a user may paste a Windows path (C:\Users\me\a.iso); Go turns it into the Linux
// path. Anywhere else, and for a Linux path, it comes back unchanged.
async function norm(v) {
  try { return api()?.NormalizePath ? await api().NormalizePath(v) : v; } catch { return v; }
}
// A path field that accepts Windows paths: re-render only when the text changed, so tabbing
// from field to field keeps its focus.
function pathText(value, set, attrs = {}) {
  return text(value, async (v) => {
    const n = await norm(v);
    set(n);
    if (n !== v) render();
  }, attrs);
}
// Adds the Windows form of the ISO path to a result when the app runs inside WSL2.
async function withWindowsPath(r) {
  if (r?.iso && state.env?.wsl2 && api()?.WindowsPath) {
    try { r.winPath = await api().WindowsPath(r.iso); } catch { /* shown without it */ }
  }
  return r;
}

async function save() {
  if (!state.project) return;
  state.project.page = state.page;
  await call("SaveProject", state.dir, state.project);
}

async function go(page) {
  if (state.project && state.page >= 1 && state.page <= P.kernel) {
    try { await save(); } catch { return; }
  }
  state.page = page;
  if (state.project && page >= 1) { state.project.page = page; try { await call("SaveProject", state.dir, state.project); } catch { /* shown */ } }
  if (page === P.options || page === P.kernel || page === P.review) state.findings = await call("Check", state.dir).catch(() => []);
  if (page === P.options || page === P.customize) await loadWineVersions();
  if (page === P.gate) { state.gate = await call("Gate", state.dir).catch(() => null); state.ticked = false; }
  if (page === P.result) state.result = await withWindowsPath(await call("LastResult", state.dir).catch(() => null));
  render();
  document.getElementById("page").focus();
}

function renderSteps() {
  const nav = document.getElementById("steps");
  // replaceChildren turns null into the text "null", so drop the absent items first.
  nav.replaceChildren(...[
    el("h1", {}, "ISO Builder"),
    el("ol", {}, pages.map((p) =>
      el("li", {}, el("button", {
        type: "button",
        disabled: !state.project && p.n > 1,
        "aria-current": state.page === p.n ? "step" : "false",
        onclick: () => go(p.n),
      }, `${p.n}. ${p.title}`)))),
    state.project ? el("p", { class: "muted small" }, `Project: ${state.dir}`) : null,
    // The app may be an older build without History().
    state.project && api()?.History ? el("p", {}, el("button", { type: "button", class: "link", onclick: openHistory }, "History and sharing")) : null,
    state.project ? el("button", { type: "button", class: "link", onclick: copyDiagnostics }, "Copy diagnostics bundle") : null,
  ].filter(Boolean));
}

async function copyDiagnostics() {
  const p = await call("DiagnosticsBundle", state.dir);
  alertInline(`Diagnostics bundle written to ${p}. Secrets and user names are masked.`);
}
function alertInline(msg) { state.notice = msg; render(); }

function nav(canNext = true, nextLabel = "Next") {
  return el("div", { class: "nav" },
    state.page > 1 ? el("button", { type: "button", onclick: () => go(state.page - 1) }, "Back") : el("span"),
    state.page < P.result ? el("button", { type: "button", class: "primary", disabled: !canNext, onclick: () => go(state.page + 1) }, nextLabel) : null);
}

function render() {
  renderSteps();
  const page = document.getElementById("page");
  // Read here and not from the toggle event: a choice made right after opening a section could
  // render the page before that event arrives, and the section closed again.
  for (const d of page.querySelectorAll("details[data-section]")) openSections[d.open ? "add" : "delete"](d.dataset.section);
  const p = pages.find((x) => x.n === state.page);
  const body = p ? p.render() : state.page === "history" ? pageHistory() : pageStart();
  // The page is rebuilt on every build event: keep the log on its newest line unless it was scrolled up.
  const was = page.querySelector("pre.log");
  const follow = !was || was.scrollHeight - was.scrollTop - was.clientHeight < 8, top = was?.scrollTop || 0;
  page.replaceChildren(...[
    errorBox(state.error),
    state.notice ? el("p", { class: "notice", role: "status" }, state.notice) : null,
    body].filter(Boolean));
  const log = page.querySelector("pre.log");
  if (log) log.scrollTop = follow ? log.scrollHeight : top;
  state.notice = "";
}

// ---------- history and sharing (D-050) ----------
let historyList = [];
async function openHistory() {
  if (state.page >= 1 && state.page <= P.kernel) await save();
  historyList = await call("History", state.dir) || [];
  state.page = "history";
  render();
  document.getElementById("page").focus();
}
// The settings changed as a whole: show them from the start.
async function replaceProject(p, message) {
  state.project = p;
  state.gate = null;
  state.ticked = false;
  await go(1);
  alertInline(message);
}
function pageHistory() {
  const kinds = { build: "Built", "before restore": "Settings before a restore", "before import": "Settings before an import" };
  const restore = async (h) => replaceProject(await call("RestoreHistory", state.dir, h.id), "These settings are back. The ones you had are in the history.");
  const exportZip = async () => {
    const r = await call("ExportSettings", state.dir);
    if (r?.file) alertInline(`Settings written to ${r.file}.${r.leftOut?.length ? ` Not in it, because they are mostly not yours to pass on: ${r.leftOut.join(", ")}.` : ""}`);
  };
  const importZip = async () => {
    const f = await call("PickFile", "Settings zip", "*.zip");
    if (!f) return;
    const p = await call("ImportSettings", state.dir, f);
    const own = (p.shellSteps?.length || 0) + (p.extraFiles?.length || 0) + (p.customSources?.length || 0);
    await replaceProject(p, `Settings imported. The ones you had are in the history.${own ? ` The zip brought ${own} shell steps, files or package sources of its own: read them on page 10 before you confirm.` : ""}`);
  };
  return el("section", {},
    el("h2", {}, "History and sharing"),
    el("p", { class: "muted" }, "Every finished build keeps its settings here. Bringing them back also brings back the date of the Ubuntu packages, so a new build uses the same versions."),
    historyList.length ? el("ul", { class: "findings", "data-testid": "history" }, historyList.map((h) => el("li", {},
      el("strong", {}, `${kinds[h.kind] || h.kind}: ${h.name} ${h.version}`), ` ${new Date(h.when).toLocaleString()} `,
      el("button", { type: "button", disabled: state.building, "aria-label": `Use the settings of ${h.id}`, onclick: () => restore(h) }, "Use these settings"),
      h.iso ? el("div", { class: "muted small" }, `${h.iso}${h.present ? ` (${(h.bytes / 1e9).toFixed(2)} GB)` : " (no longer there)"}`) : null,
      h.result ? el("div", { class: "muted small" }, h.result) : null))) : el("p", {}, "Nothing was built from this project yet."),
    el("h3", {}, "Share your settings"),
    el("p", { class: "muted" }, "One zip with every choice, your pictures and your icon zip, for another computer or another person. Your Windows installers and the folders of this computer are not in it."),
    el("div", { class: "row" },
      el("button", { type: "button", onclick: exportZip }, "Export settings…"),
      el("button", { type: "button", disabled: state.building, onclick: importZip }, "Import settings…")),
    el("p", { class: "muted small" }, "An import keeps this project's name, source ISO, folders and Windows files."),
    el("div", { class: "nav" }, el("button", { type: "button", onclick: () => go(Math.max(1, state.project.page || 1)) }, "Back to the wizard")));
}

// ---------- start: environment check, open or create ----------
function pageStart() {
  const out = el("div", { "aria-live": "polite" });
  const openDir = pathText(state.dir, (v) => { state.dir = v; });
  return el("section", {},
    el("h2", {}, "Start"),
    el("p", { class: "muted" }, "Check the Linux build environment (WSL2 on Windows, this machine on Linux), then open a project folder or create a new one on page 1."),
    wslBanner(),
    el("button", { type: "button", onclick: () => checkEnv(out) }, "Check build environment"), out,
    el("h3", {}, "Open an existing project"),
    field("Project folder", openDir),
    el("div", { class: "row" },
      el("button", { type: "button", onclick: async () => { const d = await call("PickFolder", "Project folder"); if (d) { state.dir = d; render(); } } }, "Browse…"),
      el("button", { type: "button", class: "primary", onclick: openProject }, "Open project")),
    el("h3", {}, "New project"),
    el("button", { type: "button", class: "primary", onclick: () => { state.page = 1; render(); } }, "Create a new project"));
}

// Shown only when the app itself runs inside a WSL2 distro (WSLg). Says what is different there.
function wslBanner() {
  const e = state.env;
  if (!e?.wsl2) return null;
  return el("div", { class: "notice", role: "note" },
    el("strong", {}, `Running inside WSL2 (${e.distro}).`),
    el("ul", {},
      el("li", {}, "The build works on this distro's Linux disk, never on a Windows drive, so it stays fast and keeps permissions."),
      el("li", {}, e.interop
        ? "Root for the build comes from wsl.exe, so no password is asked."
        : "Windows interop is off: the build asks for sudo, which needs a terminal. Turn interop on in /etc/wsl.conf."),
      e.outputWin ? el("li", {}, `Finished ISOs go to ${e.outputWin} on Windows by default.`) : null,
      e.isoDir ? el("li", {}, "The ISO dialog starts in your Windows Downloads folder. You can also paste a Windows path such as C:\\Users\\you\\Downloads\\ubuntu.iso.") : null,
      !e.gui ? el("li", {}, "No WSLg display was found.") : null));
}

async function checkEnv(out) {
  out.replaceChildren(el("p", { class: "muted" }, "Checking…"));
  const res = await call("Preflight");
  if (res.guidance) { out.replaceChildren(el("pre", { class: "guidance" }, res.guidance)); return; }
  const r = res.report;
  out.replaceChildren(el("p", {}, `${r.host}, work directory ${r.workDir}`),
    el("ul", { class: "results" }, r.results.map((x) => el("li", {}, badge(x.status), ` ${x.title}: ${x.detail}`, x.fix && x.status !== "pass" ? el("div", { class: "muted small" }, `Fix: ${x.fix}`) : null))));
}

async function openProject() {
  state.dir = await norm(state.dir);
  state.project = await call("OpenProject", state.dir);
  localStorage.setItem("isobuilder.dir", state.dir);
  await go(Math.max(1, state.project.page || 1));
}

// ---------- page 1 ----------
const draft = { dir: "", iso: "", sums: "", name: "", id: "", label: "" };
let creating = false; // page 1 is verifying an ISO: one at a time, and the button says so
function pageSource() {
  if (state.project) {
    const p = state.project;
    const s = p.source;
    return el("section", {},
      el("h2", {}, "1. Project and source ISO"),
      el("dl", { class: "facts" },
        el("dt", {}, "Source ISO"), el("dd", {}, s.iso),
        el("dt", {}, "Release"), el("dd", {}, `Ubuntu ${releaseLabel(s.release)} (${s.suite}), GNOME Shell ${s.shellMajor}, ${s.installSourcesForm} install-sources`),
        el("dt", {}, "SHA-256"), el("dd", { class: "mono" }, s.sha256),
        el("dt", {}, "Signature"), el("dd", {}, s.signatureOk ? badge("pass", "passed") : badge("fail", "failed"))),
      field("OS name", text(p.name, (v) => { p.name = v; })),
      field("OS id", text(p.id, (v) => { p.id = v; }, { pattern: "[a-z0-9][a-z0-9-]*" }), "Lower-case letters, digits and '-'."),
      field("Version", text(p.version, (v) => { p.version = v; }), "YYYY.MM.DD, optionally .N"),
      field("ISO label", text(p.isoLabel, (v) => { p.isoLabel = v; }, { maxlength: 32 }), "At most 32 characters."),
      field("Output folder", pathText(p.outputDir, (v) => { p.outputDir = v; })),
      field("Work folder (in the build environment, ext4)", text(p.workDir, (v) => { p.workDir = v; })),
      nav());
  }
  // Inside WSL2 the project folder defaults to the Linux disk and the output to Windows.
  const suggestedDir = state.env?.projectsDir ? `${state.env.projectsDir}/${draft.id || "<OS id>"}` : "";
  const create = async () => {
    if (creating) return;
    creating = true;
    state.error = "";
    state.stages = {};
    state.log = [];
    render();
    try {
      const dir = (await norm(draft.dir)) || (state.env?.projectsDir && draft.id ? `${state.env.projectsDir}/${draft.id}` : "");
      const p = await call("CreateProject", { Dir: dir, ISO: await norm(draft.iso), Sums: await norm(draft.sums), Name: draft.name, ID: draft.id, Label: draft.label });
      state.dir = dir;
      localStorage.setItem("isobuilder.dir", state.dir);
      if (state.env?.outputDir) p.outputDir = `${state.env.outputDir}/${p.id}`; // saved when the page changes
      state.project = p;
      await go(2);
    } finally {
      creating = false;
      if (state.page === 1 && !state.project) render();
    }
  };
  return el("section", {},
    el("h2", {}, "1. Project and source ISO"),
    el("p", { class: "muted" }, "Pick a stock Ubuntu Desktop ISO from 24.04 to 26.10: the LTS releases (24.04, 26.04) are the tested ones; 24.10, 25.04, 25.10 and 26.10 are experimental. It is checked against the signed SHA256SUMS before anything else."),
    field("Stock ISO", pathText(draft.iso, (v) => { draft.iso = v; })),
    el("button", { type: "button", onclick: async () => { draft.iso = await call("PickFile", "Stock Ubuntu ISO", "*.iso"); render(); } }, "Browse…"),
    field("SHA256SUMS (optional, default next to the ISO)", pathText(draft.sums, (v) => { draft.sums = v; })),
    field("Project folder", pathText(draft.dir, (v) => { draft.dir = v; }), suggestedDir ? `Leave empty to use ${suggestedDir}` : undefined),
    field("OS name", text(draft.name, (v) => { draft.name = v; })),
    field("OS id", text(draft.id, (v) => { draft.id = v; }), "Lower-case letters, digits and '-'."),
    field("ISO label (optional)", text(draft.label, (v) => { draft.label = v; }, { maxlength: 32 })),
    el("div", { class: "nav" }, el("button", { type: "button", onclick: () => { state.page = 0; render(); } }, "Back"),
      el("button", { type: "button", class: "primary", disabled: creating, onclick: create }, creating ? "Verifying the ISO…" : "Verify ISO and create project")),
    creating ? el("p", { class: "muted small", role: "status" }, "The whole ISO is read to check it, which takes a few minutes.") : null,
    progressList());
}

// Ubuntu releases the builder accepts (internal/release, D-027): the two LTS releases are tested,
// the other four are experimental.
const RELEASES = { "24.04": "LTS", "24.10": "interim, experimental", "25.04": "interim, experimental", "25.10": "interim, experimental", "26.04": "LTS", "26.10": "interim, experimental" };
function releaseLabel(v) { return RELEASES[v] ? `${v} (${RELEASES[v]})` : v; }

// ---------- page 2 ----------
function pageSources() {
  const p = state.project;
  const box = el("ul", { class: "sources" }, el("li", { class: "muted" }, "Loading…"));
  call("Sources", p.source.suite).then((lines) => box.replaceChildren(...lines.map((l) => el("li", {}, badge("locked", "stable official"), " ", el("code", {}, l)))));
  p.customSources = p.customSources || [];
  return el("section", {},
    el("h2", {}, "2. Sources"),
    el("p", { class: "muted" }, "The three official Ubuntu lines are locked. Custom sources must be signed: give the key file and its fingerprint."),
    box,
    el("h3", {}, "Custom signed sources"),
    el("ul", {}, p.customSources.map((s, i) => el("li", {}, `${s.uri} ${s.suite} ${s.components.join(" ")} `,
      el("button", { type: "button", class: "link", onclick: () => { p.customSources.splice(i, 1); render(); } }, "Remove")))),
    customSourceForm(p),
    nav());
}
function customSourceForm(p) {
  const s = { uri: "", suite: "", components: "main", keyFile: "", keyFingerprint: "" };
  return el("details", {}, el("summary", {}, "Add a custom source"),
    field("URI", text("", (v) => { s.uri = v; })), field("Suite", text("", (v) => { s.suite = v; })),
    field("Components", text("main", (v) => { s.components = v; })), field("Key file", text("", (v) => { s.keyFile = v; })),
    field("Key fingerprint", text("", (v) => { s.keyFingerprint = v; })),
    el("button", { type: "button", onclick: () => { p.customSources.push({ ...s, components: s.components.split(/\s+/).filter(Boolean) }); render(); } }, "Add"));
}

// ---------- selected apps box (pages 3 and 4) ----------
function lockedApps() {
  const p = state.project;
  const l = [];
  if (p.audio?.enabled) l.push("pipewire-jack", "rt-tests", "rtirq-init");
  if (p.legacy?.zram) l.push("systemd-zram-generator");
  l.push("gnome-shell-extensions (theme)");
  return l;
}
function selectedBox() {
  const p = state.project;
  p.ubuntuApps = p.ubuntuApps || [];
  p.githubApps = p.githubApps || [];
  return el("aside", { class: "selected", "aria-label": "Selected apps" },
    el("h3", {}, "Selected apps"),
    el("ul", {},
      lockedApps().map((n) => el("li", {}, badge("locked", "locked"), " ", n)),
      p.ubuntuApps.map((a, i) => el("li", {}, badge("official", "stable official"), ` ${a.name} ${a.version} `,
        el("button", { type: "button", class: "link", "aria-label": `Remove ${a.name}`, onclick: () => { p.ubuntuApps.splice(i, 1); render(); } }, "Remove"))),
      p.githubApps.map((a, i) => el("li", {}, badge("github", "github"), ` ${a.repo} @ ${a.commit.slice(0, 12)} `,
        el("button", { type: "button", class: "link", "aria-label": `Remove ${a.repo}`, onclick: () => { p.githubApps.splice(i, 1); render(); } }, "Remove")))));
}

// ---------- page 3 ----------
// The music programs Nix-DAW-OS offers that Ubuntu has as packages (read in 24.04 and 26.04).
const MUSIC = [
  ["ardour", "Ardour", "Record, edit and mix"], ["lsp-plugins", "LSP Plugins", "Equalisers, compressors, limiters and more"],
  ["calf-plugins", "Calf Plugins", "Effects and instruments"], ["x42-plugins", "x42 Plugins", "Meters, MIDI tools and effects"],
  ["dragonfly-reverb", "Dragonfly Reverb", "Halls, rooms and plates"], ["carla", "Carla", "Runs plug-ins by themselves"],
  ["qpwgraph", "qpwgraph", "Shows and changes PipeWire connections"], ["a2jmidid", "a2jmidid", "Older MIDI devices in JACK programs"],
  ["ffado-tools", "FFADO", "FireWire audio interfaces"], ["ffado-mixer-qt4", "FFADO mixer", "Mixer for FireWire interfaces"],
  ["ffmpeg", "FFmpeg", "Converts audio and video files"], ["alsa-tools", "ALSA tools", "Settings of some sound cards"],
  ["alsa-tools-gui", "ALSA tools with windows", "The same, with windows"],
];
function musicList(p) {
  const has = (n) => p.ubuntuApps.some((a) => a.name === n);
  const set = (n, v) => {
    if (!v) p.ubuntuApps = p.ubuntuApps.filter((a) => a.name !== n);
    else if (!has(n)) p.ubuntuApps.push({ name: n, version: "", component: "universe" });
  };
  const all = (v) => { for (const [n] of MUSIC) set(n, v); render(); };
  return section("Music software",
    el("div", { class: "row" },
      el("button", { type: "button", "data-testid": "music-all", onclick: () => all(true) }, "Select all"),
      el("button", { type: "button", "data-testid": "music-none", onclick: () => all(false) }, "Select none")),
    el("div", { class: "grid wide" }, MUSIC.map(([n, title, why]) => el("div", {},
      check(title, has(n), (v) => { set(n, v); render(); }), el("p", { class: "muted small hint-under" }, why)))));
}
let ubuntuResults = { results: [], stale: [] };
function pageUbuntu() {
  const p = state.project;
  const q = el("input", { type: "search", placeholder: "Search packages, e.g. ardour", "aria-label": "Search Ubuntu packages" });
  const run = async () => { ubuntuResults = await call("SearchUbuntu", p.source.suite, q.value); render(); setTimeout(() => document.querySelector("input[type=search]")?.focus(), 0); };
  q.addEventListener("keydown", (e) => { if (e.key === "Enter") run(); });
  return el("section", { class: "split" },
    el("div", {},
      el("h2", {}, "3. Official Ubuntu apps"),
      musicList(p),
      el("h3", {}, "Any other package"),
      el("div", { class: "row" }, q, el("button", { type: "button", onclick: run }, "Search")),
      ubuntuResults.stale?.length ? el("p", { class: "warn" }, `Offline: using cached package data. ${ubuntuResults.stale.join(" ")}`) : null,
      el("ul", { class: "results" }, ubuntuResults.results.map((r) => el("li", {},
        el("button", { type: "button", class: "result", onclick: () => { if (!p.ubuntuApps.some((a) => a.name === r.name)) p.ubuntuApps.push({ name: r.name, version: r.version, component: r.component }); render(); } },
          badge("official", r.origin), ` ${r.name} ${r.version} `, el("span", { class: "muted" }, `${r.component}, ${Math.round(r.installedSizeKB / 1024)} MB: ${r.summary}`))))),
      nav()),
    selectedBox());
}

// ---------- page 4 ----------
let ghResults = [];
function pageGitHub() {
  const p = state.project;
  const q = el("input", { type: "search", placeholder: "Search GitHub repositories", "aria-label": "Search GitHub" });
  const run = async () => { ghResults = await call("SearchGitHub", q.value) || []; render(); };
  q.addEventListener("keydown", (e) => { if (e.key === "Enter") run(); });
  return el("section", { class: "split" },
    el("div", {},
      el("h2", {}, "4. GitHub apps"),
      el("p", { class: "muted" }, "Selected repositories are pinned to their current commit and placed as zip files on every new user's desktop."),
      el("div", { class: "row" }, q, el("button", { type: "button", onclick: run }, "Search")),
      el("ul", { class: "results" }, ghResults.map((r) => el("li", {},
        el("button", { type: "button", class: "result", onclick: async () => {
          const commit = await call("PinGitHub", r.fullName, r.defaultBranch);
          if (!p.githubApps.some((a) => a.repo === r.fullName)) p.githubApps.push({ repo: r.fullName, commit, licence: r.licence, sizeKB: r.sizeKB, archived: r.archived });
          render();
        } }, badge("github"), ` ${r.fullName} `, el("span", { class: "muted" }, `★${r.stars} ${r.licence || "no licence"}${r.archived ? ", archived" : ""}: ${r.description || ""}`))))),
      nav()),
    selectedBox());
}

// ---------- page 5 ----------
function status(id) {
  const f = state.findings.filter((x) => x.id.startsWith(id));
  if (f.some((x) => x.severity === "error")) return badge("fail", "error");
  if (f.some((x) => x.severity === "warning")) return badge("warn", "warning");
  return badge("pass", "ok");
}
// The Wine versions of the ISO's release, and whether iLok is offered on it.
async function loadWineVersions() {
  // The app may be an older build without WineVersions().
  state.wineVersions = state.project && api()?.WineVersions ? await api().WineVersions(state.project.source.release).catch(() => null) : null;
}
function ilokOption() {
  const p = state.project, wv = state.wineVersions;
  const off = !!wv && !wv.ilok; // not offered on this release; a ticked box stays usable so it can be cleared
  return el("div", { class: "check-block" },
    check("iLok License Manager — experimental, not known to work (SC7)", p.wine.ilok, (v) => { p.wine.ilok = v; if (v && p.source.release === "24.04") p.wine.yabridge = true; render(); },
      { disabled: !p.wine.enabled || (off && !p.wine.ilok) }), status("CMP-ILOK"),
    wv && off ? el("p", { class: "error small", role: "note" }, wv.ilokNotice) : null,
    wv && !off && p.wine.ilok ? el("p", { class: "muted small hint-under", role: "note" },
      `${wv.ilokNotice} Wine 9.4 is installed too, for iLok only: the build compiles it from its official source, which takes much longer and makes the ISO larger. With yabridge, plugins installed with wine-ilok into the iLok prefix run under Wine 9.4 in your DAW.`) : null);
}
// The Win32 subsystem (D-043). The note and its button come from the check CMP-WIN32-NTSYNC.
function win32Option() {
  const p = state.project;
  const f = p.wine.enabled && p.wine.win32Subsystem ? state.findings.find((x) => x.id === "CMP-WIN32-NTSYNC") : null;
  const recheck = async () => { await save(); state.findings = await call("Check", state.dir).catch(() => []); render(); };
  return el("div", { class: "check-block" },
    check("Win32 subsystem (Windows API: kernel32, user32, ntdll)", p.wine.enabled && !!p.wine.win32Subsystem,
      async (v) => { p.wine.win32Subsystem = v; try { await recheck(); } catch { /* shown */ } }, { disabled: !p.wine.enabled, "data-testid": "win32-subsystem" }),
    el("p", { class: "muted small hint-under" },
      "Loads the Linux kernel's NT synchronisation driver at boot, checks Wine's Windows DLLs during the build, and adds the win32-subsystem command, which shows the state of each layer. Windows drivers (.sys) cannot run."),
    f ? el("div", { class: "hint-under", role: "note", "data-testid": "win32-note" },
      el("p", { class: "muted small" }, f.message),
      el("ul", {}, (f.fixes || []).map((x) => el("li", { class: "muted small" }, x))),
      f.fixAction ? el("button", { type: "button", "data-testid": "win32-fix", onclick: async () => {
        state.project = await call("ApplyFix", state.dir, f.fixAction); state.findings = await call("Check", state.dir); render();
      } }, "Apply fix") : null) : null);
}
function pageOptions() {
  const p = state.project;
  const noYabridge = p.source.release !== "24.04"; // yabridge 5.1.1 needs Wine Staging 9.21, which only 24.04 can install (SC6)
  return el("section", {},
    el("h2", {}, "5. Always included and options"),
    el("h3", {}, "Always included"),
    check("Theme stack (WhiteSur, User Themes) — options on page 6, add-ons on page 7", true, () => {}, { disabled: true }), status("CMP-THEME"),
    check("Legacy-hardware support (zram, adaptive effects)", true, () => {}, { disabled: true }), status("CMP-LEGACY"),
    el("h3", {}, "On by default"),
    check("Audio workstation", p.audio.enabled, (v) => { p.audio.enabled = v; render(); }), status("CMP-AUDIO"),
    check("Windows .exe apps (Wine)", p.wine.enabled, (v) => { p.wine.enabled = v; render(); }), status("CMP-WINE"),
    el("div", { class: "check-block" },
      check("Open Windows apps like native apps (.exe, .msi, .msix, .appx)", p.wine.enabled && p.wine.windowsApps !== false,
        (v) => { p.wine.windowsApps = v; }, { disabled: !p.wine.enabled, "data-testid": "windows-apps" }),
      el("p", { class: "muted small hint-under" },
        "Double-click a .exe or .msi to run it with Wine, start ./program.exe from a terminal, and install .msix/.appx packages into the app grid. Microsoft Store (UWP) apps cannot run under Wine.")),
    win32Option(),
    el("div", { class: "check-block" },
      check("Disable automatic Ubuntu updates", p.updates.autoUpdatesOff, (v) => { p.updates.autoUpdatesOff = v; render(); }, { "data-testid": "updates-off" }),
      el("p", { class: "muted small hint-under" }, "recommended for WhiteSur & Audio Workstations")),
    el("h3", {}, "Off by default (opt-in)"),
    check("Penguins' Eggs (SC8)", p.penguinsEggs, (v) => { p.penguinsEggs = v; }), status("CMP-EGGS"),
    ilokOption(),
    check(noYabridge ? `yabridge (not offered on ${p.source.release}: needs Wine 9.21, unavailable there — SC6)` : "yabridge", p.wine.yabridge,
      (v) => { p.wine.yabridge = v; }, { disabled: !p.wine.enabled || noYabridge }),
    windowsSection(p),
    nav());
}
// The user's own Windows software (D-047).
let windowsParts = null;
const INSTALLER_KINDS = { msi: "Windows Installer", inno: "Inno Setup", nsis: "NSIS", burn: "WiX", advanced: "Advanced Installer", installshield: "InstallShield", other: "unknown kind" };
function windowsSection(p) {
  if (!api()?.WindowsParts || !p.windows) return null;
  if (!windowsParts) { call("WindowsParts").then((l) => { windowsParts = l; render(); }).catch(() => {}); return null; }
  const w = p.windows, off = { disabled: !p.wine.enabled };
  w.parts = w.parts || []; w.installers = w.installers || []; w.programs = w.programs || [];
  const add = async (program) => {
    const files = await call("PickFiles", program ? "Windows programs" : "Windows installers", program ? "*.exe" : "*.exe;*.msi");
    if (!files?.length) return;
    p.windows = await call("AddWindows", w, files, program);
    render();
  };
  const row = (list, it, i, installer) => el("li", { class: "winfile" },
    el("div", { class: "grid wide" },
      field(`Name of ${it.file}`, text(it.name, (v) => { it.name = v.trim(); })),
      installer ? field(`Switches for ${it.file}`, text(it.switches, (v) => { it.switches = v.trim(); render(); }, { placeholder: it.kind === "other" ? "for example /S" : "known, nothing to type" })) : null),
    el("div", { class: "row" },
      installer ? check(`Install ${it.name} at the first sign-in`, it.firstStart, (v) => { it.firstStart = v; render(); }, off) : null,
      el("span", { class: "muted small" }, `${installer ? `${INSTALLER_KINDS[it.kind] || it.kind}, ` : ""}${(it.size / 1e6).toFixed(1)} MB`),
      el("button", { type: "button", class: "link", "aria-label": `Remove ${it.file}`, onclick: () => { list.splice(i, 1); render(); } }, "Remove")),
    installer && it.firstStart && it.kind === "other" && !it.switches ? el("p", { class: "warn small" }, "The builder does not know how this installer runs without questions, so its window will open at the first sign-in.") : null);
  return el("div", { "data-testid": "windows-software" },
    el("h3", {}, "Your Windows software"),
    p.wine.enabled ? null : el("p", { class: "warn" }, "Wine is off, so none of this is used."),
    el("div", { class: "check-block" },
      check("WineASIO (ASIO driver for Windows music programs)", p.wine.wineasio, (v) => { p.wine.wineasio = v; }, off),
      el("p", { class: "muted small hint-under" }, "Windows music programs get low latency through PipeWire. The build compiles it from its pinned source.")),
    el("div", { class: "check-block" },
      check("Window that installs many plug-ins one after another", w.window, (v) => { w.window = v; }, off),
      el("p", { class: "muted small hint-under" }, "Adds \"Install Windows plug-ins\" to the menu: choose any number of .exe and .msi files and let it run.")),
    el("h4", {}, "Installers"),
    el("p", { class: "muted small" }, "Copied onto the ISO. They wait in the window above, or install by themselves at the first sign-in. Keep such an ISO to yourself unless the makers allow sharing."),
    el("ul", { class: "findings" }, w.installers.map((it, i) => row(w.installers, it, i, true))),
    el("button", { type: "button", ...off, onclick: () => add(false) }, "Add installers…"),
    el("h4", {}, "Programs that need no installation"),
    el("ul", { class: "findings" }, w.programs.map((it, i) => row(w.programs, it, i, false))),
    el("button", { type: "button", ...off, onclick: () => add(true) }, "Add programs…"),
    el("h4", {}, "Windows parts"),
    el("p", { class: "muted small" }, "Downloaded from their makers at the first sign-in, so that computer needs the internet then."),
    el("div", { class: "grid wide" }, windowsParts.map((x) => el("div", {},
      check(x.name, w.parts.includes(x.id), (v) => { w.parts = v ? [...w.parts, x.id] : w.parts.filter((y) => y !== x.id); render(); }, off),
      el("p", { class: "muted small hint-under" }, x.why)))));
}

// ---------- page 6 ----------
function wineSection(w) {
  const wv = state.wineVersions, release = state.project.source.release;
  if (!wv) return section("Wine", field("Branch", select(w.branch, ["staging", "stable"], (v) => { w.branch = v; })),
    field("Version", text(w.version, (v) => { w.version = v; })));
  const list = wv[w.branch] || [];
  const known = list.includes(w.version);
  // A version the release does not have stays visible and marked; it is never swapped silently (rule 7).
  const options = known || !w.version ? list : [w.version, ...list];
  const label = (v) => v === w.version && !known ? `${v} (not available for Ubuntu ${release})` : v.includes("~rc") ? `${v} (release candidate)` : v;
  const pick = (branch) => {
    w.branch = branch;
    const l = wv[branch] || [];
    if (l.length && !l.includes(w.version)) w.version = l.find((v) => !v.includes("~")) || l[0];
    render();
  };
  return section("Wine",
    field("Branch", select(w.branch, ["staging", "stable", "devel"].filter((b) => wv[b]?.length || b === w.branch), pick)),
    field("Version", el("select", { onchange: (e) => { w.version = e.target.value; render(); } },
      options.map((v) => el("option", { value: v, selected: v === w.version }, label(v))))));
}
// A dropdown whose entries show a label that differs from the stored value.
function choice(value, choices, onchange) {
  return el("select", { onchange: (e) => onchange(e.target.value) },
    choices.map((c) => el("option", { value: c.value, selected: c.value === value }, c.label)));
}
// A path field with its own Browse button; browse() resolves to "" when the dialog is closed.
function browseField(label, value, set, browse, hint) {
  return el("div", {},
    el("div", { class: "browse" }, field(label, pathText(value, set)),
      el("button", { type: "button", "aria-label": `Browse: ${label}`, onclick: async () => {
        const picked = await browse();
        if (picked) set(await norm(picked));
        render();
      } }, "Browse…")),
    hint ? el("p", { class: "muted small" }, hint) : null);
}
// "Background select" and "Change icon pack" (page 6, Theme).
function lookFields(t) {
  const background = t.wallpaper ? t.background || "builder" : "ubuntu";
  const pack = t.iconPack || "macos27";
  return [
    el("div", { class: "grid wide" },
      field("Background select", choice(background, themeChoices.backgrounds, (v) => {
        t.wallpaper = v !== "ubuntu"; // the Wallpaper add-on of page 7 is the same setting
        if (t.wallpaper) t.background = v;
        render();
      })),
      field("Change icon pack", choice(pack, themeChoices.iconPacks, (v) => { t.iconPack = v; render(); }))),
    background === "custom" ? browseField("Your picture (JPG or PNG)", t.backgroundFile, (v) => { t.backgroundFile = v; },
      () => call("PickFile", "Background picture", "*.jpg;*.jpeg;*.png")) : null,
    pack === "macos27" ? browseField("Your copy of the icon pack (folder)", t.iconFolder, (v) => { t.iconFolder = v; },
      () => call("PickFolder", "Icon pack folder"),
      "Optional. Left empty, the build downloads the pinned version (about 250 MB). These are Apple's icons and have no licence: keep such an ISO to yourself.") : null,
    pack === "custom" ? browseField("Your icon pack (zip)", t.iconZip, (v) => { t.iconZip = v; },
      () => call("PickFile", "Icon pack", "*.zip"), "A zip with one or more icon themes, as offered on icon theme sites.") : null,
  ];
}
// Fonts, pointer, terminal and dock (D-048). An empty value keeps the image as it was before.
const picks = (first, list) => [{ value: "", label: first }, ...list];
function fontFields(t) {
  const set = (k, n) => (v) => { t[k] = n ? Number(v) || 0 : v; render(); };
  return section("Fonts and pointer",
    el("div", { class: "grid" },
      // Inter is the add-on of page 7; here it is one of the fonts.
      field("Font", choice(t.font || (t.interFont ? "Inter" : ""), picks("Ubuntu's own", themeChoices.fonts), (v) => { t.interFont = v === "Inter"; t.font = v === "Inter" ? "" : v; render(); })),
      field("Font size (0 = usual)", num(t.fontSize, set("fontSize", true), { min: 0, max: 20 })),
      field("Font for terminal and code", choice(t.monoFont || "", picks("Ubuntu's own", themeChoices.monoFonts), set("monoFont"))),
      field("Terminal font size (0 = usual)", num(t.monoSize, set("monoSize", true), { min: 0, max: 24 })),
      field("Pointer", choice(t.cursor || "", picks("Matches the theme", themeChoices.cursors), set("cursor"))),
      field("Pointer size", choice(String(t.cursorSize || 0), [["0", "Usual"], ["24", "24"], ["32", "32"], ["48", "48"], ["64", "64"]].map(([value, label]) => ({ value, label })), set("cursorSize", true)))));
}
function terminalFields(t) {
  const schemes = themeChoices.terminalSchemes;
  const shown = t.terminalScheme === "custom" ? t.terminalColors : schemes.find((x) => x.name === t.terminalScheme)?.colors;
  const names = ["Background", "Darker panel", "Selection", "Comments", "Dim text", "Text", "Light text", "Brightest text", "Red", "Orange", "Yellow", "Green", "Cyan", "Blue", "Purple", "Brown"];
  const pick = (v) => {
    // Your own colours start from the scheme that was chosen last.
    if (v === "custom") t.terminalColors = [...(shown || schemes[0].colors)];
    t.terminalScheme = v; render();
  };
  return section("Terminal",
    el("div", { class: "grid" },
      field("Terminal colours", choice(t.terminalScheme || "", [...picks("Ubuntu's own", schemes.map((x) => ({ value: x.name, label: `${x.name} (${x.mode})` }))), { value: "custom", label: "My own colours" }], pick)),
      field("Terminal opacity (0 = usual, 40 to 100 %)", num(t.terminalOpacity, (v) => { t.terminalOpacity = v; render(); }, { min: 0, max: 100 }))),
    shown ? el("div", { class: "swatches", "aria-label": "Terminal colours" }, shown.map((c, i) => t.terminalScheme === "custom"
      ? colour(c, (v) => { t.terminalColors[i] = v; render(); }, names[i]) : el("span", { style: `background:#${c}`, title: names[i] }))) : null,
    shown ? el("pre", { class: "term", style: `background:#${shown[0]};color:#${shown[5]}` },
      el("span", { style: `color:#${shown[11]}` }, "you@studio"), ":", el("span", { style: `color:#${shown[13]}` }, "~/Music"), "$ ls\n",
      el("span", { style: `color:#${shown[12]}` }, "song.wav  "), el("span", { style: `color:#${shown[14]}` }, "mix.ardour  "), el("span", { style: `color:#${shown[8]}` }, "error")) : null);
}
function dockFields(t) {
  const own = t.dockApps || [], known = themeChoices.dockApps;
  const label = (id) => known.find((x) => x.id === id)?.label || id;
  const move = (i, d) => { const l = [...own]; [l[i], l[i + d]] = [l[i + d], l[i]]; t.dockApps = l; render(); };
  let other = "";
  return section("Programs in the dock",
    el("p", { class: "muted small" }, own.length ? "From left to right, or from top to bottom." : "Ubuntu's own choice. Add a program to make your own list."),
    el("ol", {}, own.map((id, i) => el("li", {}, `${label(id)} `,
      el("button", { type: "button", class: "link", disabled: i === 0, "aria-label": `Move ${label(id)} up`, onclick: () => move(i, -1) }, "Up"), " ",
      el("button", { type: "button", class: "link", disabled: i === own.length - 1, "aria-label": `Move ${label(id)} down`, onclick: () => move(i, 1) }, "Down"), " ",
      el("button", { type: "button", class: "link", "aria-label": `Remove ${label(id)} from the dock`, onclick: () => { t.dockApps = own.filter((x) => x !== id); render(); } }, "Remove")))),
    el("div", { class: "row" }, known.filter((x) => !own.includes(x.id)).map((x) =>
      el("button", { type: "button", "aria-label": `Add ${x.label} to the dock`, onclick: () => { t.dockApps = [...own, x.id]; render(); } }, `+ ${x.label}`))),
    el("div", { class: "browse" }, field("Another program (its .desktop file name)", text("", (v) => { other = v.trim(); }, { placeholder: "ardour.desktop" })),
      el("button", { type: "button", onclick: () => { if (other && !own.includes(other)) t.dockApps = [...own, other]; render(); } }, "Add")));
}
// The finished system's name, language and restart after a crash (D-049).
function systemFields(p) {
  const y = p.system;
  if (!y) return null;
  return section("Name, language and start",
    check("Show this system's own name in Settings and the boot menu", y.branding, (v) => { y.branding = v; render(); }),
    el("p", { class: "muted small hint-under" }, `Shown as "${p.name} ${p.version}". Updates keep working, because Ubuntu's own identity stays underneath.`),
    y.branding ? browseField("Logo for Settings (SVG or PNG, optional)", y.logo, (v) => { y.logo = v; }, () => call("PickFile", "Logo", "*.svg;*.png")) : null,
    y.branding ? field("Web page (optional)", text(y.homeUrl, (v) => { y.homeUrl = v.trim(); }, { placeholder: "https://" })) : null,
    el("div", { class: "grid" },
      field("Language", choice(y.language || "", picks("Ubuntu's own (English)", themeChoices.languages.map((l) => ({ value: l.code, label: l.name }))), (v) => { y.language = v; render(); })),
      field("Keyboard", text(y.keyboard, (v) => { y.keyboard = v.trim(); }, { placeholder: "de or us:intl" })),
      field("Time zone", text(y.timezone, (v) => { y.timezone = v.trim(); }, { placeholder: "Europe/Berlin" }))),
    el("p", { class: "muted small" }, "The live system starts with these. The installer still asks, and its answers win on the installed system."),
    check("Restart by itself 30 seconds after a system crash", y.crashRestart, (v) => { y.crashRestart = v; }));
}
let themeChoices = null;
function pageCustomize() {
  const p = state.project;
  if (!themeChoices) { call("ThemeOptions", p.source.release || "").then((c) => { themeChoices = c; render(); }); return el("p", {}, "Loading…"); }
  const t = p.theme, l = p.legacy, w = p.wine;
  const preview = el("div", { class: `preview ${t.color} accent-${t.accent}`, "aria-label": "Theme preview" },
    el("div", { class: "bar" }), el("div", { class: "win" }, el("div", { class: "btn" }, "Button")), el("div", { class: `dock ${t.dockPosition.toLowerCase()}` }));
  const set = (obj, k) => (v) => { obj[k] = v; render(); };
  return el("section", {},
    el("h2", {}, "6. Customize"),
    section("Theme",
      el("div", { class: "grid" },
        field("Colour", select(t.color, themeChoices.colors, set(t, "color"))),
        field("Accent", select(t.accent, themeChoices.accents, set(t, "accent"))),
        field("Opacity", select(t.opacity, themeChoices.opacities, set(t, "opacity"))),
        field("Scheme", select(t.scheme, themeChoices.schemes, set(t, "scheme"))),
        field("Files style", select(t.nautilusStyle, themeChoices.nautilusStyles, set(t, "nautilusStyle"))),
        field("Activities icon", select(t.activitiesIcon, themeChoices.activitiesIcons, set(t, "activitiesIcon"))),
        field("Dock position", select(t.dockPosition, themeChoices.dockPositions, set(t, "dockPosition"))),
        field("Dock icon size (16–64)", num(t.dockIconSize, set(t, "dockIconSize"), { min: 16, max: 64 }))),
      lookFields(t),
      check("Theme libadwaita apps", t.libadwaita, set(t, "libadwaita")),
      check("Dock intellihide", t.dockIntellihide, set(t, "dockIntellihide"), { disabled: t.dockMagnify }),
      t.dockMagnify ? el("p", { class: "muted small" }, "Dock magnification is on (page 7): Dash2Dock Lite replaces Ubuntu Dock, so the dock settings here do not apply.") : null,
      el("p", { class: "muted small" }, "Blur, the login screen and the other add-ons are on the next page, Theme addon."),
      preview),
    themeChoices.fonts ? [fontFields(t), terminalFields(t), dockFields(t), systemFields(p)] : null,
    section("Legacy hardware",
      check("zram swap", l.zram, set(l, "zram")),
      field("zram only below host RAM (MiB)", num(l.zramHostMemoryLimitMiB, set(l, "zramHostMemoryLimitMiB"))),
      field("squashfs compression", select(l.compression, ["zstd", "xz", "lz4", "gzip"], set(l, "compression"))),
      check("Lean build", l.lean, set(l, "lean"))),
    wineSection(w),
    section("Removals, files and shell steps (shown at the gate)",
      field("Snaps to remove (space separated)", text((p.removeSnaps || []).join(" "), (v) => { p.removeSnaps = v.split(/\s+/).filter(Boolean); })),
      field("Packages to remove (space separated)", text((p.removePackages || []).join(" "), (v) => { p.removePackages = v.split(/\s+/).filter(Boolean); })),
      el("p", { class: "muted small" }, "Shell steps run as root in the image; every step is shown on page 9 before anything is written.")),
    nav());
}

// ---------- page 7: Theme addon ----------
// Every add-on from docs/whitesur-addons-report.md. ThemeAddons says which ones this ISO's
// release and GNOME Shell can take; the rest are shown greyed out with the reason.
// Settings under a chosen add-on (D-048).
function addonFields(key, t) {
  if (key === "grubTheme") return el("div", { class: "hint-under" }, browseField("Your own boot menu picture (JPG or PNG, optional)", t.grubBackground, (v) => { t.grubBackground = v; },
    () => call("PickFile", "Boot menu picture", "*.jpg;*.jpeg;*.png")));
  if (key !== "glassEffect") return null;
  const own = t.glassOptics != null || !!t.glassBlur;
  const steps = [["", "Usual"], ["subtle", "Subtle"], ["standard", "Standard"], ["strong", "Strong"], ["own", "My own values"]].map(([value, label]) => ({ value, label }));
  const pick = (v) => {
    if (v === "own") { t.glassOptics = 160; t.glassBlur = 3; t.glassStrength = ""; } else { t.glassOptics = null; t.glassBlur = 0; t.glassStrength = v; }
    render();
  };
  return el("div", { class: "hint-under grid" },
    field("Glass strength", choice(own ? "own" : t.glassStrength || "", steps, pick)),
    own ? field("Bending in % (0 to 300)", num(t.glassOptics ?? 100, (v) => { t.glassOptics = v; }, { min: 0, max: 300 })) : null,
    own ? field("Blur (1 to 15)", num(t.glassBlur || 1, (v) => { t.glassBlur = v; }, { min: 1, max: 15 })) : null);
}
let addonList = null, addonListFor = "";
function pageThemeAddon() {
  const p = state.project, t = p.theme;
  const key = `${p.source.release}/${p.source.shellMajor}`;
  if (!addonList || addonListFor !== key) {
    addonListFor = key;
    call("ThemeAddons", p.source.release || "", p.source.shellMajor || "").then((l) => { addonList = l; render(); });
    return el("section", {}, el("h2", {}, "7. Theme addon"), el("p", {}, "Loading…"));
  }
  const offered = addonList.filter((a) => a.group !== "Not offered");
  const avail = offered.filter((a) => a.available);
  // Inter is a font choice too (page 6): "Turn all on" keeps another font that was picked there.
  const setAll = (v) => { for (const a of avail) t[a.key] = v && !(a.key === "interFont" && t.font); render(); };
  const groups = [...new Set(addonList.map((a) => a.group))];
  const row = (a) => {
    const off = a.group === "Not offered";
    return el("div", { class: `addon${a.available ? "" : " unavailable"}`, "data-testid": `addon-${a.key}` },
      check(a.title, a.available && !off && !!t[a.key], (v) => { t[a.key] = v; if (v && a.key === "interFont") t.font = ""; render(); }, { disabled: !a.available || off }),
      a.description ? el("p", { class: "muted small hint-under" }, a.description) : null,
      a.available && !off && t[a.key] ? addonFields(a.key, t) : null,
      a.reason ? el("p", { class: "small hint-under reason" }, off ? `Not offered: ${a.reason}.` : `Not available for this ISO: ${a.reason}.`) : null);
  };
  const on = avail.filter((a) => t[a.key]).length;
  return el("section", {},
    el("h2", {}, "7. Theme addon"),
    el("p", { class: "muted" }, `Choose the WhiteSur add-ons to install. ${on} of ${avail.length} available add-ons are on. Every add-on is pinned to an exact release and listed on page 9 before anything is built.`),
    el("div", { class: "row" },
      el("button", { type: "button", onclick: () => setAll(true), "data-testid": "addons-all" }, "Turn all on"),
      el("button", { type: "button", onclick: () => setAll(false), "data-testid": "addons-none" }, "Turn all off")),
    groups.map((g) => el("div", { class: "addon-group" }, el("h3", {}, g), addonList.filter((a) => a.group === g).map(row))),
    nav());
}

// ---------- page 8 ----------
function findingList(fs) {
  if (!fs.length) return el("p", {}, badge("pass", "ok"), " No findings.");
  return el("ul", { class: "findings" }, fs.map((f) => el("li", { class: f.severity },
    badge(f.severity === "error" ? "fail" : f.severity === "warning" ? "warn" : "info", f.severity), ` ${f.id}: ${f.message}`,
    el("ul", {}, (f.fixes || []).map((x) => el("li", { class: "muted" }, x))),
    f.fixAction ? el("button", { type: "button", onclick: async () => { state.project = await call("ApplyFix", state.dir, f.fixAction); state.findings = await call("Check", state.dir); render(); } }, "Apply fix") : null)));
}
// ---------- page 8 ----------
// Kernel adjustments: the audio profile's kernel, CPU, device and PipeWire settings, tuned and
// checked on Ubuntu 24.04 (docs/audio-tuning.md has the source of every item).
function kernelCmdline(a, dyn) {
  if (!a.enabled) return [];
  const k = [];
  if (a.threadirqs) k.push("threadirqs");
  if (a.preemptFull && dyn) { k.push("preempt=full"); if (a.rcuNocbs) k.push("rcu_nocbs=all"); }
  if (a.usbAutosuspendOff) k.push("usbcore.autosuspend=-1");
  if (a.cstateLimit) k.push("processor.max_cstate=1", "intel_idle.max_cstate=1");
  if (a.smtOff) k.push("nosmt");
  if (a.tickless) k.push("nohz_full=all");
  if (a.idlePoll) k.push("idle=poll");
  if (a.powerParams) k.push("pcie_aspm.policy=performance", "workqueue.power_efficient=0", "nmi_watchdog=0", "skew_tick=1");
  if (a.mitigationsOff) k.push("mitigations=off");
  return k;
}

function pageKernel() {
  const p = state.project, a = p.audio, dyn = !!p.source.preemptDynamic;
  const set = (k) => (v) => { a[k] = v; render(); };
  const off = { disabled: !a.enabled };
  const params = kernelCmdline(a, dyn);
  const warnings = state.findings.filter((f) => ["CMP-CSTATE", "CMP-SMT", "CMP-MITIGATIONS", "CMP-AUDIO-OPTION", "CMP-PREEMPT", "CMP-IDLEPOLL", "CMP-SMALL-QUANTUM"].includes(f.id));
  return el("section", {},
    el("h2", {}, "8. Kernel adjustments"),
    el("p", { class: "muted" }, "Audio stability and low latency for the finished system, set for Ubuntu 24.04. Every item is shown again on page 10 before anything is written."),
    a.enabled ? null : el("p", { class: "warn" }, "The audio workstation profile is off on page 5, so none of these settings are applied."),
    el("div", { class: "field" }, el("span", { class: "muted small" }, "Kernel command line additions"),
      el("pre", { class: "cmdline", "aria-label": "Kernel command line additions" }, params.length ? params.join(" ") : "(none)")),
    section("DAW mode and latency tools",
      el("div", { class: "check-block" }, check("DAW mode (tune the computer while a music program runs)", a.dawMode, set("dawMode"), off),
        el("p", { class: "muted small hint-under" }, "Keeps the CPU at full speed and awake, gives the sound card's interrupts first place, and undoes all of it when the music program closes.")),
      a.dawMode ? el("div", { class: "hint-under" },
        check("Always on, without a music program", a.dawModeAlways, set("dawModeAlways"), off),
        field("More programs that switch it on (separated by commas)", text((a.dawModePrograms || []).join(", "), (v) => { a.dawModePrograms = v.split(",").map((x) => x.trim()).filter(Boolean); }, { ...off, placeholder: "myprogram" }))) : null,
      el("div", { class: "check-block" }, check("Latency Checker (which driver or program interrupts the sound)", a.latencyChecker, set("latencyChecker"), off),
        el("p", { class: "muted small hint-under" }, "Measures for some seconds and says in plain words whether this computer is ready for music, and what is in the way.")),
      check("Latency status icon in the top bar", a.latencyTray, set("latencyTray"), { disabled: !a.enabled || !a.latencyChecker && !a.dawMode })),
    section("Kernel boot parameters",
      check("threadirqs (interrupt handlers run as threads that rtirq can prioritise)", a.threadirqs, set("threadirqs"), off),
      check(dyn ? "preempt=full (fully preemptible kernel)" : "preempt=full (kernel lacks PREEMPT_DYNAMIC)", a.preemptFull, set("preemptFull"), { disabled: !a.enabled || !dyn }),
      check("rcu_nocbs=all (with preempt=full: Ubuntu's own lowlatency configuration)", a.rcuNocbs, set("rcuNocbs"), { disabled: !a.enabled || !dyn || !a.preemptFull }),
      check("usbcore.autosuspend=-1 (no USB audio interface dropouts)", a.usbAutosuspendOff, set("usbAutosuspendOff"), off),
      check("Limit CPU C-states (lower latency, more power and heat)", a.cstateLimit, set("cstateLimit"), off),
      a.cstateLimit ? el("p", { class: "warn" }, "Adds processor.max_cstate=1 intel_idle.max_cstate=1: the CPU never sleeps deeply. Best on desktops; on laptops it shortens battery life. The CPU DMA latency access below does this only while a DAW runs.") : null,
      check("nosmt (hyper-threading off: steadier DSP load, fewer CPU threads)", a.smtOff, set("smtOff"), off),
      check("nohz_full=all (no timer ticks on busy CPU cores)", a.tickless, set("tickless"), off),
      check("No small power-saving pauses (PCI Express, background work, watchdog)", a.powerParams, set("powerParams"), off),
      check("idle=poll (the CPU never rests: hot, loud, high power use)", a.idlePoll, set("idlePoll"), off),
      a.idlePoll ? el("p", { class: "warn" }, "Warning: every core runs at full power all the time. DAW mode gives nearly the same only while you make music.") : null,
      check("mitigations=off (less secure: only for machines that run no untrusted code)", a.mitigationsOff, set("mitigationsOff"), off),
      a.mitigationsOff ? el("p", { class: "warn" }, "Warning: this turns off CPU vulnerability mitigations for every program on the machine.") : null),
    section("CPU, interrupts and devices",
      check("Performance CPU governor", a.performanceGovernor, set("performanceGovernor"), off),
      check("rtirq (sound and USB interrupts get real-time priority)", a.rtirq, set("rtirq"), { disabled: !a.enabled || !a.threadirqs }),
      check("CPU DMA latency for the audio group (Ardour and Reaper keep the CPU awake while they run)", a.cpuDmaLatency, set("cpuDmaLatency"), off),
      check("HD-audio power saving off (no clicks when the sound chip powers down)", a.hdaPowerSaveOff, set("hdaPowerSaveOff"), off)),
    section("PipeWire",
      field("PipeWire quantum", select(String(a.quantum), ["32", "64", "128", "256", "512", "1024", "2048"], (v) => { a.quantum = Number(v); render(); })),
      field("Sample rate", select(String(a.rate), ["44100", "48000", "88200", "96000", "176400", "192000"], (v) => { a.rate = Number(v); render(); })),
      check("Follow the sample rate of the program that plays", a.rateSwitch, set("rateSwitch"), off),
      el("p", { class: "muted small" }, `A sound block of ${a.quantum} samples takes ${((1000 * a.quantum) / a.rate).toFixed(1)} ms.`)),
    warnings.length ? findingList(warnings) : null,
    el("p", { class: "muted small" }, "Always applied with the profile: real-time limits for the audio group (rtprio 95, memlock unlimited, nice -19), swappiness, rtcqs and a cyclictest latency test in the app menu."),
    nav());
}

function pageReview() {
  const blocked = state.findings.some((f) => f.severity === "error");
  return el("section", {},
    el("h2", {}, "9. Review and compatibility check"),
    findingList(state.findings),
    el("button", { type: "button", onclick: async () => { const s = await call("Simulate", state.dir); state.findings = state.findings.concat(s); render(); } }, "Simulate with apt (takes a few minutes)"),
    progressList(),
    nav(!blocked, blocked ? "Fix the errors first" : "Next"));
}

// ---------- page 10 ----------
function pageGate() {
  const g = state.gate;
  if (!g) return el("section", {}, el("h2", {}, "10. Confirm recipe"), el("p", {}, "Could not generate the recipe."), nav(false));
  if (g.problems?.length) return el("section", {}, el("h2", {}, "10. Confirm recipe"), el("ul", { class: "findings" }, g.problems.map((x) => el("li", { class: "error" }, x))), nav(false));
  const write = async () => {
    const path = await call("ConfirmRecipe", state.dir, g.token, state.ticked);
    state.gate.written = true;
    alertInline(`Wrote ${path}`);
  };
  return el("section", {},
    el("h2", {}, "10. Confirm recipe"),
    g.written ? el("p", { class: "notice" }, "build-recipe.yml is written and matches this recipe.") : null,
    el("h3", {}, "build-recipe.yml"), el("pre", { class: "recipe", tabindex: "0", "aria-label": "Recipe" }, g.recipe),
    el("h3", {}, `Generated files (${g.overlay.length})`),
    g.overlay.map((f) => el("details", {}, el("summary", {}, `${f.path} (${f.mode}, ${f.layer}, ${f.feature})`), el("pre", {}, f.content))),
    el("h3", {}, "Fetched sources and pins"),
    el("ul", {}, g.pins.map((p) => el("li", { class: "mono small" }, `${p.id}: ${p.url} ${p.tag || ""} ${p.commit || p.sha256 || ""}`))),
    el("h3", {}, "Dry run: steps"),
    el("ol", {}, g.steps.map((s) => el("li", {}, `${s.id} (${s.stage}): ${s.does}`))),
    findingList(g.findings),
    check("I have checked this recipe", state.ticked, (v) => { state.ticked = v; render(); }, { disabled: g.blocked }),
    el("button", { type: "button", class: "primary", disabled: !state.ticked || g.blocked, onclick: write }, "Write build-recipe.yml"),
    nav(g.written));
}

// ---------- page 10 ----------
function progressList() {
  const names = Object.keys(state.stages);
  if (!names.length) return null;
  return el("div", {},
    el("ol", { class: "stages" }, names.map((n) => el("li", {}, badge(state.stages[n].status), ` ${n}: ${state.stages[n].message}`))),
    el("pre", { class: "log", "aria-live": "polite" }, state.log.slice(-200).join("\n")));
}
// Counts finished stages, not time: the boot tests at the end take far longer than most stages.
function progressBar() {
  const p = state.progress;
  if (!p && !state.building && !state.outcome) return null;
  const total = p?.total || 1, done = state.outcome === "ok" ? total : p?.done || 0;
  const pct = Math.round((100 * done) / total);
  const all = !!p && done === p.total;
  const text = state.outcome === "ok" ? "Build finished: 100%"
    : state.outcome === "failed" ? (!p ? "Stopped before the first stage"
      : all ? "All stages done, but the check of the ISO reported a problem" : `Stopped at stage ${p.step} of ${p.total} (${p.stage}): ${pct}% done`)
    : !p ? "Preparing the build…"
    : all ? "All stages done: copying and checking the ISO…" : `Stage ${p.step} of ${p.total}: ${p.stage} (${pct}% done)`;
  return el("div", { class: state.outcome === "failed" ? "progress failed" : "progress" },
    el("progress", { max: total, value: done, "aria-label": "Build progress" }),
    el("span", { class: "small" }, text));
}
let resume = true, bootTest = true;
function pageBuild() {
  return el("section", {},
    el("h2", {}, "11. Build"),
    check("Resume (skip stages that finished with the same inputs)", resume, (v) => { resume = v; }),
    check("Boot test in QEMU (SeaBIOS and OVMF)", bootTest, (v) => { bootTest = v; }),
    el("div", { class: "row" },
      el("button", { type: "button", class: "primary", disabled: state.building, onclick: startBuild }, state.building ? "Building…" : "Build"),
      el("button", { type: "button", disabled: !state.building, onclick: () => call("CancelBuild") }, "Cancel")),
    progressList(),
    progressBar(),
    nav(!state.building && !!state.result, "See result"));
}
async function startBuild() {
  state.stages = {}; state.log = []; state.building = true; state.result = null;
  state.progress = null; state.outcome = "";
  render();
  try { await call("StartBuild", state.dir, resume, bootTest); } catch { state.building = false; render(); }
}

// ---------- page 11 ----------
function pageResult() {
  const r = state.result;
  if (!r) return el("section", {}, el("h2", {}, "12. Result"), el("p", {}, "No build yet."), nav());
  if (!r.iso) return el("section", {}, el("h2", {}, "12. Result"),
    el("p", {}, "No ISO: the last build did not finish, so nothing was written. Go back to Build and start it again; finished stages are kept."), nav());
  const checks = r.report?.checks || [];
  return el("section", {},
    el("h2", {}, "12. Result"),
    el("dl", { class: "facts" },
      el("dt", {}, "ISO"), el("dd", {}, r.iso),
      r.winPath ? el("dt", {}, "In Windows") : null, r.winPath ? el("dd", {}, r.winPath) : null,
      el("dt", {}, "SHA-256"), el("dd", { class: "mono" }, r.sha256 || "not available")),
    api()?.History ? el("p", { class: "muted small" }, "Beside the ISO: .software.csv lists every program with its version and licence, and .build.json says which settings and sources made it.") : null,
    api()?.Reveal ? el("p", {}, el("button", { type: "button", onclick: () => call("Reveal", r.iso) },
      state.env?.wsl2 && state.env.interop ? "Show in Windows Explorer" : "Show in folder")) : null,
    el("table", {}, el("thead", {}, el("tr", {}, el("th", {}, "Check"), el("th", {}, "Status"), el("th", {}, "Detail"))),
      el("tbody", {}, checks.map((c) => el("tr", {}, el("td", {}, c.id), el("td", {}, badge(c.status.replace(" ", "-"), c.status), c.status === "not run" && c.policy && c.policy !== "required" ? el("div", { class: "muted small" }, c.policy === "manual" ? "manual check" : "needs real hardware") : null), el("td", {}, c.detail))))),
    nav());
}

// ---------- events from Go ----------
function wireEvents() {
  const rt = events();
  if (!rt?.EventsOn) return;
  rt.EventsOn("progress", (ev) => {
    if (ev.status === "log") state.log.push(ev.message);
    else { state.stages[ev.stage] = { status: ev.status, message: ev.message }; state.log.push(`[${ev.status}] ${ev.stage}: ${ev.message}`); }
    if (ev.total) state.progress = { step: ev.step, total: ev.total, stage: ev.stage, done: ev.status === "skipped" ? ev.step : ev.step - 1 };
    else if (ev.status === "passed" && state.progress?.stage === ev.stage) state.progress.done = state.progress.step;
    if ([1, P.review, P.build].includes(state.page)) render();
  });
  rt.EventsOn("build-done", (d) => {
    state.building = false;
    state.outcome = d.error ? "failed" : "ok";
    state.result = null;
    state.error = d.error || "";
    api().LastResult(state.dir).then(withWindowsPath).then((r) => { state.result = r; render(); }).catch(() => render());
  });
}

async function boot() {
  wireEvents();
  // The app may be an older build without Environment(); everything below works without it.
  try { state.env = api()?.Environment ? await api().Environment() : null; } catch { state.env = null; }
  if (state.dir) {
    try { state.project = await api().OpenProject(state.dir); state.page = Math.max(1, state.project.page || 1); } catch { state.project = null; }
  }
  if ([P.options, P.kernel, P.review].includes(state.page)) state.findings = await api().Check(state.dir).catch(() => []);
  if (state.page === P.options || state.page === P.customize) await loadWineVersions();
  if (state.page === P.gate) state.gate = await api().Gate(state.dir).catch(() => null);
  if (state.page === P.result) state.result = await withWindowsPath(await api().LastResult(state.dir).catch(() => null));
  render();
}

window.addEventListener("DOMContentLoaded", boot);
