#!/usr/bin/env python3
"""Install Windows music plug-ins and programs from .exe and .msi files, one after another.

    windows-plugins list                        what is on this image, as JSON
    windows-plugins install [FILE...] [--all]   run installers and make the plug-ins known
        --ask            show every installer's own windows instead of its standard choices
    windows-plugins sync                        only make installed plug-ins known to yabridge
    windows-plugins first-start                 what the ISO builder marked for the first start:
                                                Windows parts and installers, without questions

Everything goes into one Windows folder (~/.wine, or $WINEPREFIX): Windows programs find the
plug-ins there, and with yabridge Linux programs do too.
Taken from Nix-DAW-OS (github.com/SannyGrooves/Nix-DAW-OS, commit 77c993d) and adapted to Ubuntu.
"""
import argparse
import datetime
import fcntl
import json
import os
import shutil
import signal
import subprocess
import sys
import tempfile
import time
from pathlib import Path

from kinds import WORDS, kind, silent  # next to this file

IMAGE = Path(os.environ.get("WINDOWS_PLUGINS", "/usr/share/windows-programs"))
# Where Windows installers put plug-ins, below drive_c.
PLACES = [
    "Program Files/Common Files/VST3", "Program Files/Common Files/CLAP", "Program Files/Common Files/VST2", "Program Files/Common Files/VST",
    "Program Files/VstPlugins", "Program Files/VSTPlugins", "Program Files/Steinberg/VstPlugins", "Program Files/Steinberg/VSTPlugins",
]
TRIES = 3  # sign-ins, before the first start gives up on something
LIMIT = int(os.environ.get("WINDOWS_PLUGINS_LIMIT", 20 * 60))  # seconds for one installer that nobody watches
PARTS = {
    "vcrun2022": "Visual C++ 2015-2022", "vcrun2013": "Visual C++ 2013", "vcrun2010": "Visual C++ 2010",
    "corefonts": "Microsoft fonts", "d3dcompiler_47": "Direct3D compiler", "dxvk": "DXVK",
}
# A fixed DXVK with a known checksum, in the winetricks of every supported release. The verb "dxvk"
# asks GitHub for the newest one.
VERBS = {"dxvk": "dxvk2030"}
log = None  # a file, during the first start


def say(text):
    print(text, flush=True)
    if log:
        print(text, file=log, flush=True)


def prefix():
    return Path(os.environ.get("WINEPREFIX") or Path.home() / ".wine")


def has_yabridge():
    return bool(shutil.which("yabridgectl"))


def folders():
    found = {}
    for place in PLACES:
        path = prefix() / "drive_c" / place
        if path.is_dir():
            found.setdefault(os.stat(path).st_ino, path)  # one folder under two spellings counts once
    return list(found.values())


def plugins():
    """The plug-ins that are installed now. A .vst3 can be a file or a folder."""
    found = set()
    for folder in folders():
        for path in folder.rglob("*"):
            kinds = (".vst3", ".clap") if "Common Files" in str(folder) and folder.name not in ("VST2", "VST") else (".dll",)
            if path.suffix.lower() in kinds and not any(p.suffix.lower() == ".vst3" for p in path.relative_to(folder).parents):
                found.add(path)
    return found


def notes_file():
    return Path(os.environ.get("XDG_DATA_HOME") or Path.home() / ".local/share") / "windows-programs" / "plugins.json"


def notes():
    try:
        return json.loads(notes_file().read_text())
    except (OSError, ValueError):
        return {}


def note(key, **values):
    file = notes_file()
    file.parent.mkdir(parents=True, exist_ok=True)
    data = notes()
    data[key] = {"when": datetime.datetime.now().isoformat(timespec="minutes"), **values}
    temporary = file.with_name(file.name + ".part")
    temporary.write_text(json.dumps(data, indent=2) + "\n")
    temporary.replace(file)


def image():
    """What the ISO builder put here: the installers, and the Windows parts for the first start."""
    try:
        found = json.loads((IMAGE / "catalog.json").read_text())
    except (OSError, ValueError):
        found = {}
    for entry in found.get("installers") or []:
        entry["path"] = str(IMAGE / "installers" / entry["file"])
    return {**found, "installers": found.get("installers") or [], "parts": found.get("parts") or []}


def one_at_a_time():
    """Two installers at once in one Windows folder get in each other's way."""
    file = notes_file().with_name("installing.lock")
    file.parent.mkdir(parents=True, exist_ok=True)
    lock = open(file, "w")
    try:
        fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
    except BlockingIOError:
        say("Another installation is busy. This one starts after it.")
        fcntl.flock(lock, fcntl.LOCK_EX)
    return lock


def command(path, sort, switches):
    if sort == "msi":
        return ["msiexec", "/i", "Z:" + str(path).replace("/", "\\"), *switches]
    return [str(path), *switches]


