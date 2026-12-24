#!/usr/bin/env python3
"""The Latency Checker's icon in the top bar.

    latency-tray             show the icon (Ubuntu's AppIndicators extension draws it)
    latency-tray --status    print what the menu would say

It measures nothing by itself and has no timer: the menu changes only when a report is written or
DAW mode is switched, so a tool for finding audio delays does not add to them.
The idea and the menu come from Nix-DAW-OS (github.com/SannyGrooves/Nix-DAW-OS).
"""
import json
import os
import sys
from pathlib import Path

REPORTS = Path(os.environ.get("LATENCY_REPORTS", Path.home() / "latency-reports"))
DAW_MODE = Path(os.environ.get("DAW_MODE_STATUS", "/run/daw-mode/status.json"))
CHECKER = "latency-checker.desktop"


def last_report(folder=REPORTS):
    """(summary, what caused most, page) of the newest check that finished: the newest with a page."""
    pages = sorted(folder.glob("*.html")) if folder.is_dir() else []
    if not pages:
        return "Last check: none yet", "", None
    page = pages[-1]
    try:
        data = json.loads(page.with_suffix(".json").read_text(encoding="utf-8"))
        summary = f"Last check: {data['verdict']} at {data['audio']['buffer_ms']} ms ({data['when']})"
        dpc = data.get("dpc") or {}
        names = []
        if (dpc.get("top") or {}).get("thread"):
            names.append("thread " + dpc["top"]["thread"])
        # Timers and ordinary threads queue DPCs too; dpc.py marks the drivers.
        names += ["driver " + s["name"] for s in dpc.get("sources", []) if s.get("driver")][:1]
    except (OSError, ValueError, KeyError, TypeError, AttributeError):
        return "Last check: " + page.stem, "", page
    return summary, "Most DPCs: " + ", ".join(names) if names else "", page


def daw_mode(path=DAW_MODE):
    try:
        status = json.loads(path.read_text(encoding="utf-8"))
        if status["active"]:
            return "DAW mode: on" + (" (" + ", ".join(status["daws"]) + ")" if status["daws"] else "")
        return "DAW mode: waiting for a music program" if status["mode"] == "auto" else "DAW mode: off"
    except (OSError, ValueError, KeyError, TypeError):
        return ""


def show():
    import gi
    gi.require_version("Gtk", "3.0")
    gi.require_version("AyatanaAppIndicator3", "0.1")
    from gi.repository import AyatanaAppIndicator3 as Tray
    from gi.repository import Gio, Gtk

    menu = Gtk.Menu()

    def item(action=None):
        entry = Gtk.MenuItem()
        entry.set_sensitive(action is not None)
        if action:
            entry.connect("activate", action)
        menu.append(entry)
        return entry

    def check(_):
        # The menu entry opens a terminal: the check asks for the password and shows its progress.
        info = Gio.DesktopAppInfo.new(CHECKER)
        if info:
            info.launch([], None)

    def open_page(_):
        page = last_report()[2]
        if page:
            Gio.AppInfo.launch_default_for_uri(page.as_uri(), None)

    mode, summary, culprit = item(), item(), item()
    menu.append(Gtk.SeparatorMenuItem())
    item(check).set_label("Check latency now")
    page_entry = item(open_page)
    page_entry.set_label("Open last report")
    menu.append(Gtk.SeparatorMenuItem())
    item(lambda _: Gtk.main_quit()).set_label("Quit")
    menu.show_all()

    def refresh(*_):
        said, cause, page = last_report()
        for entry, text in ((mode, daw_mode()), (summary, said), (culprit, cause)):
            if entry.get_label() != text:
                entry.set_label(text)
            entry.set_visible(bool(text))
        page_entry.set_sensitive(page is not None)

    REPORTS.mkdir(parents=True, exist_ok=True)
    watching = [Gio.File.new_for_path(str(REPORTS)).monitor_directory(Gio.FileMonitorFlags.NONE, None),
                Gio.File.new_for_path(str(DAW_MODE)).monitor_file(Gio.FileMonitorFlags.WATCH_MOVES, None)]
    for monitor in watching:
        monitor.connect("changed", refresh)
    refresh()
    shown = []

    def bar_is_ready(*_):
        if shown:
            return
        tray = Tray.Indicator.new("latency-checker", "utilities-system-monitor-symbolic", Tray.IndicatorCategory.HARDWARE)
        tray.set_title("Latency Checker")
        tray.set_menu(menu)
        tray.set_status(Tray.IndicatorStatus.ACTIVE)
        shown.append(tray)

    # Made before the extension listens, the icon falls back to the old kind of tray icon as well
    # and is in the top bar twice, so wait for the extension's name on the session bus.
    Gio.bus_watch_name(Gio.BusType.SESSION, "org.kde.StatusNotifierWatcher", Gio.BusNameWatcherFlags.NONE, bar_is_ready, None)
    Gtk.main()


def main():
    if sys.argv[1:] == ["--status"]:
        said, cause, page = last_report()
        print("\n".join(line for line in (daw_mode(), said, cause, f"page={page or ''}") if line))
    elif sys.argv[1:]:
        print(__doc__, file=sys.stderr)
        return 2
    else:
        show()
    return 0


if __name__ == "__main__":
    sys.exit(main())
