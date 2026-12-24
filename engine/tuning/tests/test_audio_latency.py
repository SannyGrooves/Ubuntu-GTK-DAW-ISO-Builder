"""Audio buffer figures, dropouts, advice and the report page."""
import json
import os
import subprocess
import sys
import tempfile
import unittest

HERE = os.path.join(os.path.dirname(__file__), "..")
sys.path.insert(0, HERE)
import audio_latency as audio  # noqa: E402
import report_html  # noqa: E402

PW_TOP = """S   ID  QUANT   RATE    WAIT    BUSY   W/Q   B/Q  ERR FORMAT           NAME 
C   28      0      0    ---     ---   ---   ---     0                  Dummy-Driver
S   ID  QUANT   RATE    WAIT    BUSY   W/Q   B/Q  ERR FORMAT           NAME 
S   28      0      0    ---     ---   ---   ---     0                  Dummy-Driver
R   59    256  48000  12,3us   4,5us  0,00  0,00    7    S32LE 2 48000 alsa_output.pci-0000_00_1f.3
R   75    512  48000  20.1us  80.0us  0.00  0.02    1    F32P 2 48000  + REAPER
"""

METADATA = """Found "settings" metadata 30
update: id:0 key:'clock.rate' value:'48000' type:''
update: id:0 key:'clock.quantum' value:'1024' type:''
update: id:0 key:'clock.force-quantum' value:'0' type:''
"""


def report(**changes):
    data = {
        "when": "2026-12-22 16:00", "seconds": 10, "host": "daw-os",
        "settings": {"release": "6.18.70", "boot": "threadirqs", "governor": "performance", "dawmode": "on"},
        "audio": {"rate": 48000, "quantum": 128, "buffer_ms": 2.67, "xruns": 0, "dropouts": [], "alsa": []},
        "interrupts_per_s": 2000.0, "softirqs_per_s": 900.0,
        "dpc": {"total": 3, "lost": 0, "threads": [], "top": None, "sources": [], "kinds": [], "devices": [],
                "idle": {"count": 3, "total_us": 9.0, "max_us": 4.0, "kinds": {}}},
        "wakeups": [{"core": 0, "average": 5, "worst": 40}],
        "verdict": "fine", "advice": ["Nothing needs changing."],
    }
    data.update(changes)
    return data


class Buffer(unittest.TestCase):
    def test_only_the_last_reading_of_pw_top_counts(self):
        rows = audio.parse_pw_top(PW_TOP)
        self.assertEqual([r["name"] for r in rows],
                         ["Dummy-Driver", "alsa_output.pci-0000_00_1f.3", "REAPER"])
        self.assertEqual((rows[1]["quant"], rows[1]["rate"], rows[1]["errors"]), (256, 48000, 7))

    def test_the_running_driver_gives_the_buffer_in_use(self):
        self.assertEqual(audio.buffer_in_use(audio.parse_metadata(METADATA), audio.parse_pw_top(PW_TOP)),
                         (256, 48000))

    def test_a_forced_buffer_wins_and_the_setting_is_used_when_nothing_plays(self):
        settings = audio.parse_metadata(METADATA)
        self.assertEqual(audio.buffer_in_use(settings, []), (1024, 48000))
        settings["force_quantum"] = 64
        self.assertEqual(audio.buffer_in_use(settings, audio.parse_pw_top(PW_TOP)), (64, 48000))

    def test_only_dropouts_during_the_test_are_counted(self):
        before = audio.parse_pw_top(PW_TOP)
        after = [dict(row) for row in before]
        after[1]["errors"] += 3
        self.assertEqual(audio.new_dropouts(before, after), [{"name": "alsa_output.pci-0000_00_1f.3", "count": 3}])

    def test_dropouts_are_unknown_unless_both_readings_worked(self):
        rows = audio.parse_pw_top(PW_TOP)
        self.assertEqual(audio.dropouts_between([], rows), ([], None))
        self.assertEqual(audio.dropouts_between(rows, []), ([], None))
        self.assertEqual(audio.dropouts_between(rows, rows), ([], 0))

    def test_alsa_period_of_an_open_stream(self):
        text = "access: MMAP_INTERLEAVED\nchannels: 2\nrate: 48000 (48000/1)\nperiod_size: 1024\nbuffer_size: 32768\n"
        self.assertEqual(audio.parse_hw_params(text), {"rate": 48000, "period": 1024, "buffer": 32768})
        self.assertIsNone(audio.parse_hw_params("closed\n"))


