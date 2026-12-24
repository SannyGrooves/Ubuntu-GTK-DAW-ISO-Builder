"""Bulk installing, with a stand-in for Wine that notes how it was called."""
import hashlib
import json
import os
import signal
import subprocess
import sys
import tempfile
import time
import unittest
from pathlib import Path

import kinds

HERE = Path(__file__).resolve().parent
MSI = b"\xd0\xcf\x11\xe0\xa1\xb1\x1a\xe1" + b"\0" * 64
INNO = b"MZ" + b"\0" * 5000 + b"Inno Setup Setup Data (6.2.0)"
NSIS = b"MZ" + b"\0" * 5000 + b"\xef\xbe\xad\xdeNullsoftInst"

WINE = """#!{python}
import json, os, sys, time
from pathlib import Path
home = Path(os.environ["HOME"])
prefix = home / ".wine"
(prefix / "drive_c/windows/system32").mkdir(parents=True, exist_ok=True)
with open(home / "calls", "a") as calls:
    calls.write(json.dumps([Path(sys.argv[0]).name, *sys.argv[1:]]) + "\\n")
what = " ".join(sys.argv[1:])
if "slow" in what:
    (home / "started").touch()
    time.sleep(60)
if "wineboot" not in what and "empty" not in what and "winetricks" not in sys.argv[0]:
    folder = prefix / "drive_c/Program Files/Common Files/VST3"
    folder.mkdir(parents=True, exist_ok=True)
    file = [a for a in sys.argv if a.endswith((".exe", ".msi"))][0]
    (folder / (file.replace("\\\\", "/").split("/")[-1].split(".")[0] + ".vst3")).touch()
sys.exit(67 if "broken" in what else 194 if "restart" in what else 0)
"""


