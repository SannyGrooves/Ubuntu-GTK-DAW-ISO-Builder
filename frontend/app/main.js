// Phase 1 shell: the step list and the environment check. The wizard pages arrive in Phase 7.
const api = () => window.go?.main?.App;

const steps = [
  { id: "environment", title: "Build environment", render: renderEnvironment },
];

let current = 0;

function el(tag, attrs = {}, ...children) {
  const e = document.createElement(tag);
  for (const [k, v] of Object.entries(attrs)) {
    if (k === "class") e.className = v;
    else if (k.startsWith("on")) e.addEventListener(k.slice(2), v);
    else e.setAttribute(k, v);
  }
  for (const c of children.flat()) e.append(c instanceof Node ? c : document.createTextNode(String(c)));
  return e;
}

function renderSteps() {
  const nav = document.getElementById("steps");
  nav.replaceChildren(
    el("h1", {}, "ISO Builder"),
    el("ol", {}, steps.map((s, i) =>
      el("li", {}, el("button", {
        type: "button",
        "aria-current": i === current ? "step" : "false",
        onclick: () => { current = i; render(); },
      }, `${i + 1}. ${s.title}`)))),
  );
}

async function renderEnvironment(page) {
  const out = el("div", { "aria-live": "polite" });
  const run = el("button", { type: "button", class: "primary", onclick: () => check(out, run) }, "Check build environment");
  page.replaceChildren(
    el("h2", {}, "Build environment"),
    el("p", { class: "muted" }, "Checks the Linux build environment (a WSL2 distro on Windows, or this machine on Linux) before anything is generated."),
    run, out,
  );
}

async function check(out, button) {
  if (!api()) { out.replaceChildren(el("p", {}, "The app backend is not available.")); return; }
  button.disabled = true;
  out.replaceChildren(el("p", { class: "muted" }, "Checking…"));
  try {
    const res = await api().Preflight();
    if (res.guidance) {
      out.replaceChildren(el("pre", { class: "guidance" }, res.guidance));
      return;
    }
    const rep = res.report;
    out.replaceChildren(
      el("p", {}, `Host: ${rep.host}. Work directory: ${rep.workDir || "not available"}.`),
      el("table", { class: "checks" },
        el("thead", {}, el("tr", {}, el("th", {}, "Status"), el("th", {}, "Check"), el("th", {}, "Details"))),
        el("tbody", {}, rep.results.map(r => el("tr", {},
          el("td", {}, el("span", { class: `badge ${r.status}` }, r.status)),
          el("td", {}, r.title),
          el("td", {}, r.detail, r.fix && r.status !== "pass" ? el("div", { class: "fix" }, r.fix) : ""),
        )))),
    );
  } catch (e) {
    out.replaceChildren(el("p", {}, `The check could not run: ${e}`));
  } finally {
    button.disabled = false;
  }
}

function render() {
  renderSteps();
  const page = document.getElementById("page");
  steps[current].render(page);
  page.focus();
}

render();
