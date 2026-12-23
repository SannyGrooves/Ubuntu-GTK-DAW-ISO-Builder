import os
import shutil
import struct
import sys
import tempfile
import unittest

sys.path.insert(0, os.path.join(os.path.dirname(__file__), ".."))
import dawmode  # noqa: E402

FIFO = os.SCHED_FIFO


class FakeSystem(unittest.TestCase):
    """A small /proc, /sys and /dev in a temporary folder."""

    def setUp(self):
        self.root = tempfile.mkdtemp()
        self.addCleanup(shutil.rmtree, self.root)
        os.makedirs(os.path.join(self.root, "proc"))

    def write(self, path, text):
        full = os.path.join(self.root, path)
        os.makedirs(os.path.dirname(full), exist_ok=True)
        with open(full, "w") as f:
            f.write(text)

    def read(self, path):
        with open(os.path.join(self.root, path)) as f:
            return f.read().strip()

    def process(self, pid, comm, *argv):
        # Linux cuts program names to 15 characters, but shows kernel threads in full.
        name = comm if comm.startswith(("irq/", "kworker/")) else comm[:15]
        self.write(f"proc/{pid}/comm", name + "\n")
        self.write(f"proc/{pid}/cmdline", "".join(a + "\0" for a in argv))

    def end_process(self, pid):
        shutil.rmtree(os.path.join(self.root, "proc", str(pid)))

    def names(self, extra=()):
        return sorted(name for _, name in dawmode.find_daws(os.path.join(self.root, "proc"), extra))


class Detection(FakeSystem):
    def test_native_reaper(self):
        self.process(10, "reaper", "/nix/store/abc-reaper-7/opt/REAPER/reaper")
        self.assertEqual(self.names(), ["REAPER"])

    def test_reaper_behind_a_nix_wrapper(self):
        self.process(10, ".reaper-wrapped", "/nix/store/abc-reaper-7/bin/reaper")
        self.assertEqual(self.names(), ["REAPER"])

    def test_windows_daws_under_wine(self):
        self.process(11, "FL64.exe", r"C:\Program Files\Image-Line\FL Studio 2025\FL64.exe")
        self.process(12, "Ableton Live 12", r"C:\ProgramData\Ableton\Live 12 Suite\Program\Ableton Live 12 Suite.exe")
        self.process(13, "Cubase15.exe", r"C:\Program Files\Steinberg\Cubase 15\Cubase15.exe")
        self.process(14, "Nuendo14.exe", "Z:\\opt\\Nuendo14.exe", "project.npr")
        self.assertEqual(self.names(), ["Ableton Live", "Cubase", "FL Studio", "Nuendo"])

    def test_windows_daw_started_from_a_linux_path(self):
        self.process(15, "reaper.exe", "/home/u/.wine/drive_c/REAPER/reaper.exe")
        self.process(16, "FL.exe", "/mnt/music/FL.exe")
        self.assertEqual(self.names(), ["FL Studio", "REAPER"])

    def test_ardour(self):
        self.process(17, "ardour-9.2.0", "/nix/store/abc-ardour-9.2/lib/ardour9/ardour-9.2.0")
        self.assertEqual(self.names(), ["Ardour"])

    def test_other_programs_are_not_daws(self):
        self.process(20, "wineserver", "/nix/store/abc-wine/bin/wineserver")
        self.process(21, "FL64Installer.e", r"C:\Downloads\FL64Installer.exe")
        self.process(22, "vim", "vim", "/home/u/reaper")
        self.process(23, "reaper", "/home/u/.local/share/Steam/ubuntu12_32/reaper", "SteamLaunch")
        self.process(24, "kworker/0:1")
        os.makedirs(os.path.join(self.root, "proc", "25"))  # ended while being read
        self.write("proc/uptime", "1 1\n")
        self.assertEqual(self.names(), [])

    def test_extra_names_from_the_settings(self):
        self.process(30, "bitwig-studio", "/opt/bitwig-studio/bitwig-studio")
        self.assertEqual(self.names(), [])
        self.assertEqual(self.names(extra=["bitwig-studio"]), ["bitwig-studio"])


class FakeScheduler:
    def __init__(self, threads):
        self.threads = dict(threads)

    def get(self, tid):
        return self.threads[tid]

    def set(self, tid, policy, priority):
        self.threads[tid] = (policy, priority)


class TuningBase(FakeSystem):
    def setUp(self):
        super().setUp()
        for cpu in (0, 1):
            self.write(f"sys/devices/system/cpu/cpu{cpu}/cpufreq/scaling_governor", "powersave\n")
            self.write(f"sys/devices/system/cpu/cpu{cpu}/cpufreq/energy_performance_preference", "balance_performance\n")
        self.write("proc/sys/kernel/nmi_watchdog", "1\n")
        self.write("dev/cpu_dma_latency", "")
        self.process(40, "irq/31-snd_hda_intel:card0")
        self.process(41, "irq/24-xhci_hcd")
        self.process(42, "irq/33-iwlwifi")
        self.sched = FakeScheduler({40: (FIFO, 50), 41: (FIFO, 50), 42: (FIFO, 50)})
        self.tuner = dawmode.Tuner(self.root, self.sched)
        self.addCleanup(self.tuner.restore)

    def governors(self):
        return [self.read(f"sys/devices/system/cpu/cpu{c}/cpufreq/scaling_governor") for c in (0, 1)]

    def preferences(self):
        return [self.read(f"sys/devices/system/cpu/cpu{c}/cpufreq/energy_performance_preference") for c in (0, 1)]

    def latency_file_is_open(self):
        target = os.path.join(self.root, "dev/cpu_dma_latency")
        links = []
        for fd in os.listdir("/proc/self/fd"):
            try:
                links.append(os.readlink(f"/proc/self/fd/{fd}"))
            except OSError:
                pass
        return target in links


