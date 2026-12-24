#!/usr/bin/env python3
"""DAW mode: tune the machine while a music program runs, and undo it afterwards.

Usage: daw-mode status | on | off | auto | daemon

Taken from Nix-DAW-OS (github.com/SannyGrooves/Nix-DAW-OS, commit 77c993d) and adapted to Ubuntu.
"""
import glob
import json
import os
import re
import signal
import struct
import sys
import tempfile
import time

RUN_DIR = "/run/daw-mode"
CONFIG = "/etc/daw-mode.json"

# Matched against the program's file name, without folders.
DAWS = [
    ("REAPER", r"\.?reaper(-wrapped)?(\.exe)?"),
    ("FL Studio", r"fl(64)?( \(.*\))?\.exe"),
    ("Ableton Live", r"ableton live .*\.exe"),
    ("Cubase", r"cubase[0-9]*(\.exe)?"),
    ("Nuendo", r"nuendo[0-9]*(\.exe)?"),
    ("Ardour", r"h?ardour(-?[0-9][0-9.]*)?"),
]
# Steam has its own unrelated program called "reaper".
NOT_DAWS = ("ubuntu12_32/reaper", "ubuntu12_64/reaper")

# Interrupt threads that carry sound: sound cards, USB and FireWire controllers.
AUDIO_IRQ = re.compile(r"irq/\d+-(.*snd|xhci|ehci|ohci|uhci|sof-|AudioDSP|firewire)")
# PipeWire runs at 88 and WineASIO's audio thread at 83. The hardware has to come first.
IRQ_PRIORITY = 90
# The longest a core may take to wake up, in microseconds. Allows light sleep only.
WAKE_LIMIT_US = 10


def _read(path):
    try:
        with open(path, "rb") as f:
            return f.read().decode("utf-8", "replace")
    except OSError:
        return None


def _processes(proc_root):
    try:
        entries = os.listdir(proc_root)
    except OSError:
        return
    for entry in entries:
        if entry.isdigit():
            yield int(entry), os.path.join(proc_root, entry)


def find_daws(proc_root, extra=()):
    """Return (pid, name) for every running music program."""
    patterns = [(name, re.compile(pattern, re.IGNORECASE)) for name, pattern in DAWS]
    patterns += [(name, re.compile(re.escape(name), re.IGNORECASE)) for name in extra]
    found = []
    for pid, path in _processes(proc_root):
        cmdline = _read(os.path.join(path, "cmdline"))
        if not cmdline:  # a kernel thread, or a process that has just ended
            continue
        program = cmdline.split("\0", 1)[0]
        if program.endswith(NOT_DAWS):
            continue
        candidates = [re.split(r"[\\/]", program)[-1], (_read(os.path.join(path, "comm")) or "").strip()]
        for name, pattern in patterns:
            if any(pattern.fullmatch(c) for c in candidates):
                found.append((pid, name))
                break
    return found


class Scheduler:
    def get(self, tid):
        return os.sched_getscheduler(tid), os.sched_getparam(tid).sched_priority

    def set(self, tid, policy, priority):
        os.sched_setscheduler(tid, policy, os.sched_param(priority))