class Plugins(unittest.TestCase):
    def setUp(self):
        self.folder = tempfile.TemporaryDirectory()
        self.home = Path(self.folder.name)
        bin = self.home / "bin"
        bin.mkdir()
        for name in ("wine", "winetricks"):
            (bin / name).write_text(WINE.format(python=sys.executable))
        (bin / "yabridgectl").write_text(f"#!/bin/sh\necho yabridgectl \"$@\" >> {self.home}/yabridge\n"
                                         "echo it speaks\nsleep 20 &\n")  # as Wine's server does
        (bin / "notify-send").write_text(f"#!/bin/sh\necho \"$@\" >> {self.home}/notices\necho 7\n")
        for path in bin.iterdir():
            path.chmod(0o755)
        self.image = self.home / "image"
        (self.image / "installers").mkdir(parents=True)
        self.environment = {**os.environ, "HOME": str(self.home), "PATH": f"{bin}:{os.environ['PATH']}", "WINDOWS_PLUGINS": str(self.image),
                            "WINDOWS_PLUGINS_CMDLINE": str(self.home / "cmdline"), "WINDOWS_PLUGINS_SETTLE": "0", "WINDOWS_PLUGINS_ONLINE": "0", "WINDOWS_PLUGINS_ROUTES": str(self.home / "routes")}
        (self.home / "routes").write_text("Iface Destination\neth0 00000000 0202000A\n")
        for name in ("XDG_DATA_HOME", "WINEPREFIX"):
            self.environment.pop(name, None)

    def tearDown(self):
        self.folder.cleanup()

    def put(self, **files):
        names = []
        for name, content in files.items():
            file = name.replace("_", ".")
            (self.image / "installers" / file).write_bytes(content)
            names.append({"name": name.split("_")[0].title(), "file": file, "sha256": hashlib.sha256(content).hexdigest()})
        self.describe(names)
        return names

    def describe(self, installers, parts=()):
        (self.image / "catalog.json").write_text(json.dumps({"installers": installers, "parts": list(parts)}))

    def ask(self, *arguments):
        done = subprocess.run([sys.executable, HERE / "../plugins.py", *arguments], env=self.environment, capture_output=True, text=True, timeout=30)
        self.assertEqual(done.stderr, "")
        return done.returncode, done.stdout

    def calls(self):
        return [json.loads(line) for line in (self.home / "calls").read_text().splitlines()]

    def test_everything_on_the_image_runs_without_questions(self):
        self.put(synth_exe=INNO, delay_exe=NSIS, reverb_msi=MSI)
        code, out = self.ask("install", "--all")
        self.assertEqual(code, 0, out)
        self.assertEqual(self.calls(), [
            ["wine", "wineboot", "--init"],
            ["wine", f"{self.image}/installers/synth.exe", "/VERYSILENT", "/SUPPRESSMSGBOXES", "/NORESTART", "/SP-"],
            ["wine", f"{self.image}/installers/delay.exe", "/S"],
            ["wine", "msiexec", "/i", "Z:" + f"{self.image}/installers/reverb.msi".replace("/", "\\"), "/qn", "/norestart"],
        ])
        self.assertIn("synth.exe: installed. New: synth.", out)
        self.assertIn("3 of 3 installed.", out)
        self.assertEqual((self.home / "yabridge").read_text().splitlines(),
                         [f"yabridgectl add {self.home}/.wine/drive_c/Program Files/Common Files/VST3", "yabridgectl sync"])

    def test_yabridge_stays_out_of_links_to_the_whole_disk(self):
        self.put(synth_exe=INNO)
        links = self.home / ".wine/drive_c/Program Files/Common Files/VST3/Maker/.REPARSE_POINT"
        links.mkdir(parents=True)
        started = time.time()
        _, out = self.ask("install", "--all")
        self.assertLess(time.time() - started, 15)
        self.assertIn("it speaks", out)
        self.assertEqual((self.home / "yabridge").read_text().splitlines()[1:], [f"yabridgectl blacklist add {links}", "yabridgectl sync"])

    def test_one_that_fails_does_not_stop_the_rest(self):
        self.put(broken_exe=NSIS, synth_exe=INNO, restart_msi=MSI)
        code, out = self.ask("install", "--all")
        self.assertEqual(code, 1)
        self.assertIn("broken.exe: the installer stopped with code 67.", out)
        self.assertIn("2 of 3 installed. Not installed: broken.exe.", out)
        listed = {e["name"]: e["installed"] for e in json.loads(self.ask("list")[1])["installers"]}
        self.assertEqual(listed, {"Broken": False, "Synth": True, "Restart": True})

    def test_asking_shows_the_installers_own_windows(self):
        self.put(synth_exe=INNO)
        self.ask("install", "--ask", str(self.image / "installers/synth.exe"))
        self.assertEqual(self.calls()[1:], [["wine", f"{self.image}/installers/synth.exe"]])

    def test_the_live_session_installs_nothing_by_itself(self):
        synth, = self.put(synth_exe=INNO)
        self.describe([{**synth, "firstStart": True}], ["dxvk"])
        (self.home / "cmdline").write_text("BOOT_IMAGE=/casper/vmlinuz quiet splash ---")
        self.assertEqual(self.ask("first-start"), (0, ""))
        (self.home / "cmdline").write_text("BOOT_IMAGE=/boot/vmlinuz quiet splash")
        self.assertIn("2 of 2 installed.", self.ask("first-start")[1])
        self.assertIn(["winetricks", "--unattended", "--country=unknown", "dxvk2030"], self.calls())

    def test_an_unknown_installer_shows_its_window(self):
        self.put(odd_exe=b"MZ" + b"\0" * 100, empty_exe=INNO)
        _, out = self.ask("install", "--all")
        self.assertEqual(self.calls()[1], ["wine", f"{self.image}/installers/odd.exe"])
        self.assertIn("Follow its window", out)
        self.assertIn("empty.exe: installed. No new 64-bit plug-in was found", out)

    def test_other_files_are_refused(self):
        self.put(script_exe=b"#!/bin/sh")
        code, out = self.ask("install", "--all", "/nowhere/x.exe")
        self.assertEqual(code, 1)
        self.assertIn("script.exe: this is not a Windows installer.", out)
        self.assertIn("x.exe: the file is not there.", out)
        self.assertFalse((self.home / "calls").exists())

    def test_skip_stops_the_installer_too(self):
        self.put(slow_exe=INNO)
        process = subprocess.Popen([sys.executable, HERE / "../plugins.py", "install", "--all"], env=self.environment, stdout=subprocess.DEVNULL)
        end = time.time() + 20
        while not (self.home / "started").exists() and time.time() < end:
            time.sleep(0.05)
        process.send_signal(signal.SIGTERM)
        self.assertEqual(process.wait(10), 143)
        self.assertEqual(subprocess.run(["pgrep", "-f", f"{self.home}/bin/wine"], capture_output=True).stdout, b"")

    def test_an_image_without_installers(self):
        self.assertEqual(json.loads(self.ask("list")[1]), {"yabridge": True, "installers": []})

    def test_the_first_start_does_what_was_marked_and_does_it_once(self):
        synth, delay, odd, later = self.put(synth_exe=INNO, delay_exe=NSIS, odd_exe=b"MZ" + b"\0" * 100, later_exe=NSIS)
        synth.update(firstStart=True)
        delay.update(firstStart=True, switches='/S /D=C:\\Delay /v"/a b"')
        odd.update(firstStart=True)
        self.describe([synth, delay, odd, later], ["vcrun2022"])
        code, out = self.ask("first-start")
        self.assertEqual(code, 0)
        self.assertEqual([c for c in self.calls() if "wineboot" not in c], [
            ["winetricks", "--unattended", "--country=unknown", "vcrun2022"],
            ["wine", f"{self.image}/installers/synth.exe", "/VERYSILENT", "/SUPPRESSMSGBOXES", "/NORESTART", "/SP-"],
            ["wine", f"{self.image}/installers/delay.exe", "/S", "/D=C:\\Delay", "/v/a b"],
        ])
        self.assertIn("3 of 4 installed. Not installed: Odd.", out)
        self.assertIn("odd.exe: it has to ask its questions.", out)
        self.assertIn("3 of 4 installed", (self.home / ".local/share/windows-programs/first-start.log").read_text())
        notices = (self.home / "notices").read_text().splitlines()
        self.assertIn("4 of 4: Odd", notices[-2])
        self.assertIn("--replace-id=7", notices[-1])
        self.assertEqual(self.ask("first-start"), (0, ""))
        synth["sha256"] = "0" * 64  # another version under the same name
        self.describe([synth, delay, odd, later], ["vcrun2022"])
        self.assertIn("1 of 1 installed.", self.ask("first-start")[1])

    def test_the_first_start_gives_up_after_three_sign_ins(self):
        broken, = self.put(broken_exe=NSIS)
        self.describe([{**broken, "firstStart": True}])
        self.assertEqual(["Not installed: Broken" in self.ask("first-start")[1] for _ in range(4)], [True, True, True, False])
        self.assertEqual(len([c for c in self.calls() if "/S" in c]), 3)

    def test_without_internet_the_parts_wait_and_the_rest_goes_on(self):
        (self.home / "routes").write_text("Iface Destination\n")
        synth, = self.put(synth_exe=INNO)
        self.describe([{**synth, "firstStart": True}], ["corefonts"])
        code, out = self.ask("first-start")
        self.assertEqual(code, 0)
        self.assertIn("The Windows parts come at the next sign-in.", out)
        self.assertIn("1 of 1 installed.", out)
        (self.home / "routes").write_text("Iface Destination\neth0 00000000\n")
        self.assertIn("Microsoft fonts: installed.", self.ask("first-start")[1])

    def test_an_installer_that_never_ends_is_stopped(self):
        slow, synth = self.put(slow_exe=INNO, synth_exe=INNO)
        self.describe([{**slow, "firstStart": True}, {**synth, "firstStart": True}])
        self.environment["WINDOWS_PLUGINS_LIMIT"] = "2"
        _, out = self.ask("first-start")
        self.assertIn("slow.exe: stopped", out)
        self.assertIn("1 of 2 installed. Not installed: Slow.", out)

    def test_kinds(self):
        for sort, content in {"nsis": NSIS, "inno": INNO, "msi": MSI, "burn": b"MZ" + b"\0" * 400 + b".wixburn8", "other": b"MZ",
                              "installshield": b"MZ" + "InstallShield".encode("utf-16-le"), "advanced": b"MZ Advanced Installer", None: b"#!"}.items():
            (self.home / "x").write_bytes(content)
            self.assertEqual(kinds.kind(self.home / "x"), sort)
        self.assertEqual(kinds.split('/s  /v"/qn /l \'x\'" ""'), ["/s", "/v/qn /l 'x'", ""])


if __name__ == "__main__":
    unittest.main()