class Tuning(TuningBase):
    def test_every_core_runs_at_performance_and_goes_back(self):
        self.tuner.apply()
        self.assertEqual(self.governors(), ["performance", "performance"])
        self.assertEqual(self.preferences(), ["performance", "performance"])
        self.tuner.restore()
        self.assertEqual(self.governors(), ["powersave", "powersave"])
        self.assertEqual(self.preferences(), ["balance_performance", "balance_performance"])

    def test_deep_sleep_is_blocked_only_while_active(self):
        self.tuner.apply()
        with open(os.path.join(self.root, "dev/cpu_dma_latency"), "rb") as f:
            self.assertEqual(f.read(), struct.pack("i", 10))
        self.assertTrue(self.latency_file_is_open())
        self.tuner.restore()
        self.assertFalse(self.latency_file_is_open())

    def test_sound_and_usb_interrupts_go_above_the_audio_threads(self):
        self.tuner.apply()
        self.assertEqual(self.sched.threads, {40: (FIFO, 90), 41: (FIFO, 90), 42: (FIFO, 50)})
        self.tuner.restore()
        self.assertEqual(self.sched.threads, {40: (FIFO, 50), 41: (FIFO, 50), 42: (FIFO, 50)})

    def test_watchdog_interrupt_is_paused(self):
        self.tuner.apply()
        self.assertEqual(self.read("proc/sys/kernel/nmi_watchdog"), "0")
        self.tuner.restore()
        self.assertEqual(self.read("proc/sys/kernel/nmi_watchdog"), "1")

    def test_applying_again_keeps_the_original_values(self):
        self.tuner.apply()
        self.tuner.apply()
        self.tuner.restore()
        self.assertEqual(self.governors(), ["powersave", "powersave"])
        self.assertEqual(self.sched.threads[40], (FIFO, 50))

    def test_applying_again_repairs_outside_changes(self):
        self.tuner.apply()
        self.write("sys/devices/system/cpu/cpu1/cpufreq/scaling_governor", "powersave\n")
        self.process(43, "irq/40-snd_usb_audio")  # an interface plugged in later
        self.sched.threads[43] = (FIFO, 50)
        self.tuner.apply()
        self.assertEqual(self.governors(), ["performance", "performance"])
        self.assertEqual(self.sched.threads[43], (FIFO, 90))

    def test_works_without_cpu_frequency_control(self):
        shutil.rmtree(os.path.join(self.root, "sys"))
        os.remove(os.path.join(self.root, "proc/sys/kernel/nmi_watchdog"))
        self.tuner.apply()
        self.tuner.restore()

    def test_reports_what_it_changed(self):
        changed = self.tuner.apply()
        self.assertEqual(changed["cores"], 2)
        self.assertEqual(changed["interrupts"], ["irq/24-xhci_hcd", "irq/31-snd_hda_intel:card0"])
        self.assertTrue(changed["sleep_states_limited"])


class Control(TuningBase):
    def setUp(self):
        super().setUp()
        self.run_dir = os.path.join(self.root, "run")
        os.makedirs(self.run_dir)
        self.controller = dawmode.Controller(self.tuner, os.path.join(self.root, "proc"), self.run_dir)

    def override(self, value):
        self.write("run/override", value + "\n")

    def test_follows_the_daw(self):
        self.assertFalse(self.controller.step()["active"])
        self.process(50, "reaper", "/opt/REAPER/reaper")
        status = self.controller.step()
        self.assertTrue(status["active"])
        self.assertEqual(status["daws"], ["REAPER"])
        self.assertEqual(self.governors(), ["performance", "performance"])
        self.end_process(50)
        self.assertFalse(self.controller.step()["active"])
        self.assertEqual(self.governors(), ["powersave", "powersave"])

    def test_always_on_needs_no_daw_but_can_be_switched_off(self):
        self.controller.always = True
        self.assertTrue(self.controller.step()["active"])
        self.override("off")
        self.assertFalse(self.controller.step()["active"])
        self.override("auto")
        self.assertTrue(self.controller.step()["active"])

    def test_can_be_forced_on_and_off(self):
        self.override("on")
        self.assertTrue(self.controller.step()["active"])
        self.process(50, "reaper", "/opt/REAPER/reaper")
        self.override("off")
        self.assertFalse(self.controller.step()["active"])
        self.override("auto")
        self.assertTrue(self.controller.step()["active"])

    def test_writes_its_status(self):
        self.process(50, "reaper", "/opt/REAPER/reaper")
        self.controller.step()
        status = dawmode.read_status(self.run_dir)
        self.assertEqual((status["active"], status["daws"], status["mode"]), (True, ["REAPER"], "auto"))


if __name__ == "__main__":
    unittest.main()
