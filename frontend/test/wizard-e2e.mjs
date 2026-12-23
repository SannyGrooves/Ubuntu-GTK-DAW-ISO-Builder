// UI test of the whole page flow against the fake engine (Phase 10). Runs on Linux and
// Windows CI: node frontend/test/wizard-e2e.mjs
import { createServer } from "node:http";
import { readFile } from "node:fs/promises";
import { fileURLToPath } from "node:url";
import path from "node:path";
import { createRequire } from "node:module";
const require = createRequire(import.meta.url);
const { chromium } = require("playwright");

const here = path.dirname(fileURLToPath(import.meta.url));
const appDir = path.join(here, "..", "app");
const types = { ".html": "text/html", ".js": "text/javascript", ".css": "text/css" };
const server = createServer(async (req, res) => {
  const url = new URL(req.url, "http://x");
  let file = url.pathname === "/" ? "/index.html" : url.pathname;
  try {
    let body = await readFile(path.join(appDir, path.normalize(file).replace(/^([/\\])+/, "")));
    if (file === "/index.html") body = Buffer.from(String(body).replace("<script type=\"module\"", "<script src=\"/fake-backend.js\"></script>\n  <script type=\"module\""));
    res.writeHead(200, { "content-type": types[path.extname(file)] || "text/plain" }).end(body);
  } catch {
    if (file === "/fake-backend.js") return res.writeHead(200, { "content-type": "text/javascript" }).end(await readFile(path.join(here, "fake-backend.js")));
    res.writeHead(404).end();
  }
});
await new Promise((r) => server.listen(0, "127.0.0.1", r));
const base = `http://127.0.0.1:${server.address().port}/`;

let failures = 0;
const step = async (name, fn) => {
  try { await fn(); console.log(`ok   ${name}`); } catch (e) {
    failures++;
    console.log(`FAIL ${name}: ${e.message.split("\n")[0]}`);
    console.log("  page text: " + (await page.locator("main").innerText()).replace(/\s+/g, " ").slice(0, 600));
  }
};
const expect = (c, m) => { if (!c) throw new Error(m); };

const browser = await chromium.launch();
const page = await browser.newPage({ viewport: { width: 1180, height: 800 } });
const errors = [];
page.on("pageerror", (e) => errors.push(e.message));
await page.goto(base);
const h2 = () => page.locator("main h2").first().textContent();

