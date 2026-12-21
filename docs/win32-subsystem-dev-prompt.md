# Development prompt: Win32 subsystem support, phase by phase

Give this whole file to Claude together with one line: **"Do phase W1"** (or W2, W3 and so on). One phase is one piece of work and ends in one pull request.

## Role and goal

You develop the Win32 subsystem of the Ubuntu ISO builder in `SannyGrooves/Ubuntu-GTK-DAW-ISO-Builder`. The goal is an Ubuntu image that runs ordinary 64-bit Windows programs through a chain of layers that a user can see, check and repair.

The reference is the architecture diagram of `SannyGrooves/impossible-os`, read with **Impossible OS = Ubuntu**:

```
Linux kernel (+ ntsync) -> object manager, registry -> native API -> Win32 subsystem -> application
                           wineserver                  ntdll,win32u  kernel32, user32     .exe
```

Read these first, in this order:

1. `docs/win32-subsystem.md`: what each layer is on Ubuntu, and what is tested.
2. `docs/win32-subsystem-prompt.md`: the requirements.
3. `docs/decisions.md`: D-043 (this subsystem), D-032 (Windows apps), D-034 (yabridge and iLok).
4. The last phase document in `docs/phases/` that starts with `win32-`.

## Requirements that hold in every phase

| ID | Requirement |
|---|---|
| R1 | Page 5 has the option "Win32 subsystem". It is on for new projects, needs Wine, and stays off in projects saved without it. |
| R2 | The wizard explains which Wine builds use `ntsync` and offers a switch only where it helps (D-044: no WineHQ build for 24.04 uses it). It never blocks a build for it. |
| R3 | `engine/50-wine.sh` installs the parts and stops with a clear error when a layer or core DLL is missing. |
| R4 | `win32-subsystem` works for an ordinary user and uses only Python's standard library. |
| R5 | The boot test proves each layer on the finished ISO. |
| R6 | The recipe and the dry run name every step. |

## Rules

- **Do not patch or replace Ubuntu's kernel, and do not fork Wine.** Problems in Wine go to a list with a link to Wine's own bug tracker.
- **Copy no code from Impossible OS** (GPL-3.0-only). Impossible SDK is MIT: pin the commit and ship its licence.
- **Never start Wine at login** (check `no-wine-at-login`). Never touch the iLok Wine in `/opt/wine-9.4` or its prefix.
- **Never overwrite or delete a user's Wine prefix.** A repair makes a backup first and asks.
- **Pin every download** by version and SHA-256, and record its licence in `docs/licences.md`.
- **Report honestly.** A check is passed, failed or not run with the reason. A function that exists is not a function that works.
- Run a check on the real thing before you write "done": a built ISO for image changes, the wizard test for page changes.
- If a phase cannot be finished, open the pull request as a draft and say what is missing.

## How each phase ends: one pull request

1. Start from the newest `main`. Branch: `win32/w<number>-<short-name>`.
2. Build only what the phase lists. Put other ideas in the phase document under "Open items".
3. Add tests with the code. Update the golden recipes with `go test ./internal/recipe -update` and read the difference.
4. Run what CI runs: `gofmt -l .`, `go vet ./...`, `go test ./...`, shellcheck on `engine/`, `go run ./scripts/ci/hostscope .`, `go run ./scripts/ci/hygiene .`, `node frontend/test/wizard-e2e.mjs`.
5. Write `docs/phases/win32-w<number>-<short-name>.md` with the sections the other phase documents use: goal, scope, what's done, errors, open items, test evidence, exit criteria. Put logs in `docs/evidence/win32/w<number>/`.
6. Update `features.md`, `docs/win32-subsystem.md`, the user guide and, for a new decision, `docs/decisions.md` with the next free number. Then run `go run ./cmd/isobuilder-cli report`.
7. Open the pull request against `main`: what changed, what was tested, what was not run and why. Do not merge it. The owner merges, and the next phase starts after that.

## Phases

