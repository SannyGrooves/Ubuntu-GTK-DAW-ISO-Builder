// Renders the builder's own wallpaper (wallpaper.html, original artwork) into engine/vendor:
// wallpaper-light.jpg and wallpaper-dark.jpg at 3840x2160, and grub-background.jpg (dark, 1920x1080)
// for the boot menu. Needs Playwright with Chromium (frontend/test: npm install).
//
//   node scripts/vendor/render-wallpapers.mjs
import { fileURLToPath, pathToFileURL } from "node:url";
import path from "node:path";
import { createRequire } from "node:module";
const require = createRequire(path.join(process.cwd(), "frontend", "test", "package.json"));
const { chromium } = require("playwright");

const here = path.dirname(fileURLToPath(import.meta.url));
const out = path.join(here, "..", "..", "engine", "vendor");
const browser = await chromium.launch();
for (const [name, v, scale] of [["wallpaper-light", "light", 2], ["wallpaper-dark", "dark", 2], ["grub-background", "dark", 1]]) {
  const page = await browser.newPage({ viewport: { width: 1920, height: 1080 }, deviceScaleFactor: scale });
  await page.goto(pathToFileURL(path.join(here, "wallpaper.html")).href + "?v=" + v);
  const file = path.join(out, name + ".jpg");
  await page.screenshot({ path: file, type: "jpeg", quality: 88 });
  await page.close();
  console.log("wrote", path.relative(process.cwd(), file));
}
await browser.close();
