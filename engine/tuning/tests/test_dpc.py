"""DPC (softirq) analysis. The trace lines follow the kernel's own output."""
import os
import sys
import tempfile
import threading
import time
import unittest

sys.path.insert(0, os.path.join(os.path.dirname(__file__), ".."))
import dpc  # noqa: E402

USB_THREAD = """
 irq/24-xhci_hcd-153     [000] .....   100.000100: softirq_raise: vec=6 [action=TASKLET]
 irq/24-xhci_hcd-153     [000] ..s..   100.000110: softirq_entry: vec=6 [action=TASKLET]
 irq/24-xhci_hcd-153     [000] ..s..   100.000150: softirq_exit: vec=6 [action=TASKLET]
"""

DEVICE_WHILE_IDLE = """
          <idle>-0       [001] d.h1.   200.000000: irq_handler_entry: irq=36 name=virtio1-req.0
          <idle>-0       [001] d.h2.   200.000001: softirq_raise: vec=4 [action=BLOCK]
          <idle>-0       [001] d.h1.   200.000002: irq_handler_exit: irq=36 ret=handled
          <idle>-0       [001] ..s1.   200.000003: softirq_entry: vec=4 [action=BLOCK]
          <idle>-0       [001] ..s1.   200.000010: softirq_exit: vec=4 [action=BLOCK]
"""

TIMER_DURING_BASH = """
            bash-508     [001] d.h..    73.188397: softirq_raise: vec=1 [action=TIMER]
            bash-508     [001] ..s..    73.188407: softirq_entry: vec=1 [action=TIMER]
            bash-508     [001] ..s..    73.188410: softirq_exit: vec=1 [action=TIMER]
"""


def analyse(text, **options):
    analyzer = dpc.Analyzer(**options)
    for line in text.strip("\n").splitlines():
        analyzer.feed(line)
    return analyzer.result()


class Attribution(unittest.TestCase):
    def test_a_dpc_is_counted_and_timed_for_the_thread_it_ran_in(self):
        result = analyse(USB_THREAD)
        self.assertEqual(result["total"], 1)
        row = result["threads"][0]
        self.assertEqual((row["tid"], row["thread"], row["count"]), (153, "irq/24-xhci_hcd", 1))
        self.assertAlmostEqual(row["total_us"], 40, delta=0.5)
        self.assertAlmostEqual(row["max_us"], 40, delta=0.5)
        self.assertEqual(row["kinds"], {"TASKLET": 1})
        self.assertEqual(result["sources"][0]["name"], "irq/24-xhci_hcd")

    def test_a_dpc_queued_by_a_device_interrupt_is_charged_to_the_device(self):
        result = analyse(DEVICE_WHILE_IDLE)
        self.assertEqual(result["sources"][0]["name"], "virtio1-req.0")
        device = result["devices"][0]
        self.assertEqual((device["name"], device["count"]), ("virtio1-req.0", 1))
        self.assertAlmostEqual(device["max_us"], 2, delta=0.5)

    def test_the_idle_processor_is_not_listed_as_a_thread(self):
        result = analyse(DEVICE_WHILE_IDLE)
        self.assertEqual(result["threads"], [])
        self.assertEqual(result["idle"]["count"], 1)
        self.assertIsNone(result["top"])

    def test_the_interrupted_thread_is_not_blamed_for_queuing_a_timer_dpc(self):
        result = analyse(TIMER_DURING_BASH)
        self.assertEqual(result["sources"][0]["name"], dpc.TIMER_SOURCE)
        self.assertEqual(result["threads"][0]["thread"], "bash")

    def test_causes_that_are_drivers_are_marked(self):
        kworker = """
             kworker/u8:3-91     [000] ..s..   300.000000: softirq_raise: vec=1 [action=TIMER]
             kworker/u8:3-91     [000] ..s..   300.000001: softirq_entry: vec=1 [action=TIMER]
        """
        result = analyse(DEVICE_WHILE_IDLE + USB_THREAD + kworker + TIMER_DURING_BASH)
        marked = {row["name"]: row["driver"] for row in result["sources"]}
        self.assertEqual(marked, {"virtio1-req.0": True, "irq/24-xhci_hcd": True,
                                  "kworker/u8:3": False, dpc.TIMER_SOURCE: False})

    def test_the_idle_processor_is_never_named_as_the_cause(self):
        result = analyse("""
          <idle>-0       [000] .N...    3.000000: softirq_raise: vec=4 [action=BLOCK]
          <idle>-0       [000] ..s..    3.000001: softirq_entry: vec=4 [action=BLOCK]
        """)
        self.assertEqual(result["sources"][0]["name"], dpc.TIMER_SOURCE)

    def test_cores_are_kept_apart(self):
        result = analyse("""
               a-10      [000] ..s..    1.000000: softirq_entry: vec=3 [action=NET_RX]
               b-20      [001] ..s..    1.000005: softirq_entry: vec=3 [action=NET_RX]
               a-10      [000] ..s..    1.000100: softirq_exit: vec=3 [action=NET_RX]
               b-20      [001] ..s..    1.000025: softirq_exit: vec=3 [action=NET_RX]
        """)
        longest = {row["thread"]: round(row["max_us"]) for row in result["threads"]}
        self.assertEqual(longest, {"a": 100, "b": 20})

    def test_names_with_spaces_and_dashes_survive(self):
        result = analyse("    Web Content-gpu-4321    [000] ..s..    1.0: softirq_entry: vec=7 [action=SCHED]\n"
                         .replace(" 1.0:", " 1.000000:"))
        self.assertEqual((result["threads"][0]["thread"], result["threads"][0]["tid"]), ("Web Content-gpu", 4321))

    def test_a_dpc_queued_before_the_measurement_has_no_known_source(self):
        result = analyse("  bash-508  [001] ..s..  5.000000: softirq_entry: vec=1 [action=TIMER]")
        self.assertEqual(result["sources"][0]["name"], dpc.EARLIER_SOURCE)