| Phase | Result | Needs | Pull request |
|---|---|---|---|
| W0 | Option, layer report, DLL check, kernel driver | — | [23](https://github.com/SannyGrooves/Ubuntu-GTK-DAW-ISO-Builder/pull/23) |
| W1 | Proof on real ISOs | A Linux or WSL2 machine that can build ISOs | one |
| W2 | Behaviour tests with Impossible SDK programs | W1 | one |
| W3 | Object manager and registry: prefix status and repair | W1 | one |
| W4 | Windows on the desktop: X11, Wayland, scaling | W2 | one |
| W5 | The layers visible in the wizard | W1 | one |
| W6 | Speed, and yabridge with the kernel driver | W2 | one |
| W7 | Release: security check, documentation, full test matrix | W1 to W6 | one |

### W0. Foundation

**Goal:** the option exists and the kernel part works. Built in pull request 23. Merge it before W1.

### W1. Proof on real ISOs

**Goal:** the parts that W0 could not run are proven on a finished image.

- Build three ISOs: 24.04 with the default (Wine Staging 9.21, yabridge), 24.04 with Wine Stable 11.0.0.0, and 26.04 with its default.
- Boot each in BIOS and UEFI mode. Fix what fails in `engine/50-wine.sh`, `engine/lib/boot-check.sh` and `internal/verify`.
- Confirm that the WineHQ packages have `wineserver`, `ntdll.so` and `win32u.so` where the tool looks for them.

**Done when:** on all three, `sample-exe`, `win32-dlls` and `win32-ntsync-driver` pass. `win32-program` passes on all three. On 26.04, `win32-ntsync-used` passes; on 24.04 that check does not exist, because WineHQ builds Wine there without the driver (D-044). The `verify.json` files are in the evidence folder.

### W2. Behaviour tests with Impossible SDK programs

**Goal:** show that the functions work, not only that they exist.

- Build `hello-console.exe`, `hello-window.exe` and `selftest.exe` from Impossible SDK at a pinned commit, with its own pinned compiler. Record the hashes. Keep them on the boot-test copy only, not in the user's ISO.
- Run them in the boot test under Wine. `selftest.exe` returns 0 when everything passes, and otherwise the number of the check that failed. Its expected arguments are in the SDK's tests.
- Add a small test program for each tier that they do not cover (documents, media, network, desktop, GPU): one or two real calls with a checked result.
- Compare with the DLL check and list each function as *tested*, *present* or *missing* in `docs/evidence/win32/w2/`.

**Done when:** `selftest.exe` returns 0 on the 24.04 default and on 26.04, every tier has at least one tested function, and each failure has a cause and a link.

### W3. Object manager and registry: prefix status and repair

**Goal:** a user can see and repair the Windows side of their own account: `C:\Windows\System32`, the registry and the running `wineserver`.

- `win32-subsystem prefix`: shows the folder, its Wine version, whether System32 has the core DLLs, whether the registry files can be read, and whether `wineserver` runs. It only reads and does not start Wine.
- `win32-subsystem repair`: says what it will do, asks, makes a backup, then runs `wineboot -u`. It refuses the iLok prefix.
- A prefix is still made at the first start of a Windows program, not at login.

**Done when:** unit tests cover a missing, a healthy, a damaged and an iLok prefix. In the boot test, a deleted `kernel32.dll` in a test prefix is reported and then repaired, and a file in the prefix is still there afterwards.

### W4. Windows on the desktop

**Goal:** the diagram's compositor side works: a Windows window looks and behaves like a normal window in GNOME.

- Take screenshots of `hello-window.exe` in the boot test. Check the title bar, the app icon and name in the dock, light and dark, and 100 % and 200 % scaling.
- Find out which window driver Wine picks on 24.04 and 26.04. Keep Wine's default unless a test shows a fault, and record any change as a decision.
- Check clipboard text between a Windows program and a GNOME program, and keyboard input.

**Done when:** the screenshots and a pass or fail list for both releases are in the evidence folder, and the checks that can run without a person are in the boot test.

### W5. The layers visible in the wizard

**Goal:** the user sees the chain in the wizard, not only in a terminal.

- Page 5: a compact row of the five layers with the part that fills each one for the chosen release and Wine version. When `ntsync` is not used, that layer says so.
- Page 12: the same row with the result of each layer from `verify.json`: passed, failed or not run.
- Readable with keyboard and screen reader, in light and dark. State is never shown by colour alone.

**Done when:** the wizard test covers both pages, and the screenshots of pages 5 and 12 in `marketing/screenshots/` are new.

### W6. Speed, and yabridge with the kernel driver

**Goal:** know what the kernel driver brings, and end the choice between it and yabridge when that is possible.

- Work on 26.04: WineHQ's 24.04 packages do not use the driver (D-044).
- Write a small Windows test program that measures waits on events, mutexes and semaphores between threads. Run it with the same Wine 11, with and without `/dev/ntsync`, at least five times each. Report the median and the spread.
- Measure on a real computer or with KVM. Software emulation gives no useful numbers.
- Check yabridge's releases. If one supports the Wine of 26.04, offer yabridge there and test a real plug-in. If none does, change nothing and record the date you checked.

**Done when:** the numbers and the method are in the evidence folder, and the yabridge answer is a recorded decision.

### W7. Release

**Goal:** the option is ready for people who did not build it.

- Security check: who can open `/dev/ntsync`, what a double-click on a downloaded `.exe` does, and what `binfmt_misc` starts. Fix what is wrong and describe what stays.
- Run the full matrix again: both releases, both Wine choices on 24.04, BIOS and UEFI, and an update from a project saved without the option.
- Finish the user guide, the licences and the "Tested and not tested" table.

**Done when:** every row of that table is passed, or not run with a reason that the owner accepted.

## Outside this plan

- Windows drivers (`.sys`), anti-cheat and kernel-level copy protection.
- Microsoft Store (UWP) apps and Windows programs for ARM.
- Moving the object manager or the native API into the Linux kernel.