class Advice(unittest.TestCase):
    def advise(self, **changes):
        facts = {"period_us": 2667, "quantum": 128, "xruns": 0, "worst_wake_us": 40, "longest_dpc": None,
                 "governor": "performance", "dawmode": "on"}
        facts.update(changes)
        return " ".join(audio.advise(facts))

    def test_a_healthy_machine_is_left_alone(self):
        self.assertIn("Nothing needs changing", self.advise())

    def test_dropouts_call_for_a_larger_buffer(self):
        self.assertIn("clock.force-quantum 256", self.advise(xruns=2))

    def test_the_suggested_buffer_is_never_smaller_than_the_one_in_use(self):
        self.assertIn("clock.force-quantum 2048", self.advise(xruns=2, quantum=1024))
        text = self.advise(xruns=19, quantum=2048)
        self.assertNotIn("force-quantum", text)
        self.assertIn("already 2048 frames", text)

    def test_a_slow_wifi_dpc_names_the_network(self):
        text = self.advise(longest_dpc={"us": 2000, "name": "iwlwifi:queue_1", "kind": "NET_RX"})
        self.assertIn("Wi-Fi", text)
        self.assertIn("iwlwifi:queue_1", text)

    def test_a_short_dpc_is_not_a_reason_to_change_anything(self):
        self.assertIn("Nothing needs changing",
                      self.advise(longest_dpc={"us": 90, "name": "iwlwifi", "kind": "NET_RX"}))


class Page(unittest.TestCase):
    def test_the_page_names_the_top_thread_and_escapes_names(self):
        row = {"tid": 7, "pid": 7, "thread": "<script>x</script>", "process": "evil&co", "own": False,
               "count": 9, "total_us": 90.0, "max_us": 20.0, "kinds": {"TIMER": 9}}
        data = report()
        data["dpc"] = dict(data["dpc"], total=12, threads=[row], top=row)
        page = report_html.render(data)
        self.assertIn("Highest DPC count", page)
        self.assertIn("&lt;script&gt;x&lt;/script&gt;", page)
        self.assertNotIn("<script>x", page)
        self.assertIn("evil&amp;co", page)
        for stage in ("Hardware interrupt", "ISR", "DPC", "App thread", "Audio buffer"):
            self.assertIn(stage, page)

    def test_unknown_dropouts_are_not_reported_as_none(self):
        data = report()
        data["audio"] = dict(data["audio"], xruns=None)
        page = report_html.render(data)
        self.assertIn("PipeWire did not answer", page)
        self.assertNotIn("No dropouts were reported", page)

    def test_the_busiest_driver_is_named_rather_than_the_timer(self):
        source = {"name": "irq/45-snd_hda_intel", "count": 40, "total_us": 400.0, "max_us": 30.0,
                  "max_kind": "TASKLET", "kinds": {"TASKLET": 40}, "driver": True}
        timer = dict(source, name="timer or processor interrupt", count=900, driver=False)
        kworker = dict(source, name="kworker/u8:3", count=500, driver=False)
        data = report()
        data["dpc"] = dict(data["dpc"], total=1440, sources=[timer, kworker, source])
        self.assertRegex(report_html.render(data), r"Busiest driver(.|\n){0,80}irq/45-snd_hda_intel")
        data["dpc"] = dict(data["dpc"], sources=[timer, kworker])
        self.assertNotIn("Busiest driver", report_html.render(data))

    def test_without_root_the_page_says_why_there_are_no_counts(self):
        self.assertIn("run with sudo", report_html.render(report(dpc={"error": "run with sudo to count DPCs"})))

    def test_a_saved_report_can_be_turned_into_a_page_without_root(self):
        with tempfile.TemporaryDirectory() as folder:
            source, page = os.path.join(folder, "r.json"), os.path.join(folder, "r.html")
            with open(source, "w") as f:
                json.dump(report(), f)
            subprocess.run([sys.executable, os.path.join(HERE, "latency_check.py"), "--render", source,
                            "--html", page], check=True, capture_output=True, timeout=60)
            with open(page) as f:
                self.assertIn("2.67 ms", f.read())


if __name__ == "__main__":
    unittest.main()
