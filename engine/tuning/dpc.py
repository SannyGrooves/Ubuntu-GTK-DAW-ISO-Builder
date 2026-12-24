"""Count DPCs and find which thread and which device they belong to.

Linux has no DPCs. The closest thing is a softirq: work that an interrupt handler (the ISR)
queues so that it runs a moment later. The kernel reports each one through its tracing
interface, with the thread it ran in and how long it took.
"""
import collections
import os
import re
import select
import time

TIMER_SOURCE = "timer or processor interrupt"
EARLIER_SOURCE = "queued before the measurement"

TRACEFS = "/sys/kernel/tracing"
EVENTS = ("irq_handler_entry", "irq_handler_exit", "softirq_entry", "softirq_exit", "softirq_raise")

# "  irq/24-xhci_hcd-153  [000] d.h1.  100.000100: softirq_raise: vec=6 [action=TASKLET]"
LINE = re.compile(
    r"^\s*(?P<comm>.+)-(?P<tid>\d+)\s+(?:\(\s*[\d-]+\)\s+)?\[(?P<cpu>\d+)\]\s+(?P<flags>\S{3,6})\s+"
    r"(?P<time>\d+\.\d+):\s+(?P<event>\w+):\s+(?P<rest>.*)$"
)
VECTOR = re.compile(r"\[action=(\w+)\]")
IRQ = re.compile(r"irq=(\d+)(?:\s+name=(.+))?")


class Tally:
    """How often something happened and how long it took."""

    def __init__(self):
        self.count = 0
        self.total_us = 0.0
        self.max_us = 0.0
        self.max_kind = None
        self.kinds = collections.Counter()

    def add(self, kind):
        self.count += 1
        self.kinds[kind] += 1

    def took(self, seconds, kind):
        micros = seconds * 1_000_000
        self.total_us += micros
        if micros >= self.max_us:
            self.max_us, self.max_kind = micros, kind

    def row(self, **names):
        return dict(names, count=self.count, total_us=round(self.total_us, 1),
                    max_us=round(self.max_us, 1), max_kind=self.max_kind, kinds=dict(self.kinds.most_common()))


def busiest_first(rows):
    return sorted(rows, key=lambda row: (-row["count"], -row["total_us"]))


def nobody(tid, comm):
    return {"pid": tid, "process": comm, "own": False}


class Analyzer:
    """Feed it trace lines, then ask for the result."""

    def __init__(self, resolve=nobody):
        self.resolve = resolve
        self.threads = collections.defaultdict(Tally)
        self.sources = collections.defaultdict(Tally)
        self.devices = collections.defaultdict(Tally)
        self.kinds = collections.defaultdict(Tally)
        self.drivers = set()  # the causes that are drivers, not ordinary threads
        self.idle = Tally()
        self.info = {}  # thread id -> name and process, looked up while the thread still exists
        self.handler = {}  # core -> (irq, device, start) of the interrupt handler now running
        self.queued = {}  # (core, kind) -> who queued the DPC that is waiting
        self.running = {}  # (core, thread id) -> (kind, start, source)

    def feed(self, line):
        match = LINE.match(line)
        if not match:
            return
        comm, tid, core = match["comm"], int(match["tid"]), int(match["cpu"])
        when, event, rest = float(match["time"]), match["event"], match["rest"]

        if event.startswith("irq_handler"):
            irq = IRQ.search(rest)
            if not irq:
                return
            if event == "irq_handler_entry":
                self.handler[core] = (irq[1], (irq[2] or f"irq {irq[1]}").strip(), when)
            elif core in self.handler and self.handler[core][0] == irq[1]:
                _, device, start = self.handler.pop(core)
                self.devices[device].add("interrupt")
                self.devices[device].took(when - start, "interrupt")
            return

        vector = VECTOR.search(rest)
        if not vector:
            return
        kind = vector[1]
        if event == "softirq_raise":
            # Inside an interrupt handler the current thread is only the one that was
            # interrupted, so the DPC belongs to the device, or to the timer.
            if tid == 0 or match["flags"][2] in "hHzZ":
                source = self.handler[core][1] if core in self.handler else TIMER_SOURCE
                if core in self.handler:
                    self.drivers.add(source)
            else:
                source = comm
                if comm.startswith("irq/"):  # a driver's own interrupt thread
                    self.drivers.add(source)
            self.queued.setdefault((core, kind), source)
        elif event == "softirq_entry":
            source = self.queued.pop((core, kind), EARLIER_SOURCE)
            self.running[(core, tid)] = (kind, when, source)
            self.sources[source].add(kind)
            self.kinds[kind].add(kind)
            if tid == 0:
                self.idle.add(kind)
            else:
                if tid not in self.info:
                    self.info[tid] = dict(self.resolve(tid, comm), thread=comm)
                self.threads[tid].add(kind)
        elif event == "softirq_exit":
            started = self.running.pop((core, tid), None)
            if not started or started[0] != kind:
                return
            seconds = when - started[1]
            self.sources[started[2]].took(seconds, kind)
            self.kinds[kind].took(seconds, kind)
            (self.idle if tid == 0 else self.threads[tid]).took(seconds, kind)

    def result(self):
        threads = busiest_first(
            tally.row(tid=tid, thread=self.info[tid]["thread"], pid=self.info[tid]["pid"],
                      process=self.info[tid]["process"], own=self.info[tid]["own"])
            for tid, tally in self.threads.items()
        )
        return {
            "total": sum(tally.count for tally in self.kinds.values()),
            "threads": threads,
            "top": next((row for row in threads if not row["own"]), None),
            "idle": self.idle.row(),
            "sources": busiest_first(t.row(name=name, driver=name in self.drivers) for name, t in self.sources.items()),
            "kinds": busiest_first(t.row(name=name) for name, t in self.kinds.items()),
            "devices": busiest_first(t.row(name=name) for name, t in self.devices.items()),
        }


