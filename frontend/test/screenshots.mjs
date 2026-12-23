// Captures one screenshot per wizard page against the fake engine, for the README and the
// marketing site. Uses the same page server as wizard-e2e.mjs.
//
//   node frontend/test/screenshots.mjs [out-dir]        (default: marketing/screenshots)
//
// Writes <nn>-<page>-light.png and <nn>-<page>-dark.png at 1180x800, device scale 2.
import { createServer } from "node:http";
import { readFile, mkdir } from "node:fs/promises";
import { fileURLToPath } from "node:url";
import path from "node:path";
import { createRequire } from "node:module";
const require = createRequire(import.meta.url);
const { chromium } = require("playwright");

const here = path.dirname(fileURLToPath(import.meta.url));
const appDir = path.join(here, "..", "app");
const outDir = path.resolve(process.argv[2] || path.join(here, "..", "..", "marketing", "screenshots"));
await mkdir(outDir, { recursive: true });

const types = { ".html": "text/html", ".js": "text/javascript", ".css": "text/css" };
const server = createServer(async (req, res) => {
  const url = new URL(req.url, "http://x");
  const file = url.pathname === "/" ? "/index.html" : url.pathname;
  try {
    let body = await readFile(path.join(appDir, path.normalize(file).replace(/^([/\\])+/, "")));
    if (file === "/index.html") body = Buffer.from(String(body).replace("<script type=\"module\"", "<script src=\"/fake-backend.js\"></script>\n  <script type=\"module\""));
    res.writeHead(200, { "content-type": types[path.extname(file)] || "text/plain" }).end(body);
  } catch {
    if (file === "/fake-backend.js") {
      // Same fake engine as the UI test, with a realistic ISO name and checksum for the result page.
      const fake = String(await readFile(path.join(here, "fake-backend.js")))
        .replace('"/projects/studio/output/x.iso"', '"/projects/studio/output/studio-desk-2026.12.13-amd64.iso"')
        .replace('host: "fake", workDir: "/work"', 'host: "WSL2, Ubuntu-24.04", workDir: "/var/lib/isobuilder/work"')
        .replace('title: "root", status: "pass", detail: "ok"', 'title: "Build environment", status: "pass", detail: "root, 41 GB free, 16 GB RAM, KVM, all tools present"')
        .replace('"cd".repeat(32)', '"9f2c4e81b7a05d36e1c8f4a29b6d07e35a1f8c92d4b6e07a3c5f91d28e4b7a60"');
      return res.writeHead(200, { "content-type": "text/javascript" }).end(fake);
    }
    res.writeHead(404).end();
  }
});
await new Promise((r) => server.listen(0, "127.0.0.1", r));
const base = `http://127.0.0.1:${server.address().port}/`;

const browser = await chromium.launch();

async function run(scheme) {
  const ctx = await browser.newContext({ viewport: { width: 1180, height: 800 }, deviceScaleFactor: 2, colorScheme: scheme });
  const page = await ctx.newPage();
  await page.goto(base);
  const shot = async (name) => {
    await page.mouse.move(0, 0);
    await page.waitForTimeout(150);
    const file = path.join(outDir, `${name}-${scheme}.png`);
    await page.screenshot({ path: file });
    console.log("wrote " + path.relative(process.cwd(), file));
  };
  const next = () => page.getByRole("button", { name: "Next" }).click();

  await page.getByRole("button", { name: "Check build environment" }).click();
  await page.getByText("work directory /var/lib/isobuilder/work").waitFor();
  await shot("00-start");

  await page.getByRole("button", { name: "Create a new project" }).click();
  await page.getByLabel("Stock ISO").fill("/isos/ubuntu-24.04.5-desktop-amd64.iso");
  await page.getByLabel("Project folder").fill("/projects/studio");
  await page.getByLabel("OS name").fill("Studio Desk");
  await page.getByLabel("OS id").fill("studio-desk");
  await shot("01-project-and-iso");

  await page.getByRole("button", { name: "Verify ISO and create project" }).click();
  await page.getByRole("heading", { name: "2. Sources" }).waitFor();
  await shot("02-sources");

  await next();
  await page.getByLabel("Search Ubuntu packages").fill("jack");
  await page.getByLabel("Search Ubuntu packages").press("Enter");
  await page.getByRole("button", { name: /qjackctl 1.0/ }).click();
  await page.getByLabel("Selected apps").getByText("qjackctl").waitFor();
  await shot("03-ubuntu-apps");

  await next();
  await page.getByLabel("Search GitHub").fill("drums");
  await page.getByRole("button", { name: "Search" }).click();
  await page.getByRole("button", { name: /example\/drums/ }).click();
  await page.getByLabel("Selected apps").getByText("example/drums @ c0ffee000000").waitFor();
  await shot("04-github-apps");

  await next();
  await shot("05-included-and-options");

  await next();
  await page.getByText("Theme", { exact: true }).click();
  await page.getByText("Fonts and pointer", { exact: true }).click();
  await page.getByText("Terminal", { exact: true }).click();
  await page.getByRole("combobox", { name: "Terminal colours" }).selectOption("DAW-OS Night");
  await page.evaluate(() => window.scrollTo(0, 0));
  await shot("06-customize");

  await next();
  await page.getByRole("heading", { name: "7. Theme addon" }).waitFor();
  await page.getByLabel("Boot menu theme").check();
  await page.getByLabel("Firefox theme").check();
  await page.evaluate(() => { for (const e of document.querySelectorAll("*")) if (e.scrollTop) e.scrollTop = 0; window.scrollTo(0, 0); });
  await shot("07-theme-addon");

  await next();
  await page.getByRole("heading", { name: "8. Kernel adjustments" }).waitFor();
  await page.getByText("DAW mode and latency tools", { exact: true }).click();
  await page.getByText("Kernel boot parameters", { exact: true }).click();
  await page.getByText("CPU, interrupts and devices", { exact: true }).click();
  await shot("08-kernel-adjustments");

  await next();
  await page.getByText("CMP-ESTIMATE").waitFor();
  await shot("09-review");

  await next();
  await page.getByLabel("Recipe").getByText("schema: isobuilder/recipe/v1").waitFor();
  await page.getByLabel("I have checked this recipe").check();
  await page.getByRole("button", { name: "Write build-recipe.yml" }).click();
  await page.getByText(/Wrote \/projects\/studio\/studio-desk\/build-recipe.yml/).waitFor();
  await shot("10-confirm-recipe");

  await next();
  await page.getByRole("button", { name: "Build", exact: true }).click();
  await page.getByText("[passed] verify: ok").waitFor();
  await shot("11-build");

  await page.getByRole("button", { name: "See result" }).click();
  await page.getByRole("cell", { name: "manual checklist (U14)" }).waitFor();
  await shot("12-result");

  await ctx.close();
}

await run("light");
await run("dark");
await browser.close();
server.close();
