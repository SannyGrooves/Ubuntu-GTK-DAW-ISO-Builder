import importlib.util
import json
import tempfile
import unittest
from pathlib import Path

SPEC = importlib.util.spec_from_file_location("latency_tray", Path(__file__).resolve().parent.parent / "latency-tray.py")
tray = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(tray)


class Tray(unittest.TestCase):
    def setUp(self):
        folder = tempfile.TemporaryDirectory()
        self.addCleanup(folder.cleanup)
        self.folder = Path(folder.name)

    def test_the_newest_finished_check_counts(self):
        self.assertEqual(tray.last_report(self.folder), ("Last check: none yet", "", None))
        self.assertEqual(tray.last_report(self.folder / "none")[2], None)
        for day, verdict in (("1", "fine"), ("2", "tight")):
            (self.folder / f"{day}.html").touch()
            (self.folder / f"{day}.json").write_text(json.dumps({
                "verdict": verdict, "when": "today", "audio": {"buffer_ms": 2.67},
                "dpc": {"top": {"thread": "irq/9-xhci"}, "sources": [{"name": "timer"}, {"name": "xhci_hcd", "driver": True}]}}))
        (self.folder / "3.json").write_text("{}")  # did not finish: no page
        said, cause, page = tray.last_report(self.folder)
        self.assertEqual(said, "Last check: tight at 2.67 ms (today)")
        self.assertEqual(cause, "Most DPCs: thread irq/9-xhci, driver xhci_hcd")
        self.assertEqual(page.name, "2.html")

    def test_a_report_without_dpc_counts_and_a_broken_one(self):
        (self.folder / "1.html").touch()
        (self.folder / "1.json").write_text('{"verdict": "fine", "when": "x", "audio": {"buffer_ms": 1}, "dpc": {"error": "no"}}')
        self.assertEqual(tray.last_report(self.folder)[:2], ("Last check: fine at 1 ms (x)", ""))
        (self.folder / "1.json").write_text("[]")
        self.assertEqual(tray.last_report(self.folder)[0], "Last check: 1")

    def test_daw_mode_line(self):
        file = self.folder / "s"
        self.assertEqual(tray.daw_mode(file), "")
        for status, text in (({"active": True, "mode": "auto", "daws": ["REAPER"]}, "DAW mode: on (REAPER)"),
                             ({"active": False, "mode": "auto", "daws": []}, "DAW mode: waiting for a music program"),
                             ({"active": False, "mode": "off", "daws": ["REAPER"]}, "DAW mode: off")):
            file.write_text(json.dumps(status))
            self.assertEqual(tray.daw_mode(file), text)


if __name__ == "__main__":
    unittest.main()