def run(argv, environment, output=subprocess.DEVNULL, limit=None):
    """Run a program in its own group, so that Skip stops everything it started."""
    process = subprocess.Popen(argv, env=environment, start_new_session=True,
                               stdin=subprocess.DEVNULL, stdout=output, stderr=output)

    def end():
        try:
            os.killpg(process.pid, signal.SIGKILL)
        except ProcessLookupError:
            pass

    def stop(*_):
        end()
        raise SystemExit(143)

    earlier = {name: signal.signal(name, stop) for name in (signal.SIGTERM, signal.SIGINT)}
    try:
        return process.wait(limit)
    except subprocess.TimeoutExpired:
        end()
        return process.wait()
    finally:
        for name, handler in earlier.items():
            signal.signal(name, handler)


def prepare():
    """Make the Windows folder first, without its questions about .NET and web pages."""
    if not (prefix() / "drive_c/windows/system32").is_dir():
        say("Making the Windows folder. This takes a minute.")
        quiet = {**os.environ, "WINEDLLOVERRIDES": "mscoree,mshtml=", "WINEDEBUG": "-all"}
        run(["wine", "wineboot", "--init"], quiet, limit=LIMIT)


def install(path, quiet, limit=None):
    path = Path(path).absolute()
    entry = next((e for e in image()["installers"] if e["path"] == str(path)), {})
    if not path.is_file():
        say(f"{path.name}: the file is not there.")
        return False
    sort = kind(path)
    if sort is None:
        say(f"{path.name}: this is not a Windows installer.")
        return False
    switches = silent(sort, entry.get("switches", "")) if quiet else None
    if switches is None and limit:
        say(f"{path.name}: it has to ask its questions. Open Install Windows plug-ins for this one.")
        return False
    prepare()
    before = plugins()
    say(f"{path.name}: installing ({WORDS[sort]}).{' Follow its window.' if switches is None else ''}")
    code = run(["wine", *command(path, sort, switches or [])], {**os.environ, "WINEDEBUG": "-all"}, limit=limit)
    # 3010: done, wants a restart. Linux keeps the last eight bits of it.
    ok = code == 0 or (sort in ("msi", "burn", "advanced", "installshield") and code == 3010 & 255)
    new = sorted({p.stem for p in plugins() - before})
    if limit and code == -signal.SIGKILL:
        say(f"{path.name}: stopped, because it was not ready after {limit // 60} minutes.")
    elif not ok:
        say(f"{path.name}: the installer stopped with code {code}." + ("" if switches is None else " Try again with its own windows."))
    elif new:
        say(f"{path.name}: installed. New: {', '.join(new)}.")
    else:
        say(f"{path.name}: installed. No new 64-bit plug-in was found, as is normal for a program.")
    note(path.name, ok=ok, sha256=entry.get("sha256"), tries=tries(path.name, entry) + 1)
    return ok


def tries(key, entry):
    """How often this very file was tried. Another file under the same name starts at 0."""
    known = notes().get(key, {})
    return known.get("tries", 1) if known and known.get("sha256") == entry.get("sha256") else 0


def waiting(key, entry):
    done = tries(key, entry)
    return done < TRIES and not (done and notes()[key].get("ok"))


def live():
    """The live session starts from nothing every time, so nothing is installed there by itself."""
    try:
        words = Path(os.environ.get("WINDOWS_PLUGINS_CMDLINE", "/proc/cmdline")).read_text().split()
    except OSError:
        return False
    return "boot=casper" in words or any("/casper/" in w for w in words) or Path("/run/casper").exists()


def online():
    """Is there a way out? No test connection to anyone."""
    try:
        routes = Path(os.environ.get("WINDOWS_PLUGINS_ROUTES", "/proc/net/route")).read_text().splitlines()[1:]
    except OSError:
        return False
    return any(line.split()[1] == "00000000" for line in routes if len(line.split()) > 1)


class Notice:
    """One notification that changes, instead of one for every installer."""
    number = ""

    def show(self, title, text, percent=None, stays=False):
        argv = ["notify-send", "--print-id", "--app-name=Install Windows plug-ins", "--icon=system-software-install",
                f"--expire-time={0 if stays or percent is not None else 10000}"]
        if self.number:
            argv.append(f"--replace-id={self.number}")
        if percent is not None:
            argv.append(f"--hint=int:value:{percent}")
        try:
            done = subprocess.run([*argv, title, text], capture_output=True, text=True, timeout=10, check=False)
            self.number = done.stdout.strip() or self.number
        except (OSError, subprocess.TimeoutExpired):
            pass  # the log has it too


def part(name):
    """One Windows part through winetricks. A country, or it asks a website where this computer is."""
    quiet = {**os.environ, "WINEDLLOVERRIDES": "mscoree,mshtml=", "WINEDEBUG": "-all", "WINEPREFIX": str(prefix())}
    # Let the Wine of the part before finish, or this one can start in the middle of its shutdown.
    if shutil.which("wineserver"):
        run(["wineserver", "-w"], quiet, limit=60)
    return run(["winetricks", "--unattended", "--country=unknown", VERBS.get(name, name)], quiet, log, LIMIT) == 0