await step("start page and environment check", async () => {
  expect((await h2()) === "Start", "not on start");
  await page.getByRole("button", { name: "Check build environment" }).click();
  await page.getByText("fake, work directory /work").waitFor();
});
await step("page 1 rejects a bad id, then creates the project", async () => {
  await page.getByRole("button", { name: "Create a new project" }).click();
  await page.getByLabel("Stock ISO").fill("/isos/u.iso");
  await page.getByLabel("Project folder").fill("/projects/studio");
  await page.getByLabel("OS name").fill("Studio Desk");
  await page.getByLabel("OS id").fill("Bad ID");
  await page.getByRole("button", { name: "Verify ISO and create project" }).click();
  await page.getByRole("alert").getByText("os.id").waitFor();
  await page.getByLabel("OS id").fill("studio-desk");
  await page.getByRole("button", { name: "Verify ISO and create project" }).click();
  await page.getByRole("heading", { name: "2. Sources" }).waitFor();
});
await step("page 2 shows the three locked official lines", async () => {
  await page.getByText("noble-security main restricted universe multiverse").waitFor();
  expect(await page.getByText("stable official").count() === 3, "locked badges");
});
await step("page 3 search adds to Selected apps", async () => {
  await page.getByRole("button", { name: "Next" }).click();
  await page.getByLabel("Search Ubuntu packages").fill("jack");
  await page.getByLabel("Search Ubuntu packages").press("Enter");
  await page.getByRole("button", { name: /qjackctl 1.0/ }).click();
  await page.getByLabel("Selected apps").getByText("qjackctl").waitFor();
});
await step("page 4 GitHub pick is pinned and shares the box", async () => {
  await page.getByRole("button", { name: "Next" }).click();
  await page.getByLabel("Search GitHub").fill("drums");
  await page.getByRole("button", { name: "Search" }).click();
  await page.getByRole("button", { name: /example\/drums/ }).click();
  await page.getByLabel("Selected apps").getByText("example/drums @ c0ffee000000").waitFor();
  await page.getByLabel("Selected apps").getByText("qjackctl").waitFor();
});
await step("page 5 locked items are checked and disabled", async () => {
  await page.getByRole("button", { name: "Next" }).click();
  const theme = page.getByLabel(/Theme stack/);
  expect(await theme.isChecked() && await theme.isDisabled(), "theme not locked");
  expect(!(await page.getByLabel(/Penguins' Eggs/).isChecked()), "eggs on by default");
  const upd = page.getByLabel("Disable automatic Ubuntu updates");
  expect(await upd.isChecked() && !(await upd.isDisabled()), "updates toggle not on and changeable");
  await page.getByText("recommended for WhiteSur & Audio Workstations").waitFor();
  await upd.uncheck();
  expect(!(await upd.isChecked()), "updates toggle did not switch off");
  await upd.check();
  await page.getByLabel(/iLok License Manager/).check();
  await page.getByRole("note").getByText(/Wine 9\.0~repack-4build3/).waitFor();
  await page.getByLabel(/iLok License Manager/).uncheck();
});
await step("page 5 Win32 subsystem is on, explains the kernel part and applies its fix", async () => {
  const win32 = page.getByTestId("win32-subsystem");
  expect(await win32.isChecked() && !(await win32.isDisabled()), "Win32 subsystem not on and changeable");
  await win32.uncheck();
  await page.getByTestId("win32-note").waitFor({ state: "detached" });
  await win32.check();
  await page.getByTestId("win32-note").getByText(/WineHQ builds Wine for Ubuntu 24\.04 without support/).waitFor();
  expect(await page.getByTestId("win32-fix").count() === 0, "24.04 offers a Wine switch that would not help");
  expect(await page.getByLabel("yabridge", { exact: true }).isChecked(), "yabridge is no longer on");
});
await step("page 6 offers the Wine versions as a dropdown and has no audio section", async () => {
  await page.getByRole("button", { name: "Next" }).click();
  await page.getByRole("heading", { name: "6. Customize" }).waitFor();
  expect(await page.getByText("Audio", { exact: true }).count() === 0, "audio options still on page 6");
  const version = page.getByLabel("Version", { exact: true });
  expect(await version.evaluate((e) => e.tagName) === "SELECT", "the Wine version is not a dropdown");
  expect(await version.locator("option").count() > 1, "no Wine versions listed");
});
await step("page 6 Background select and Change icon pack show their path fields", async () => {
  const background = page.getByLabel("Background select");
  const pack = page.getByLabel("Change icon pack");
  if (!(await background.isVisible())) await page.getByText("Theme", { exact: true }).click(); // the Theme section
  const folder = page.getByLabel("Your copy of the icon pack (folder)", { exact: true });
  expect(await folder.isVisible(), "no folder field for the default icon pack");
  await pack.selectOption("yaru");
  expect(await folder.count() === 0, "folder field stays for Yaru");
  await pack.selectOption("macos27");
  await background.selectOption("custom");
  await page.getByLabel("Your picture (JPG or PNG)", { exact: true }).fill("C:\\Pictures\\a.jpg");
  await page.getByLabel("Your picture (JPG or PNG)", { exact: true }).press("Tab");
  await page.waitForFunction(() => document.querySelector('input[value="/mnt/c/Pictures/a.jpg"]'));
  await background.selectOption("builder");
});
await step("page 7 Theme addon lists every add-on; unavailable ones are greyed with a reason", async () => {
  await page.getByRole("button", { name: "Next" }).click();
  await page.getByRole("heading", { name: "7. Theme addon" }).waitFor();
  for (const g of ["On the desktop", "Around the desktop", "Not offered"]) await page.getByRole("heading", { name: g }).waitFor();
  const lamp = page.getByLabel("Magic lamp minimise");
  expect(await lamp.isChecked() && !(await lamp.isDisabled()), "magic lamp not on and changeable");
  const gm = page.getByLabel("Global menu bar");
  expect(await gm.isDisabled() && !(await gm.isChecked()), "global menu should be unavailable on Shell 46");
  await page.getByTestId("addon-globalMenu").getByText(/Not available for this ISO: needs GNOME Shell 48/).waitFor();
  expect(await page.getByLabel("WhiteSur wallpapers").isDisabled(), "vendor wallpapers must not be offered");
  await page.getByTestId("addon-vendorWallpapers").getByText(/Not offered: copies of another vendor's wallpapers/).waitFor();
  const glass = page.getByLabel("Glass effect");
  expect(!(await glass.isChecked()) && !(await glass.isDisabled()), "glass effect must be offered and off by default");
  const grub = page.getByLabel("Boot menu theme");
  expect(!(await grub.isChecked()), "boot menu theme on by default");
  await grub.check();
  await page.getByTestId("addons-all").click();
  expect(await page.getByLabel("Firefox theme").isChecked() && await page.getByLabel("Dock magnification").isChecked(), "turn all on");
  expect(!(await gm.isChecked()), "turn all on must skip unavailable add-ons");
  await page.getByTestId("addons-none").click();
  expect(!(await grub.isChecked()) && !(await lamp.isChecked()), "turn all off");
  await page.getByTestId("addons-all").click();
  await page.getByLabel("Dock magnification").uncheck();
  await page.getByLabel("Firefox theme").uncheck();
  await page.getByLabel("Flatpak apps").uncheck();
  await page.getByLabel("Login screen theme").uncheck();
});
await step("page 7 choices are saved with the project", async () => {
  await page.getByRole("button", { name: "Next" }).click();
  await page.getByRole("heading", { name: "8. Kernel adjustments" }).waitFor();
  const t = await page.evaluate(() => JSON.parse(localStorage.getItem("fake.project")).theme);
  expect(t.glassEffect === true && t.grubTheme === true && t.magicLamp === true && t.wallpaper === true, "chosen add-ons not saved");
  expect(t.dockMagnify === false && t.firefoxTheme === false && t.globalMenu === false, "cleared add-ons saved as on");
  await page.getByRole("button", { name: "Back" }).click();
  await page.getByRole("heading", { name: "7. Theme addon" }).waitFor();
  expect(await page.getByLabel("Boot menu theme").isChecked(), "boot menu theme lost after Back");
});
await step("page 8 Kernel adjustments shows the kernel line and warns on mitigations=off", async () => {
  await page.getByRole("button", { name: "Next" }).click();
  await page.getByRole("heading", { name: "8. Kernel adjustments" }).waitFor();
  const line = page.getByLabel("Kernel command line additions");
  expect((await line.textContent()) === "threadirqs preempt=full rcu_nocbs=all usbcore.autosuspend=-1", "default kernel line: " + (await line.textContent()));
  await page.getByText("Kernel boot parameters", { exact: true }).click();
  await page.getByLabel(/Limit CPU C-states/).check();
  await page.getByText(/the CPU never sleeps deeply/).waitFor();
  expect((await line.textContent()).endsWith("processor.max_cstate=1 intel_idle.max_cstate=1"), "C-state params missing");
  await page.getByLabel(/Limit CPU C-states/).uncheck();
  await page.getByLabel(/rcu_nocbs=all/).uncheck();
  expect(!(await line.textContent()).includes("rcu_nocbs"), "rcu_nocbs still on the line");
  await page.getByLabel(/rcu_nocbs=all/).check();
  await page.getByLabel(/mitigations=off/).check();
  await page.getByText(/turns off CPU vulnerability mitigations/).waitFor();
  await page.getByText("CPU, interrupts and devices", { exact: true }).click();
  expect(await page.getByLabel(/CPU DMA latency/).isChecked() && await page.getByLabel(/HD-audio power saving off/).isChecked(), "device defaults off");
});
await step("page 9 blocks Next on an error and the one-click fix clears it", async () => {
  await page.getByRole("button", { name: "Next" }).click();
  await page.getByText("CMP-MITIGATIONS").waitFor();
  expect(await page.getByRole("button", { name: "Fix the errors first" }).isDisabled(), "next not blocked");
  await page.getByRole("button", { name: "Apply fix" }).click();
  await page.getByText("CMP-ESTIMATE").waitFor();
});
await step("resume after closing the app restores page 9", async () => {
  await page.reload();
  await page.getByRole("heading", { name: "9. Review and compatibility check" }).waitFor();
});
await step("page 10 gate: write needs the tick, then writes", async () => {
  await page.getByRole("button", { name: "Next" }).click();
  await page.getByLabel("Recipe").getByText("schema: isobuilder/recipe/v1").waitFor();
  await page.getByText("/etc/security/limits.d/95-x-audio.conf").waitFor();
  expect(await page.getByRole("button", { name: "Write build-recipe.yml" }).isDisabled(), "write enabled without tick");
  await page.getByLabel("I have checked this recipe").check();
  await page.getByRole("button", { name: "Write build-recipe.yml" }).click();
  await page.getByText(/Wrote \/projects\/studio\/studio-desk\/build-recipe.yml/).waitFor();
});
await step("page 11 build streams stages; cancel works", async () => {
  await page.getByRole("button", { name: "Next" }).click();
  await page.getByRole("button", { name: "Build", exact: true }).click();
  await page.getByRole("button", { name: "Cancel" }).click();
  await page.getByRole("alert").getByText("build cancelled").waitFor();
  await page.getByText(/^Stopped /).waitFor();
  await page.getByRole("button", { name: "Build", exact: true }).click();
  await page.getByText("[passed] verify: ok").waitFor();
  await page.getByRole("progressbar", { name: "Build progress" }).waitFor();
  await page.getByText("Build finished: 100%").waitFor();
  await page.getByRole("button", { name: "See result" }).waitFor({ state: "visible" });
});
await step("page 12 shows checks, not-run with its reason", async () => {
  await page.getByRole("button", { name: "See result" }).click();
  await page.getByRole("cell", { name: "manual checklist (U14)" }).waitFor();
  expect(await page.getByText("cd".repeat(32)).count() === 1, "sha");
});
await step("keyboard: steps are reachable with Tab", async () => {
  await page.keyboard.press("Tab");
  const tag = await page.evaluate(() => document.activeElement?.tagName);
  expect(tag === "BUTTON" || tag === "INPUT", "focus " + tag);
});
await step("diagnostics bundle button", async () => {
  await page.getByRole("button", { name: "Copy diagnostics bundle" }).click();
  await page.getByText(/diagnostics-test.zip/).waitFor();
});
if (process.env.SCREENSHOT) await page.screenshot({ path: process.env.SCREENSHOT });
await step("no page errors", async () => expect(errors.length === 0, errors.join("; ")));
await browser.close();
server.close();
console.log(failures ? `${failures} step(s) failed` : "all steps passed");
process.exit(failures ? 1 : 0);