class Ranking(unittest.TestCase):
    def test_the_busiest_thread_comes_first_and_the_checker_itself_is_never_the_top(self):
        def resolve(tid, comm):
            return {"pid": tid, "process": comm, "own": comm == "checker"}

        lines = []
        for number, (name, tid, times) in enumerate((("checker", 1, 3), ("reaper", 2, 2), ("bash", 3, 1))):
            for i in range(times):
                lines.append(f"  {name}-{tid}  [000] ..s..  {number}.{i}00000: softirq_entry: vec=1 [action=TIMER]")
                lines.append(f"  {name}-{tid}  [000] ..s..  {number}.{i}00010: softirq_exit: vec=1 [action=TIMER]")
        result = analyse("\n".join(lines), resolve=resolve)
        self.assertEqual([row["thread"] for row in result["threads"]], ["checker", "reaper", "bash"])
        self.assertEqual(result["top"]["thread"], "reaper")


class Capture(unittest.TestCase):
    def test_capture_ends_on_time_even_when_events_never_stop(self):
        with tempfile.TemporaryDirectory() as folder:
            pipe, switch = os.path.join(folder, "trace_pipe"), os.path.join(folder, "tracing_on")
            os.mkfifo(pipe)
            os.mkdir(os.path.join(folder, "per_cpu"))
            with open(switch, "w") as f:
                f.write("0")

            def kernel():  # writes events for as long as tracing is on, at most 4 seconds
                line = b"  a-10  [000] ..s..  1.000000: softirq_entry: vec=1 [action=TIMER]\n"
                try:
                    with open(pipe, "wb", buffering=0) as out:
                        end = time.monotonic() + 4
                        while time.monotonic() < end:
                            out.write(line * 200)
                            with open(switch) as f:
                                if f.read() == "0" and time.monotonic() > end - 3.8:
                                    return
                except BrokenPipeError:
                    pass

            class Slow:
                def feed(self, line):
                    time.sleep(0.0002)

            writer = threading.Thread(target=kernel)
            writer.start()
            tracer = dpc.Tracer(root=folder)
            tracer.path = folder
            started = time.monotonic()
            tracer.capture(0.3, Slow())
            took = time.monotonic() - started
            writer.join()
            self.assertLess(took, 2.0)


if __name__ == "__main__":
    unittest.main()