def first_start():
    """Runs at every sign-in, and does only what is still to do."""
    global log
    if live():
        return 0
    found = image()
    parts = [p for p in found["parts"] if waiting(f"part:{p}", {})]
    files = [e for e in found["installers"] if e.get("firstStart") and waiting(e["file"], e)]
    if not parts and not files:
        return 0
    time.sleep(float(os.environ.get("WINDOWS_PLUGINS_SETTLE", 15)))  # let the desktop come up first
    notes_file().parent.mkdir(parents=True, exist_ok=True)
    notice = Notice()
    with open(notes_file().with_name("first-start.log"), "a") as log, one_at_a_time():
        say(f"-- {datetime.datetime.now().isoformat(' ', 'minutes')}")
        need = 3 * sum(os.stat(e["path"]).st_size for e in files if os.path.exists(e["path"])) + (2 << 30)
        free = shutil.disk_usage(Path.home()).free
        if free < need:
            say(f"Not started: this needs about {need / 2**30:.0f} GB of free space, and there is {free / 2**30:.0f} GB.")
            notice.show("Windows programs not installed", f"There is too little free space. They need about {need / 2**30:.0f} GB.", stays=True)
            return 1
        total, done, failed, later = len(parts) + len(files), 0, [], False
        if parts:
            notice.show("Installing your Windows programs", "Waiting for the internet connection", 0)
            end = time.time() + float(os.environ.get("WINDOWS_PLUGINS_ONLINE", 120))
            while not online() and time.time() < end:
                time.sleep(2)
            if not online():
                say("No internet connection. The Windows parts come at the next sign-in.")
                total, parts, later = total - len(parts), [], True
        for number, what in enumerate([*parts, *files]):
            name = PARTS.get(what, what) if isinstance(what, str) else what["name"]
            notice.show("Installing your Windows programs", f"{number + 1} of {total}: {name}", number * 100 // total)
            if isinstance(what, str):
                key = f"part:{what}"
                prepare()
                say(f"{datetime.datetime.now():%H:%M} {name}: installing.")
                ok = part(what)
                say(f"{name}: {'installed' if ok else 'not installed'}.")
                note(key, ok=ok, sha256=None, tries=tries(key, {}) + 1)
            else:
                key = what["file"]
                ok = install(what["path"], True, LIMIT)
                if not tries(key, what):  # refused before it ran, so another try cannot help
                    note(key, ok=False, sha256=what["sha256"], tries=TRIES)
            done += ok
            if not ok and name not in failed:
                failed.append(name)
        if files and not sync():
            failed.append("yabridge")
        say(f"{done} of {total} installed." + (f" Not installed: {', '.join(failed)}." if failed else ""))
        after = " The Windows parts follow when there is internet." if later else ""
        if failed:
            notice.show("Some Windows programs are not installed", f"{', '.join(failed)}. Open Install Windows plug-ins to try again.{after}", stays=True)
        else:
            notice.show("Your Windows programs are installed", f"{done} of {total} are ready.{after}")
    return 0  # the notification says what went wrong; this is not a broken service


def sync():
    """Tell yabridge about the plug-ins, so that Linux programs find them."""
    if not has_yabridge():
        return True
    for folder in folders():
        subprocess.run(["yabridgectl", "add", str(folder)], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, check=False)
        # Wine keeps Windows directory links in .REPARSE_POINT, with a link to the whole Wine
        # folder in it. yabridgectl follows links, so it would search the entire disk.
        for path in folder.rglob(".REPARSE_POINT"):
            subprocess.run(["yabridgectl", "blacklist", "add", str(path)], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, check=False)
    # A file and not a pipe: Wine's server starts here and would keep a pipe open.
    with tempfile.TemporaryFile("w+") as output:
        code = run(["yabridgectl", "sync"], None, output, 300)
        output.seek(0)
        say(output.read().strip())
    return code == 0


def main():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    commands = parser.add_subparsers(dest="command", required=True)
    commands.add_parser("list")
    commands.add_parser("first-start")
    for name in ("install", "sync"):
        sub = commands.add_parser(name)
        if name == "install":
            sub.add_argument("files", nargs="*")
            sub.add_argument("--all", action="store_true", help="everything on this image")
            sub.add_argument("--ask", action="store_true")
            sub.add_argument("--no-sync", action="store_true", help="the window syncs once, at the end")
    args = parser.parse_args()
    if args.command == "first-start":
        return first_start()
    if args.command == "list":
        known = notes()
        for entry in (found := image()["installers"]):
            entry["installed"] = bool(known.get(entry["file"], {}).get("ok"))
        print(json.dumps({"yabridge": has_yabridge(), "installers": found}))
        return 0
    if args.command == "sync":
        return 0 if sync() else 1
    files = [e["path"] for e in image()["installers"]] * args.all + args.files
    if not files:
        parser.error("name the installers, or use --all")
    with one_at_a_time():
        failed = [Path(f).name for f in files if not install(f, not args.ask)]
        synced = args.no_sync or sync()
    if len(files) > 1:
        print(f"{len(files) - len(failed)} of {len(files)} installed." + (f" Not installed: {', '.join(failed)}." if failed else ""))
    return 0 if synced and not failed else 1


if __name__ == "__main__":
    sys.exit(main())
