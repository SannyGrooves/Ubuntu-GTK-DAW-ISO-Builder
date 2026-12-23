#!/usr/bin/env python3
"""The window "Install Windows plug-ins": tick installers, or all of them, and they run one after
another. windows-plugins does the work; this only shows it.

    windows-plugins-window            the window
    windows-plugins-window --check    select everything, install, print and quit (tests)

The window follows the one of Nix-DAW-OS (github.com/SannyGrooves/Nix-DAW-OS).
"""
import json
import subprocess
import sys
from pathlib import Path

import gi

gi.require_version("Gtk", "4.0")
from gi.repository import Gio, GLib, Gtk  # noqa: E402

COMMAND = "windows-plugins"


def label(text, *classes):
    made = Gtk.Label(label=text, xalign=0, wrap=True, hexpand=True)
    for name in classes:
        made.add_css_class(name)
    return made


class Window(Gtk.ApplicationWindow):
    def __init__(self, app, check):
        super().__init__(application=app, title="Install Windows plug-ins", default_width=680, default_height=620)
        self.check, self.rows, self.queue, self.process = check, [], [], None
        self.done = self.failed = self.total = 0
        box = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=12,
                      margin_top=18, margin_bottom=18, margin_start=18, margin_end=18)
        self.set_child(box)
        box.append(label("Tick the plug-ins you want. Their installers run one after another."))

        top = Gtk.Box(spacing=12)
        self.all = Gtk.CheckButton(label="Select all")
        self.count = label("", "dim-label")
        self.add = Gtk.Button(label="Add files…")
        for widget in (self.all, self.count, self.add):
            top.append(widget)
        box.append(top)

        self.list = Gtk.ListBox(selection_mode=Gtk.SelectionMode.NONE)
        self.list.add_css_class("boxed-list")
        box.append(Gtk.ScrolledWindow(child=self.list, vexpand=True, min_content_height=160))

        self.quiet = Gtk.CheckButton(label="Install without questions", active=True)
        box.append(self.quiet)
        box.append(label("Uses each installer's standard choices and accepts its licence terms for you. "
                         "Some installers show their own window anyway.", "dim-label"))
        self.bar = Gtk.ProgressBar(visible=False)
        box.append(self.bar)
        self.output = Gtk.TextView(editable=False, cursor_visible=False, wrap_mode=Gtk.WrapMode.WORD_CHAR, monospace=True)
        self.output_box = Gtk.ScrolledWindow(child=self.output, vexpand=True, min_content_height=140, visible=False)
        box.append(self.output_box)

        buttons = Gtk.Box(spacing=12, halign=Gtk.Align.END)
        self.skip = Gtk.Button(label="Skip this one", visible=False)
        self.start = Gtk.Button(label="Install")
        self.start.add_css_class("suggested-action")
        buttons.append(self.skip)
        buttons.append(self.start)
        box.append(buttons)

        self.changing = False
        self.all.connect("toggled", self.select_all)
        self.add.connect("clicked", self.pick)
        self.start.connect("clicked", self.begin)
        self.skip.connect("clicked", lambda _: self.process and self.process.send_signal(15))
        self.connect("close-request", self.closing)
        self.load()

    def load(self):
        try:
            answer = json.loads(subprocess.run([COMMAND, "list"], capture_output=True, text=True, timeout=20, check=True).stdout)
        except (OSError, ValueError, subprocess.SubprocessError):
            answer = {"installers": []}
        for entry in answer["installers"]:
            self.put(entry["name"], entry["path"], entry["installed"], False)
        self.counted()

    def put(self, name, path, installed, ticked):
        if any(row["path"] == path for row in self.rows):
            return
        tick = Gtk.CheckButton(active=ticked, margin_top=8, margin_bottom=8, margin_start=10, margin_end=10,
                               tooltip_text=Path(path).name)
        row = {"name": name, "path": path, "installed": installed, "tick": tick}
        self.rows.append(row)
        self.mark(row)
        tick.connect("toggled", lambda _: self.counted())
        self.list.append(tick)

    @staticmethod
    def mark(row):
        row["tick"].set_label(row["name"] + ("  (installed)" if row["installed"] else ""))

    def select_all(self, button):
        if self.changing:
            return
        on = button.get_active()
        self.changing = True
        for row in self.rows:
            row["tick"].set_active(on)
        self.changing = False
        self.counted()

    def counted(self):
        if self.changing:
            return
        ticked = sum(row["tick"].get_active() for row in self.rows)
        self.changing = True
        self.all.set_inconsistent(0 < ticked < len(self.rows))
        self.all.set_active(bool(self.rows) and ticked == len(self.rows))
        self.changing = False
        self.all.set_sensitive(bool(self.rows))
        self.count.set_label(f"{ticked} of {len(self.rows)} selected" if self.rows
                             else "No installers on this image. Use Add files.")
        self.start.set_sensitive(ticked > 0)

    def pick(self, _):
        kinds = Gtk.FileFilter(name="Windows installers")
        for ending in ("exe", "msi"):
            kinds.add_suffix(ending)
        dialog = Gtk.FileDialog(title="Add installers", default_filter=kinds)

        def picked(source, result):
            try:
                files = source.open_multiple_finish(result)
            except GLib.Error:  # closed without a choice
                return
            for file in files:
                path = file.get_path()
                if path:
                    self.put(Path(path).stem, path, False, True)
            self.counted()

        dialog.open_multiple(self, None, picked)

    def busy(self, on):
        for widget in (self.all, self.add, self.list, self.quiet, self.start):
            widget.set_sensitive(not on)
        self.skip.set_visible(on)
        if not on:
            self.counted()

    def say(self, text):
        buffer = self.output.get_buffer()
        buffer.insert(buffer.get_end_iter(), text + "\n")
        self.output.scroll_to_mark(buffer.create_mark(None, buffer.get_end_iter(), False), 0, False, 0, 0)

    def begin(self, _=None):
        self.queue = [row for row in self.rows if row["tick"].get_active()]
        if not self.queue:
            return
        self.done, self.failed, self.total = 0, 0, len(self.queue)
        self.output.get_buffer().set_text("")
        self.output_box.set_visible(True)
        self.bar.set_visible(True)
        self.bar.set_fraction(0)
        self.busy(True)
        self.next()

    def run(self, arguments, then):
        try:
            self.process = Gio.Subprocess.new([COMMAND, *arguments], Gio.SubprocessFlags.STDOUT_PIPE | Gio.SubprocessFlags.STDERR_MERGE)
        except GLib.Error as error:
            self.say(f"{COMMAND} could not start: {error.message}")
            then(False)
            return
        lines = Gio.DataInputStream.new(self.process.get_stdout_pipe())

        def line(source, result):
            try:
                text = source.read_line_finish_utf8(result)[0]
            except GLib.Error:
                text = None
            if text is None:
                self.process.wait_async(None, ended)
                return
            self.say(text)
            source.read_line_async(GLib.PRIORITY_DEFAULT, None, line)

        def ended(process, result):
            process.wait_finish(result)
            ok = process.get_if_exited() and process.get_exit_status() == 0
            self.process = None
            then(ok)

        lines.read_line_async(GLib.PRIORITY_DEFAULT, None, line)

    def next(self):
        if not self.queue:
            self.skip.set_visible(False)

            def synced(ok):
                self.say(f"{self.total - self.failed} of {self.total} installed.")
                if not ok:
                    self.say("yabridge could not be updated. The lines above say why.")
                self.busy(False)
                if self.check:
                    buffer = self.output.get_buffer()
                    print(buffer.get_text(buffer.get_start_iter(), buffer.get_end_iter(), False), end="")
                    self.get_application().quit()

            self.run(["sync"], synced)
            return
        row = self.queue.pop(0)

        def installed(ok):
            self.done += 1
            self.bar.set_fraction(self.done / self.total)
            if ok:
                row["installed"] = True
                self.mark(row)
                row["tick"].set_active(False)  # what stays ticked can be tried again
            else:
                self.failed += 1
                self.say(f"{row['name']}: not installed.")
            self.next()

        self.run(["install", row["path"], "--no-sync"] + ([] if self.quiet.get_active() else ["--ask"]), installed)

    def closing(self, _):
        if not self.process:
            return False
        dialog = Gtk.AlertDialog(message="Stop installing?", buttons=["Keep installing", "Stop"], cancel_button=0, default_button=0)

        def answered(source, result):
            try:
                stop = source.choose_finish(result) == 1
            except GLib.Error:
                stop = False
            if stop:
                self.queue = []
                if self.process:
                    self.process.send_signal(15)
                self.get_application().quit()

        dialog.choose(self, None, answered)
        return True


def main():
    check = sys.argv[1:] == ["--check"]
    app = Gtk.Application(application_id="org.isobuilder.WindowsPlugins", flags=Gio.ApplicationFlags.NON_UNIQUE)

    def activate(_):
        window = Window(app, check)
        window.present()
        if check:
            window.all.set_active(True)
            window.begin()

    app.connect("activate", activate)
    return app.run([])


if __name__ == "__main__":
    sys.exit(main())
