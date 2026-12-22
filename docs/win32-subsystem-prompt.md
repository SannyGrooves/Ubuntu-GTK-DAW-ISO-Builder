# Optimized prompt: Win32 subsystem for the Ubuntu ISO builder

## Goal

Add a **Win32 subsystem** option to the ISO builder wizard, so the built Ubuntu image can run Windows programs through a clear chain of layers: kernel, object manager and registry, native API, Win32 DLLs, application.

Use the architecture diagram of `SannyGrooves/impossible-os` (README, "Architecture") as the reference for how the layers talk to each other, and read it with **Impossible OS = Ubuntu**: every box keeps its place in the chain and is filled by the part that does that job on Ubuntu.

## Sources

- `SannyGrooves/impossible-os` (GPL-3.0-only): architecture reference. Copy no code.
- `SannyGrooves/ImpossibleSDK` (MIT): `abi/tiers.json`, the list of Windows functions a program may call. Use it as a check, with its licence.
- `SannyGrooves/Ubuntu-GTK-DAW-ISO-Builder`: the wizard and build engine to change. Read `docs/decisions.md` first and follow D-032 (Windows apps).

## Layers

| Diagram | On Ubuntu | Work |
|---|---|---|
| Kernel | Ubuntu's Linux kernel, unchanged | none; do not patch or replace it |
| Object manager, registry | `wineserver`, plus the kernel's `ntsync` driver | load `ntsync` at boot |
| Native API | `ntdll.dll`/`ntdll.so`, `win32u` | check that they are present |
| Win32 subsystem | Wine's kernel32, kernelbase, user32, gdi32, advapi32 | check their exports against the SDK's list |
| Compositor, desktop shell | Mutter, GNOME Shell | none |
| Applications | `.exe` through `binfmt_misc` | exists (D-032) |

## Requirements

1. **Wizard, page 5:** a checkbox "Win32 subsystem", on for new projects and available only with Wine on. Projects saved earlier keep it off.
2. **Explain the Wine version.** Wine uses `ntsync` from 10.16, but WineHQ's packages for 24.04 are built without it (D-044). Keep the 24.04 default (9.21 with yabridge) and say that the kernel part is not used there. Offer a switch to stable Wine only on a release where that Wine uses the driver. Never block the build for it.
3. **Build stage `50-wine.sh`:** install the module-load file, the `win32-subsystem` command, the function list and the licence. Stop with a clear error if a layer or a core DLL is missing. Report missing SDK functions without stopping.
4. **`win32-subsystem status`** prints the layers in the diagram's order. **`win32-subsystem check`** lists the functions that are present and missing. Both work for an ordinary user and use only Python's standard library.
5. **Boot test:** check that the driver is ready, that the DLLs are readable, and that `wineserver` really uses `/dev/ntsync` where the Wine version can.
6. **Recipe and dry run** name the new step.

## Limits to state plainly

- Windows drivers (`.sys`) and Microsoft Store apps cannot run.
- A function that exists does not prove that it behaves as on Windows.
- Only synchronisation moves into the kernel; the rest of the object manager stays in `wineserver`.

## Done when

- Go tests, shellcheck, the host-scope and hygiene checks and the wizard test pass.
- Ubuntu's own kernel loads the driver at boot in a virtual machine, an ordinary user can use it, and a control boot without the file has no device.
- An ISO built with the option passes the boot test in BIOS and UEFI mode, with a Windows program started under Wine.
- Every check that was not run is listed as not run, with the reason.
- The change is in a pull request against `main`, with the decision recorded as D-043.
