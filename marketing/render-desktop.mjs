// Renders the desktop illustrations in scenes/desktop.html to screenshots/desktop-<scene>.jpg
// (1440x900 at device scale 2). Needs Playwright with Chromium and the Inter font installed
// (Ubuntu: sudo apt install fonts-inter).
//
//   node marketing/render-desktop.mjs [--preview]     (--preview: device scale 1, for a quick look)
import { fileURLToPath, pathToFileURL } from "node:url";
import path from "node:path";
import { createRequire } from "node:module";
const require = createRequire(path.join(process.cwd(), "frontend", "test", "package.json"));
const { chromium } = require("playwright");

const here = path.dirname(fileURLToPath(import.meta.url));
const scale = process.argv.includes("--preview") ? 1 : 2;
const browser = await chromium.launch();
const page = await browser.newPage({ viewport: { width: 1440, height: 900 }, deviceScaleFactor: scale });
for (const scene of ["workspace", "search", "menu"]) {
  const url = pathToFileURL(path.join(here, "scenes", "desktop.html")).href + "?scene=" + scene;
  await page.goto(url);
  await page.evaluate(() => document.fonts.ready);
  const out = path.join(here, "screenshots", `desktop-${scene}.jpg`);
  await page.screenshot({ path: out, type: "jpeg", quality: 86 });
  console.log("wrote", path.relative(process.cwd(), out));
}
await browser.close();
