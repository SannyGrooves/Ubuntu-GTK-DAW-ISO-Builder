import os
import sys
import unittest

sys.path.insert(0, os.path.join(os.path.dirname(__file__), ".."))
import latency_check  # noqa: E402

INTERRUPTS = """\
           CPU0       CPU1
  1:          9          0   IO-APIC   1-edge      i8042
 24:        100         30   PCI-MSIX-0000:00:04.0   0-edge      xhci_hcd
LOC:       5000       4000   Local timer interrupts
ERR:          0
"""
INTERRUPTS_LATER = """\
           CPU0       CPU1
  1:          9          0   IO-APIC   1-edge      i8042
 24:        300         30   PCI-MSIX-0000:00:04.0   0-edge      xhci_hcd
LOC:       7000       6000   Local timer interrupts
ERR:          0
"""
SOFTIRQS = """\
                    CPU0       CPU1
          HI:          1          0
       TIMER:       1000       2000
         RCU:      30000      30000
"""
CYCLICTEST = """\
# /dev/cpu_dma_latency set to 0us
T: 0 ( 1201) P:95 I:200 C:  50000 Min:      2 Act:    5 Avg:    4 Max:      31
T: 1 ( 1202) P:95 I:700 C:  14285 Min:      3 Act:    4 Avg:    6 Max:    1204
"""


class Counting(unittest.TestCase):
    def test_counts_per_source_and_core(self):
        counts = latency_check.parse_counts(INTERRUPTS)
        self.assertEqual(counts["24 xhci_hcd"], [100, 30])
        self.assertEqual(counts["LOC Local timer interrupts"], [5000, 4000])
        self.assertEqual(latency_check.parse_counts(SOFTIRQS)["RCU"], [30000, 30000])

    def test_rates_between_two_readings_busiest_first(self):
        rows = latency_check.rates(
            latency_check.parse_counts(INTERRUPTS), latency_check.parse_counts(INTERRUPTS_LATER), 2.0
        )
        self.assertEqual(
            rows,
            [("LOC Local timer interrupts", 2000.0, [1000.0, 1000.0]), ("24 xhci_hcd", 100.0, [100.0, 0.0])],
        )


class WakeUps(unittest.TestCase):
    def test_reads_the_cyclictest_summary(self):
        self.assertEqual(latency_check.parse_cyclictest(CYCLICTEST), [(0, 2, 4, 31), (1, 3, 6, 1204)])

    def test_judges_the_worst_wake_up_against_the_audio_buffer(self):
        # 64 samples at 48 kHz last 1333 microseconds.
        self.assertEqual(latency_check.verdict(31, 64, 48000), "fine")
        self.assertEqual(latency_check.verdict(800, 64, 48000), "tight")
        self.assertEqual(latency_check.verdict(1400, 64, 48000), "too slow")


if __name__ == "__main__":
    unittest.main()