def read_text(path):
    try:
        with open(path) as f:
            return f.read()
    except OSError:
        return ""


def process_of(tid, comm, me=None):
    """The process a thread belongs to, and whether it is part of this check."""
    me = me or os.getpid()
    fields = dict(line.split(":\t", 1) for line in read_text(f"/proc/{tid}/status").splitlines() if ":\t" in line)
    pid = int(fields.get("Tgid", tid))
    parent = int(fields.get("PPid", 0))
    name = read_text(f"/proc/{pid}/comm").strip() or comm
    return {"pid": pid, "process": name, "own": me in (pid, parent)}


class Tracer:
    """A private tracing buffer, so that other users of tracing are not disturbed."""

    def __init__(self, root=TRACEFS):
        self.path = os.path.join(root, "instances", f"latency-check-{os.getpid()}")
        self.lost = 0

    def _write(self, name, value):
        with open(os.path.join(self.path, name), "w") as f:
            f.write(value)

    def __enter__(self):
        self.remove_leftovers()
        os.mkdir(self.path)
        try:
            self._write("buffer_size_kb", "4096")
            self._write("tracing_on", "0")
            for event in EVENTS:
                self._write(f"events/irq/{event}/enable", "1")
        except OSError:
            os.rmdir(self.path)
            raise
        return self

    def remove_leftovers(self):
        """Buffers of checks that were killed before they could clean up."""
        folder = os.path.dirname(self.path)
        for name in os.listdir(folder):
            owner = re.fullmatch(r"latency-check-(\d+)", name)
            if owner and not os.path.exists(f"/proc/{owner[1]}"):
                os.rmdir(os.path.join(folder, name))

    def __exit__(self, *error):
        try:
            self._write("tracing_on", "0")
        finally:
            os.rmdir(self.path)  # also switches the events off and frees the buffer

    def capture(self, seconds, analyzer):
        pipe = os.open(os.path.join(self.path, "trace_pipe"), os.O_RDONLY | os.O_NONBLOCK)
        rest = b""

        def drain(until):
            nonlocal rest
            # Under heavy load there is always more to read, so also watch the clock.
            while time.monotonic() < until and select.select([pipe], [], [], 0)[0]:
                try:
                    block = os.read(pipe, 1 << 20)
                except BlockingIOError:
                    return
                if not block:
                    return
                *lines, rest = (rest + block).split(b"\n")
                for line in lines:
                    analyzer.feed(line.decode(errors="replace"))

        try:
            self._write("tracing_on", "1")
            end = time.monotonic() + seconds
            while time.monotonic() < end:
                time.sleep(min(0.2, max(0.0, end - time.monotonic())))
                drain(end)
            self._write("tracing_on", "0")
            drain(time.monotonic() + 5)  # what is still in the buffer
        finally:
            os.close(pipe)
        # Events the kernel had to throw away because the buffer was full.
        for name in os.listdir(os.path.join(self.path, "per_cpu")):
            stats = read_text(os.path.join(self.path, "per_cpu", name, "stats"))
            self.lost += sum(int(n) for n in re.findall(r"(?:overrun|dropped events): (\d+)", stats))
