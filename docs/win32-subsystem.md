# Win32 subsystem: how it talks to Ubuntu (D-043)

The reference is the architecture diagram in [Impossible OS's README](https://github.com/SannyGrooves/impossible-os#architecture), read with **Impossible OS = Ubuntu**. The chain stays the same. Each box is filled by the part that does that job on Ubuntu.

```mermaid
flowchart LR
    FW["UEFI firmware"] --> BL["shim and GRUB"]
    BL -- "Linux boot parameters" --> K["vmlinuz (Linux)"]
    subgraph Kernel["Ubuntu: Linux kernel and system services"]
      K --> MM["Linux memory manager"]
      K --> SCHED["Linux SMP scheduler"]
      K --> OB["Object manager, registry:<br/>wineserver + /dev/ntsync"]
      K --> IO["Linux VFS, AHCI, VirtIO, NIC"]
      K --> GFX["Compositor: Mutter"]
    end
    OB --> NT["Native API:<br/>ntdll, win32u"]
    NT --> W32["Win32 subsystem:<br/>kernel32, user32, gdi32"]
    GFX --> SHELL["Desktop shell: GNOME Shell"]
    W32 --> APPS["Windows applications (.exe)"]
```

| Diagram box | Impossible OS | Ubuntu image | Same place? |
|---|---|---|---|
| Bootloader | `BOOTX64.EFI`, `boot_info` at 0x10000 | shim and GRUB, Linux boot parameters | Yes, Ubuntu's own |
| Kernel | `kernel.exe` | `vmlinuz` | Yes, Ubuntu's own |
| PMM, VMM, heap; SMP scheduler; VFS, AHCI, VirtIO, NIC | kernel code | the Linux kernel | Yes, Ubuntu's own |
| Object manager, registry | in the kernel | `wineserver`, a normal process. Events, mutexes and semaphores move into the kernel through the `ntsync` driver (Wine 10.16 or later) | **Partly**: only synchronisation is in the kernel |
| Native API (SSDT) | system-call table | `ntdll.dll` and `ntdll.so`; `win32u` for windows and drawing | **No**: it runs in the program's own process |
| Win32 subsystem | planned | Wine's kernel32, kernelbase, user32, gdi32, advapi32 | Yes |
| Compositor and desktop shell | in the kernel, `src/desktop` | Mutter and GNOME Shell; Wine's window drivers hand over each window through X11 or Wayland | Outside the kernel on Ubuntu |
| Applications | `.exe` | `.exe`, started by `binfmt_misc` or a double-click (D-032) | Yes |

## How one call travels

1. The program calls `CreateFileW` in `kernel32.dll`, which calls `NtCreateFile` in `ntdll.dll`.
2. `ntdll.so`, the Linux half of ntdll, asks `wineserver` for the handle and does the reading and writing with Linux system calls.
3. For `WaitForSingleObject` on an event, mutex or semaphore, Wine 10.16 and later asks `/dev/ntsync`, so the Linux kernel does the waiting. Older versions ask `wineserver`.
4. For a window, `user32.dll` calls `win32u`, whose X11 or Wayland driver gives the window to Mutter.

## Why Impossible OS's kernel code is not used

Its NT code needs its own scheduler, memory manager and file system, so it is not a Linux module. Its own documentation says that no Win32 DLL exists yet. It is GPL-3.0-only, and in our reading that cannot be combined with the Linux kernel's GPL-2.0-only code. From Impossible SDK (MIT) the builder uses the list of Windows functions as a check.

## What the option adds to the image

| File | Job |
|---|---|
| `/usr/lib/modules-load.d/win32-ntsync.conf` | loads the kernel's NT sync driver at boot |
| `/usr/bin/win32-subsystem` | `status` shows each layer, `check` compares the DLLs with the function list |
| `/usr/share/win32-subsystem/api-tiers.json` | Impossible SDK's function list |

The build stops if `wineserver`, `ntdll.so`, `win32u.so` or a core DLL is missing or unreadable. Missing SDK functions are reported, not fatal.

## Tested and not tested (2026-12-21)

| Check | Result |
|---|---|
| Ubuntu's kernel 7.0.0-31 in a virtual machine | The driver loads at boot, and an ordinary user can use events, mutexes and semaphores through it. A control boot without the file has no `/dev/ntsync`. [Log](evidence/win32/kernel-7.0.0-31-ntsync.txt), [test program](evidence/win32/ntsync-test.c) |
| SDK functions present, read from the DLL files | Wine 11.0: 232 of 234. Wine Staging 9.21: 231 of 234. These were prebuilt copies, not WineHQ's packages |
| Unit tests and the wizard test | Passed |
| A Windows program started under Wine | **Not run** |
| Wine using `/dev/ntsync` | **Not run**; the boot test of a built ISO checks it (`win32-ntsync-used`) |
| A full ISO built with the option | **Not run** |

## Next steps

The work is planned in phases W1 to W7, one pull request each, in [`win32-subsystem-dev-prompt.md`](win32-subsystem-dev-prompt.md).