class Tuner:
    """Applies the DAW settings and remembers what was there before."""

    def __init__(self, root="/", scheduler=None):
        self.root = root
        self.scheduler = scheduler or Scheduler()
        self.saved_files = {}
        self.saved_threads = {}
        self.wake_fd = None

    def _path(self, relative):
        return os.path.join(self.root, relative)

    def _set(self, path, value):
        current = _read(path)
        if current is None:
            return False
        if current.strip() == value:
            return True
        try:
            with open(path, "w") as f:
                f.write(value + "\n")
        except OSError:
            return False  # the driver does not allow this value here
        self.saved_files.setdefault(path, current.strip())
        return True

    def apply(self):
        """Safe to call again and again: it also repairs changes made by others."""
        cores = 0
        for cpufreq in sorted(glob.glob(self._path("sys/devices/system/cpu/cpu[0-9]*/cpufreq"))):
            cores += self._set(os.path.join(cpufreq, "scaling_governor"), "performance")
            self._set(os.path.join(cpufreq, "energy_performance_preference"), "performance")
        self._set(self._path("proc/sys/kernel/nmi_watchdog"), "0")
        self._limit_sleep_states()
        return {
            "cores": cores,
            "interrupts": self._raise_audio_interrupts(),
            "sleep_states_limited": self.wake_fd is not None,
        }

    def _limit_sleep_states(self):
        # The kernel keeps the limit only for as long as this file stays open.
        if self.wake_fd is not None:
            return
        try:
            fd = os.open(self._path("dev/cpu_dma_latency"), os.O_WRONLY)
        except OSError:
            return
        try:
            os.write(fd, struct.pack("i", WAKE_LIMIT_US))
        except OSError:
            os.close(fd)
            return
        self.wake_fd = fd

    def _raise_audio_interrupts(self):
        raised = []
        for tid, path in _processes(self._path("proc")):
            name = (_read(os.path.join(path, "comm")) or "").strip()
            if not AUDIO_IRQ.match(name):
                continue
            try:
                before = self.scheduler.get(tid)
                if before != (os.SCHED_FIFO, IRQ_PRIORITY):
                    self.scheduler.set(tid, os.SCHED_FIFO, IRQ_PRIORITY)
                    self.saved_threads.setdefault(tid, before)
            except OSError:
                continue
            raised.append(name)
        return sorted(raised)

    def restore(self):
        for path, value in self.saved_files.items():
            try:
                with open(path, "w") as f:
                    f.write(value + "\n")
            except OSError:
                pass
        self.saved_files = {}
        for tid, (policy, priority) in self.saved_threads.items():
            try:
                self.scheduler.set(tid, policy, priority)
            except (OSError, KeyError):
                pass
        self.saved_threads = {}
        if self.wake_fd is not None:
            os.close(self.wake_fd)
            self.wake_fd = None


def read_override(run_dir):
    value = (_read(os.path.join(run_dir, "override")) or "").strip()
    return value if value in ("on", "off") else "auto"


def _write_atomically(path, text):
    fd, temporary = tempfile.mkstemp(dir=os.path.dirname(path))
    with os.fdopen(fd, "w") as f:
        f.write(text)
    os.chmod(temporary, 0o644)
    os.replace(temporary, path)


def read_status(run_dir):
    try:
        return json.loads(_read(os.path.join(run_dir, "status.json")) or "{}")
    except ValueError:
        return {}


class Controller:
    def __init__(self, tuner, proc_root, run_dir, extra=(), always=False):
        self.tuner = tuner
        self.proc_root = proc_root
        self.run_dir = run_dir
        self.extra = list(extra)
        self.always = always  # "always": on from the start, without a music program

    def step(self):
        daws = sorted({name for _, name in find_daws(self.proc_root, self.extra)})
        mode = read_override(self.run_dir)
        active = mode == "on" or (mode == "auto" and (self.always or bool(daws)))
        status = {"active": active, "mode": mode, "daws": daws}
        if active:
            status["changed"] = self.tuner.apply()
        else:
            self.tuner.restore()
        text = json.dumps(status)
        # Written only when something changed: the icon in the top bar watches this file.
        if text != _read(os.path.join(self.run_dir, "status.json")):
            _write_atomically(os.path.join(self.run_dir, "status.json"), text)
        return status


def daemon():
    try:
        with open(CONFIG) as f:
            config = json.load(f)
    except (OSError, ValueError):
        config = {}
    tuner = Tuner()
    controller = Controller(tuner, "/proc", RUN_DIR, config.get("extra", []), config.get("always", False))

    def stop(*_):
        raise SystemExit(0)

    signal.signal(signal.SIGTERM, stop)
    signal.signal(signal.SIGINT, stop)
    was_active = False
    try:
        while True:
            status = controller.step()
            if status["active"] != was_active:
                was_active = status["active"]
                why = ", ".join(status["daws"]) or ("always" if controller.always else "switched on by hand")
                print(f"DAW mode on ({why}): {status['changed']}" if was_active else "DAW mode off", flush=True)
            time.sleep(2)
    finally:
        tuner.restore()


def main(argv):
    command = argv[1] if len(argv) > 1 else "status"
    if command == "daemon":
        daemon()
    elif command in ("on", "off", "auto"):
        try:
            _write_atomically(os.path.join(RUN_DIR, "override"), command + "\n")
        except OSError as error:
            print(f"cannot switch: {error.strerror} (are you in the audio group?)", file=sys.stderr)
            return 1
        print(f"DAW mode set to {command}")
    elif command == "status":
        status = read_status(RUN_DIR)
        if not status:
            print("the DAW mode service is not running")
            return 1
        print(json.dumps(status, indent=2))
    else:
        print(__doc__, file=sys.stderr)
        return 2
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv))
