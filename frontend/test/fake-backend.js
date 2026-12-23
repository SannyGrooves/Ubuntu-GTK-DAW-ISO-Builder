// Fake engine for the UI tests: implements window.go.main.App and window.runtime in memory.
// The project is kept in localStorage so a reload behaves like restarting the app.
(() => {
  const store = {
    get project() { const s = localStorage.getItem("fake.project"); return s ? JSON.parse(s) : null; },
    set project(p) { localStorage.setItem("fake.project", JSON.stringify(p)); },
  };
  const listeners = {};
  const emit = (n, d) => (listeners[n] || []).forEach((f) => f(d));
  window.runtime = { EventsOn: (n, f) => { (listeners[n] ||= []).push(f); } };
  const calls = (window.__calls = []);
  const newProject = (o) => ({
    schema: 1, name: o.Name, id: o.ID, version: "2026.12.13", isoLabel: o.Label || `${o.Name} 24.04`, outputDir: o.Dir + "/output", workDir: "/work/" + o.ID,
    source: { iso: o.ISO, sha256: "ab".repeat(32), signatureOk: true, release: "24.04", suite: "noble", shellMajor: "46", preemptDynamic: true, volumeId: "Ubuntu 24.04.5 LTS amd64", installSourcesForm: "list" },
    customSources: [], ubuntuApps: [], githubApps: [],
    theme: { color: "dark", accent: "default", opacity: "normal", scheme: "standard", nautilusStyle: "stable", activitiesIcon: "simple", libadwaita: true, blur: true, loginScreen: false, dockPosition: "BOTTOM", dockIconSize: 48, dockIntellihide: true, interFont: true, filePreview: true, magicLamp: true, logoMenu: true, searchLauncher: true, roundedCorners: true, dockMagnify: false, globalMenu: false, glassEffect: false, wallpaper: true, firefoxTheme: false, grubTheme: false, flatpakTheme: false,
      background: "builder", iconPack: "macos27", iconFolder: "", iconZip: "", grubBackground: "", font: "", fontSize: 0, monoFont: "", monoSize: 0, cursor: "", cursorSize: 0, glassStrength: "", glassOptics: null, glassBlur: 0, terminalScheme: "", terminalColors: null, terminalOpacity: 0, dockApps: null },
    updates: { autoUpdatesOff: true },
    audio: { enabled: true, threadirqs: true, preemptFull: true, performanceGovernor: true, usbAutosuspendOff: true, rtirq: true, quantum: 128, rate: 48000, mitigationsOff: false, cstateLimit: false, smtOff: false, rcuNocbs: true, cpuDmaLatency: true, hdaPowerSaveOff: true, rtcqs: true,
      dawMode: true, dawModeAlways: false, dawModePrograms: null, latencyChecker: true, latencyTray: true, tickless: false, idlePoll: false, powerParams: false, rateSwitch: false },
    legacy: { zram: true, zramHostMemoryLimitMiB: 4096, compression: "zstd", blockSize: "128K", lean: false },
    wine: { enabled: true, branch: "staging", version: "9.21", source: "winehq", yabridge: true, ilok: false, windowsApps: true, win32Subsystem: true, wineasio: true },
    windows: { window: true, parts: null, installers: null, programs: null },
    system: { branding: true, homeUrl: "", logo: "", language: "", keyboard: "", timezone: "", crashRestart: true },
    penguinsEggs: false, removeSnaps: [], removePackages: [], extraFiles: [], shellSteps: [], page: 2,
  });
  const recipeFor = (p) => `schema: isobuilder/recipe/v1\nos:\n  id: ${p.id}\n  version: ${p.version}\naudio:\n  quantum: ${p.audio.quantum}\n  mitigations_off: ${p.audio.mitigationsOff}\n`;
  const token = (s) => { let h = 0; for (const c of s) h = (h * 31 + c.charCodeAt(0)) >>> 0; return "t" + h; };
  const findings = (p) => p.audio.mitigationsOff
    ? [{ id: "CMP-MITIGATIONS", check: 9, severity: "error", message: "mitigations=off needs explicit opt-in", fixes: ["Switch it off."], fixAction: "mitigations-on" }]
    : [...(p.wine.enabled && p.wine.win32Subsystem ? [{ id: "CMP-WIN32-NTSYNC", check: 7, severity: "info",
        message: "Win32 subsystem: WineHQ builds Wine for Ubuntu 24.04 without support for the kernel's NT synchronisation driver, so Wine does that work itself. Windows programs still run.",
        fixes: ["No change needed.", "Start a project from an Ubuntu 26.04 ISO to get the kernel part. yabridge is not offered there."] }] : []),
      { id: "CMP-ESTIMATE", check: 12, severity: "info", message: "about 7.1 GB", fixes: [] }];
  const api = {
    Info: async () => ({ name: "ISO Builder", version: "test", commit: "x" }),
    Preflight: async () => ({ report: { host: "fake", workDir: "/work", results: [{ id: "PF-ROOT", title: "root", status: "pass", detail: "ok" }] } }),
    PickFile: async () => "/isos/ubuntu-24.04.5-desktop-amd64.iso",
    PickFiles: async (title, pattern) => { calls.push(["PickFiles", pattern]); return pattern === "*.exe" ? ["/win/tool.exe"] : ["/win/Big_Synth-Setup.exe", "/win/Comp.msi"]; },
    WindowsParts: async () => [{ id: "vcrun2022", name: "Visual C++ 2015-2022", why: "Most plug-ins need it." }, { id: "corefonts", name: "Microsoft fonts", why: "Arial and others." }],
    AddWindows: async (o, files, program) => {
      const list = program ? "programs" : "installers";
      const add = files.map((f) => { const file = f.split("/").pop(); return { name: file.replace(/(-Setup)?\.\w+$/, "").replace(/_/g, " "), file, source: f, sha256: "ef".repeat(32), size: 25e6, kind: program ? "" : file.endsWith(".msi") ? "msi" : "other", switches: "", firstStart: false }; });
      return { ...o, [list]: [...(o[list] || []), ...add] };
    },
    History: async () => JSON.parse(localStorage.getItem("fake.history") || "[]"),
    RestoreHistory: async (dir, id) => { const p = store.project; p.audio.quantum = 512; store.project = p; calls.push(["RestoreHistory", id]); return p; },
    ExportSettings: async () => ({ file: "/home/me/studio-desk-settings.zip", leftOut: ["Big Synth"] }),
    ImportSettings: async (dir, f) => { const p = store.project; p.audio.quantum = 1024; p.shellSteps = [{ id: "x", run: "true" }]; store.project = p; calls.push(["ImportSettings", f]); return p; },
    PickFolder: async () => "/projects/studio",
    // WSL2 app (docs/linux-wsl2-app.md). Default: a plain Linux machine, so the wizard looks as before.
    // Set localStorage "fake.env" to a JSON EnvironmentInfo with wsl2:true to see the WSL2 banner and defaults.
    Environment: async () => JSON.parse(localStorage.getItem("fake.env") || "null") || { host: "fake", wsl2: false, gui: true, interop: false, projectsDir: "" },
    NormalizePath: async (p) => (/^[A-Za-z]:[\\/]/.test(p) ? "/mnt/" + p[0].toLowerCase() + "/" + p.slice(3).replace(/\\/g, "/") : p),
    WindowsPath: async (p) => (p.startsWith("/mnt/") ? p[5].toUpperCase() + ":\\" + p.slice(7).replace(/\//g, "\\") : p),
    Reveal: async (p) => { calls.push(["Reveal", p]); },
    CreateProject: async (o) => {
      if (!/^[a-z0-9][a-z0-9-]*$/.test(o.ID)) throw new Error("os.id must be lower-case letters, digits and '-'");
      emit("progress", { stage: "verify-source", status: "passed", message: "sha256 and signature ok" });
      const p = newProject(o); store.project = p; return p;
    },
    OpenProject: async (dir) => { const p = store.project; if (!p) throw new Error("no project in " + dir); return p; },
    SaveProject: async (dir, p) => {
      calls.push(["SaveProject", p.page]);
      if (p.theme.dockIconSize < 16 || p.theme.dockIconSize > 64) throw new Error("dock icon size must be 16–64");
      if (store.project && JSON.stringify({ ...store.project, page: 0 }) !== JSON.stringify({ ...p, page: 0 })) localStorage.removeItem("fake.written");
      store.project = p;
    },
    Sources: async (s) => [`deb http://archive.ubuntu.com/ubuntu/ ${s} main restricted universe multiverse`, `deb http://archive.ubuntu.com/ubuntu/ ${s}-updates main restricted universe multiverse`, `deb http://security.ubuntu.com/ubuntu/ ${s}-security main restricted universe multiverse`],
    SearchUbuntu: async (suite, q) => ({ results: ["ardour", "qjackctl", "jackd2"].filter((n) => n.includes(q)).map((n) => ({ origin: "stable official", name: n, version: "1.0", component: "universe", suite, installedSizeKB: 2048, summary: n + " summary" })), stale: [] }),
    SearchGitHub: async (q) => [{ fullName: "example/drums", description: "drum kit", stars: 12, licence: "MIT", sizeKB: 100, archived: false, defaultBranch: "main" }],
    PinGitHub: async () => "c0ffee".padEnd(40, "0"),
    ThemeOptions: async (release) => ({
      fonts: [["Inter", "Inter"], ["Lato", "Lato"]].map(([value, label]) => ({ value, label })), monoFonts: [{ value: "JetBrains Mono", label: "JetBrains Mono" }],
      cursors: [["WhiteSur-cursors", "WhiteSur"], ["Bibata-Modern-Ice", "Bibata, white"]].map(([value, label]) => ({ value, label })),
      glassStrengths: [{ id: "subtle", optics: 100, blur: 4 }, { id: "standard", optics: 160, blur: 3 }, { id: "strong", optics: 240, blur: 2 }],
      terminalSchemes: [
        { name: "DAW-OS Night", mode: "dark", colors: ["0b1120", "131c31", "1d2a45", "5b6b8c", "8c9bb8", "dbe4f3", "eaf0fa", "ffffff", "f2667a", "f59e5b", "f2c94c", "5bd39b", "4fc6d8", "3d9bff", "b18cff", "c98a6b"] },
        { name: "Nord", mode: "dark", colors: ["2e3440", "3b4252", "434c5e", "4c566a", "d8dee9", "e5e9f0", "eceff4", "8fbcbb", "bf616a", "d08770", "ebcb8b", "a3be8c", "88c0d0", "81a1c1", "b48ead", "5e81ac"] }],
      dockApps: [["org.gnome.Nautilus.desktop", "Files"], ["firefox_firefox.desktop", "Firefox"], [release === "24.04" ? "org.gnome.Terminal.desktop" : "org.gnome.Ptyxis.desktop", "Terminal"]].map(([id, label]) => ({ id, label })),
      languages: [{ code: "en_GB.UTF-8", name: "English (United Kingdom)" }, { code: "de_DE.UTF-8", name: "Deutsch (Deutschland)" }],
      colors: ["dark", "light"], accents: ["default", "blue", "green"], opacities: ["normal", "solid"], schemes: ["standard", "nord"], nautilusStyles: ["stable", "normal"], activitiesIcons: ["simple", "gnome"], dockPositions: ["BOTTOM", "LEFT", "RIGHT"],
      backgrounds: [["builder", "ISO Builder wallpaper (default)"], ["daw-gtk", "Ubuntu-DAW (GTK Edition)"], ["daw-name", "Ubuntu-GTK-DAW-ISO-Builder"], ["custom", "My own picture"], ["ubuntu", "Ubuntu's own background"]].map(([value, label]) => ({ value, label })),
      iconPacks: [["macos27", "macOS 27 icons (default)"], ["whitesur", "WhiteSur"], ["yaru", "Yaru (Ubuntu's own)"], ["daw-os-glass", "DAW-OS Glass"], ["daw-os", "DAW-OS"], ["custom", "My own icons (zip)"]].map(([value, label]) => ({ value, label })) }),
    // The same list theme.Addons returns for 24.04 with GNOME Shell 46.
    ThemeAddons: async (release, shell) => { calls.push(["ThemeAddons", release, shell]); return [
        {"key": "blur", "group": "On the desktop", "title": "Blur my Shell", "description": "Translucent, blurred top bar, overview and dock. Off at first login on machines without a GPU.", "available": true},
        {"key": "interFont", "group": "On the desktop", "title": "Inter font and smooth text", "description": "Inter as the interface font, greyscale antialiasing and slight hinting.", "available": true},
        {"key": "filePreview", "group": "On the desktop", "title": "Space-bar file preview", "description": "Select a file in Files and press Space to see or hear it (GNOME Sushi).", "available": true},
        {"key": "glassEffect", "group": "On the desktop", "title": "Glass effect", "description": "Clear glass that bends what is behind it, on the top bar, dock, menus, quick settings, notifications and volume pop-ups (Liquid Glass). Needs a GPU; off at first login on machines without one.", "available": true},
        {"key": "magicLamp", "group": "On the desktop", "title": "Magic lamp minimise", "description": "Minimised windows pour into their dock icon. Off at first login on machines without a GPU.", "available": true},
        {"key": "roundedCorners", "group": "On the desktop", "title": "Rounded window corners", "description": "Rounded corners on every window, including older GTK, Qt and Wine plug-in windows.", "available": true},
        {"key": "logoMenu", "group": "On the desktop", "title": "System menu in the top bar", "description": "About this computer, settings, force quit, restart and shut down at the left of the top bar (Logo Menu, neutral icon).", "available": true},
        {"key": "searchLauncher", "group": "On the desktop", "title": "Search launcher", "description": "Ctrl+Space opens a search bar for apps, files and settings (Search Light).", "available": true},
        {"key": "globalMenu", "group": "On the desktop", "title": "Global menu bar", "description": "The focused app's menus in the top bar. Apps without exported menus get a menu of their keyboard shortcuts (experimental).", "available": false, "reason": "needs GNOME Shell 48 to 51; this ISO has 46"},
        {"key": "dockMagnify", "group": "On the desktop", "title": "Dock magnification", "description": "Replaces Ubuntu Dock with Dash2Dock Lite: icons grow and bounce under the pointer. The dock settings on step 6 no longer apply.", "available": true},
        {"key": "loginScreen", "group": "Around the desktop", "title": "Login screen theme", "description": "The WhiteSur Shell theme on the login screen, installed so Ubuntu updates keep it.", "available": true},
        {"key": "wallpaper", "group": "Around the desktop", "title": "Wallpaper", "description": "The background picked on page 6. Off keeps Ubuntu's own.", "available": true},
        {"key": "firefoxTheme", "group": "Around the desktop", "title": "Firefox theme", "description": "WhiteSur's Firefox theme, added to each Firefox profile at the next login after Firefox first runs.", "available": true},
        {"key": "grubTheme", "group": "Around the desktop", "title": "Boot menu theme", "description": "A WhiteSur-style boot menu on the installed system, shown for 3 seconds at start-up.", "available": true},
        {"key": "flatpakTheme", "group": "Around the desktop", "title": "Flatpak apps", "description": "Installs Flatpak and gives Flatpak apps the WhiteSur theme. Add Flathub yourself with one command.", "available": true},
        {"key": "vendorWallpapers", "group": "Not offered", "title": "WhiteSur wallpapers", "description": "", "available": false, "reason": "copies of another vendor's wallpapers (rule 10); the builder's own wallpaper above replaces them"},
        {"key": "bootSplash", "group": "Not offered", "title": "Boot splash", "description": "", "available": false, "reason": "no freely licensed WhiteSur-style splash was found, and changing it means rebuilding the installer's initrd; Ubuntu's own splash stays"},
        {"key": "soundTheme", "group": "Not offered", "title": "Sound theme", "description": "", "available": false, "reason": "no freely licensed sound theme in this style was found"},
        {"key": "newerTheme", "group": "Not offered", "title": "Newer WhiteSur-based theme", "description": "", "available": false, "reason": "a replacement for WhiteSur rather than an add-on, and named after another vendor's OS release"}
    ]; },
    Check: async () => findings(store.project),
    WineVersions: async (release) => ({
      stable: ["11.0.0.0", "10.0.0.0"], staging: ["12.0~rc2", "9.21", "9.8"], devel: [],
      ilok: release >= "24.04" && release <= "25.04",
      ilokNotice: "Only Ubuntu 24.04 to 25.04 supports this: their Universe repository has Wine 9.0~repack-4build3. Higher versions of Ubuntu (newer than 25.04) won't work.",
    }),
    ApplyFix: async (dir, action) => { const p = store.project; if (action === "mitigations-on") p.audio.mitigationsOff = false; store.project = p; return p; },
    Simulate: async () => [{ id: "CMP-APT-OK", check: 2, severity: "info", message: "apt can install the selection", fixes: [] }],
    Gate: async () => {
      const p = store.project; const r = recipeFor(p); const f = findings(p);
      return { project: p, recipe: r, overlay: [{ path: "/etc/security/limits.d/95-x-audio.conf", mode: "0644", layer: "root", feature: "AUD-LIMITS", content: "@audio - rtprio 95\n" }],
        steps: [{ id: "verify-source", stage: "05-verify.sh", does: "check the ISO" }], pins: [{ id: "whitesur-theme", url: "https://github.com/vinceliuice/WhiteSur-gtk-theme", tag: "2026-09-10", commit: "99247ecd" }],
        findings: f, blocked: f.some((x) => x.severity === "error"), token: token(r), written: localStorage.getItem("fake.written") === token(r) };
    },
    ConfirmRecipe: async (dir, tok, ticked) => {
      const r = recipeFor(store.project);
      if (!ticked) throw new Error('tick "I have checked this recipe" first');
      if (tok !== token(r)) throw new Error("the recipe changed since it was shown; check it again");
      localStorage.setItem("fake.written", tok); calls.push(["ConfirmRecipe"]); return dir + "/" + store.project.id + "/build-recipe.yml";
    },
    StartBuild: async (dir, resume, boot) => {
      if (localStorage.getItem("fake.written") !== token(recipeFor(store.project))) throw new Error("confirm the recipe first (rule 3)");
      calls.push(["StartBuild", resume, boot]);
      window.__cancelled = false;
      const stages = ["verify-source", "extract", "theme", "audio", "squash", "iso", "verify"];
      let i = 0;
      const tick = () => {
        if (window.__cancelled) { emit("progress", { stage: "chroot-down", status: "passed", message: "binds released" }); emit("build-done", { error: "build cancelled; the chroot binds were released", code: 30, report: { checks: [] } }); return; }
        if (i < stages.length) {
          emit("progress", { stage: stages[i], status: "running", message: `stage ${i + 1} of ${stages.length}`, step: i + 1, total: stages.length });
          emit("progress", { stage: stages[i], status: "passed", message: "ok" }); i++; setTimeout(tick, 150); return;
        }
        localStorage.setItem("fake.result", "1");
        const p = store.project;
        localStorage.setItem("fake.history", JSON.stringify([{ id: "20261213-120000", kind: "build", when: "2026-12-13T12:00:00Z", name: p.name, version: p.version, iso: "/projects/studio/output/x.iso", bytes: 6.4e9, present: true, result: "Verification: 2 passed, 0 failed, 1 not run." }]));
        emit("build-done", { code: 22, summary: "Verification: 2 passed, 0 failed, 1 not run.", report: { checks: [] } });
      };
      setTimeout(tick, 20);
    },
    CancelBuild: async () => { window.__cancelled = true; },
    LastResult: async () => localStorage.getItem("fake.result") ? ({ iso: "/projects/studio/output/x.iso", sha256: "cd".repeat(32), report: { checks: [
      { id: "iso-sha256", group: "iso", status: "passed", detail: "ok" }, { id: "bios:boot", group: "boot", status: "passed", detail: "desktop reached" },
      { id: "install", group: "install", status: "not run", detail: "manual checklist (U14)" }] } }) : null,
    DiagnosticsBundle: async (dir) => dir + "/diagnostics-test.zip",
  };
  window.go = { main: { App: api } };
})();
