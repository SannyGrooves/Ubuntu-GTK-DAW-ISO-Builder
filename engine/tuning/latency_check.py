#!/usr/bin/env python3
"""Check audio latency, count DPCs and show which thread gets the most.

Usage: latency-check [--seconds N] [--html FILE] [--json FILE]
       latency-check --render report.json --html FILE

With sudo it also counts DPCs per thread and times wake-ups.
"""
import argparse
import glob
import json
import os
import re
import resource
import shutil
import signal
import subprocess
import sys
import time

import audio_latency
import dpc
import report_html


def parse_counts(text):
    """Read /proc/interrupts or /proc/softirqs into {source: [count per core]}."""
    lines = text.splitlines()
    cores = len(lines[0].split()) if lines else 0
    counts = {}
    for line in lines[1:]:
        label, _, rest = line.partition(":")
        fields = rest.split()
        values = []
        for field in fields[:cores]:
            if not field.isdigit():
                break
            values.append(int(field))
        if len(values) != cores:
            continue  # totals such as ERR have one column only
        label = label.strip()
        description = rest.split(None, cores)[cores:]
        if description:
            name = description[0].strip()
            if label.isdigit():  # "IO-APIC   1-edge      i8042": the device is the last part
                name = re.split(r"\s{2,}", name)[-1]
            label = f"{label} {name}"
        counts[label] = values
    return counts


def rates(before, after, seconds):
    """Events per second between two readings, busiest source first."""
    rows = []
    for source, values in after.items():
        old = before.get(source, [0] * len(values))
        per_core = [(new - was) / seconds for new, was in zip(values, old)]
        total = sum(per_core)
        if total > 0:
            rows.append((source, total, per_core))
    return sorted(rows, key=lambda row: -row[1])


def parse_cyclictest(text):
    """Return (core, minimum, average, maximum) in microseconds."""
    pattern = re.compile(r"T:\s*(\d+).*Min:\s*(\d+).*Avg:\s*(\d+).*Max:\s*(\d+)")
    return [tuple(int(g) for g in m.groups()) for m in map(pattern.match, text.splitlines()) if m]


def verdict(worst_us, buffer, rate):
    period_us = buffer / rate * 1_000_000
    if worst_us >= period_us:
        return "too slow"
    return "tight" if worst_us >= period_us / 2 else "fine"


def read(path, default="not available"):
    try:
        with open(path) as f:
            return f.read().strip()
    except OSError:
        return default


def run(command):
    if not shutil.which(command[0]):
        return ""
    return subprocess.run(command, capture_output=True, text=True, check=False).stdout


def limit(kind):
    value = resource.getrlimit(kind)[0]
    return "unlimited" if value == resource.RLIM_INFINITY else str(value)


def progress(text):
    print(text, file=sys.stderr, flush=True)


def settings():
    words = read("/proc/cmdline", "").split()
    active = re.search(r'"active": (true|false)', run(["daw-mode", "status"]))
    return {
        "release": os.uname().release,
        "boot": " ".join(w for w in words if w.startswith(("preempt", "threadirqs", "rcu", "nohz"))),
        "governor": read("/sys/devices/system/cpu/cpu0/cpufreq/scaling_governor"),
        "preference": read("/sys/devices/system/cpu/cpu0/cpufreq/energy_performance_preference"),
        "dawmode": {"true": "on", "false": "off"}.get(active.group(1)) if active else None,
    }


def sound_interrupt_threads():
    threads = []
    for path in glob.glob("/proc/[0-9]*"):
        name = read(path + "/comm", "")
        if re.match(r"irq/\d+-(.*snd|xhci|ehci|ohci|uhci|sof-|AudioDSP|firewire)", name):
            try:
                threads.append({"name": name, "priority": os.sched_getparam(int(path[6:])).sched_priority})
            except OSError:
                pass
    return threads


def pipewire_rows():
    return audio_latency.parse_pw_top(audio_latency.as_desktop_user(["pw-top", "-b", "-n", "2"]))


def count_dpcs(seconds):
    """DPCs per thread and interrupt and softirq rates, over the same stretch of time."""
    sources = ("/proc/interrupts", "/proc/softirqs")
    before = [parse_counts(read(p, "")) for p in sources]
    started = time.monotonic()
    result = {"error": "run with sudo to count DPCs per thread"}
    if os.geteuid() == 0:
        progress(f"Counting DPCs for {seconds} s ...")
        analyzer = dpc.Analyzer(resolve=dpc.process_of)
        try:
            with dpc.Tracer() as tracer:
                tracer.capture(seconds, analyzer)
            result = dict(analyzer.result(), lost=tracer.lost)
        except OSError as error:
            result = {"error": f"the kernel's tracing interface did not work: {error}"}
    else:
        progress(f"Counting interrupts for {seconds} s ...")
    time.sleep(max(0.0, seconds - (time.monotonic() - started)))
    elapsed = time.monotonic() - started
    after = [parse_counts(read(p, "")) for p in sources]
    noise = [[{"name": name, "per_s": round(total, 1), "per_core": [round(v) for v in per_core]}
              for name, total, per_core in rates(was, now, elapsed)] for was, now in zip(before, after)]
    return result, noise


def wakeups(seconds):
    if os.geteuid() != 0:
        return []
    progress(f"Timing wake-ups for {seconds} s ...")
    output = run(["cyclictest", "--mlockall", "--smp", "--priority=95", "--interval=200",
                  "--distance=0", "--quiet", f"--duration={seconds}"])
    return [{"core": core, "average": average, "worst": worst}
            for core, _, average, worst in parse_cyclictest(output)]


def longest_dpc(counted):
    rows = [row for row in counted.get("sources", []) if row["max_us"]]
    if not rows:
        return None
    row = max(rows, key=lambda r: r["max_us"])
    return {"us": row["max_us"], "name": row["name"], "kind": row["max_kind"]}


def collect(seconds):
    now = settings()
    metadata = audio_latency.parse_metadata(audio_latency.as_desktop_user(["pw-metadata", "-n", "settings"]))
    first = pipewire_rows()
    streams = audio_latency.open_streams()
    counted, (interrupts, softirqs) = count_dpcs(seconds)
    timed = wakeups(seconds)
    last = pipewire_rows()

    in_use = audio_latency.buffer_in_use(metadata, last or first)
    quantum, rate = in_use or (128, 48000)
    dropouts, xruns = audio_latency.dropouts_between(first, last)
    longest = longest_dpc(counted)
    worst_wake = max((w["worst"] for w in timed), default=None)
    worst = max(worst_wake or 0, longest["us"] if longest else 0)
    facts = {"period_us": quantum / rate * 1_000_000, "quantum": quantum, "xruns": xruns, "worst_wake_us": worst_wake,
             "longest_dpc": longest, "governor": now["governor"], "dawmode": now["dawmode"]}
    return {
        "when": time.strftime("%Y-%m-%d %H:%M"),
        "seconds": seconds,
        "host": os.uname().nodename,
        "settings": now,
        "audio": {"rate": rate, "quantum": quantum, "buffer_ms": round(quantum / rate * 1000, 2),
                  "assumed": in_use is None, "xruns": xruns, "dropouts": dropouts, "alsa": streams},
        "interrupts_per_s": round(sum(r["per_s"] for r in interrupts)),
        "softirqs_per_s": round(sum(r["per_s"] for r in softirqs)),
        "interrupts": interrupts[:8],
        "softirqs": softirqs[:8],
        "sound_threads": sound_interrupt_threads(),
        "dpc": counted,
        "wakeups": timed,
        "verdict": "too slow" if xruns else verdict(worst, quantum, rate),
        "advice": audio_latency.advise(facts),
    }


def section(title):
    print(f"\n== {title}")


def print_tallies(title, rows):
    section(title)
    for row in rows[:8]:
        print(f"{row['count']:8d}  longest {row['max_us']:6.0f} us  {row['name']}")
    if not rows:
        print("nothing seen")


def print_text(data):
    now, audio, counted = data["settings"], data["audio"], data["dpc"]
    section("Kernel")
    print("release:    ", now["release"])
    print("boot tuning:", now["boot"] or "none")
    print("governor:   ", now["governor"])
    print("preference: ", now["preference"])
    print("DAW mode:   ", now["dawmode"] or "service not running")

    if os.geteuid() != 0:
        section("Your permissions (need: audio group, realtime 95)")
        print("groups:     ", run(["id", "-nG"]).strip())
        print("realtime:   ", limit(resource.RLIMIT_RTPRIO))
        print("nice:       ", limit(resource.RLIMIT_NICE), "(39 means down to -19)")
        print("locked mem: ", limit(resource.RLIMIT_MEMLOCK))

    section("Audio buffer")
    assumed = " (assumed: PipeWire did not answer)" if audio["assumed"] else ""
    print(f"{audio['quantum']} frames at {audio['rate']} Hz = {audio['buffer_ms']} ms{assumed}")
    print("dropouts:   ", "unknown" if audio["xruns"] is None else audio["xruns"])
    for d in audio["dropouts"]:
        print(f"  {d['count']:5d}  {d['name']}")
    for s in audio["alsa"]:
        print(f"  {s['card']} {s['direction']}: period {s['period']}, buffer {s['buffer']}, {s['rate']} Hz")

    section("Sound interrupt threads (priority; DAW mode raises them to 90)")
    for thread in data["sound_threads"]:
        print(f"{thread['priority']:3d}  {thread['name']}")

    for title, rows, total in (("Interrupts", data["interrupts"], data["interrupts_per_s"]),
                               ("Softirqs (the nearest thing to DPCs)", data["softirqs"], data["softirqs_per_s"])):
        section(f"{title} per second, over {data['seconds']} s")
        for row in rows:
            print(f"{row['per_s']:9.0f}  {row['name'][:40]:40}  per core: " + " ".join(map(str, row["per_core"])))
        print(f"{total:9.0f}  all of them")

    if "error" in counted:
        section("DPC counts per thread")
        print(counted["error"])
    else:
        section(f"Threads by DPC count ({counted['total']} DPCs, {counted['idle']['count']} of them on idle cores)")
        print("    DPCs  total ms  longest us     PID     TID  process / thread")
        for row in counted["threads"][:10]:
            own = "  (this checker)" if row["own"] else ""
            print(f"{row['count']:8d}  {row['total_us'] / 1000:8.2f}  {row['max_us']:10.0f}  "
                  f"{row['pid']:6d}  {row['tid']:6d}  {row['process']} / {row['thread']}{own}")
        top = counted["top"]
        print(f"\nHighest DPC count: {top['thread']} (process {top['process']}, thread {top['tid']}), "
              f"{top['count']} DPCs" if top else "\nHighest DPC count: no thread had one")
        print_tallies("What queued the DPCs", counted["sources"])
        print_tallies("Interrupt handlers (ISR) by driver", counted["devices"])
        if counted["lost"]:
            print(f"warning: {counted['lost']} events were lost; the counts are too low")

    section("Wake-up time of a realtime thread on each core")
    if not data["wakeups"]:
        print("run with sudo to measure this" if os.geteuid() != 0 else "cyclictest gave no result")
    for row in data["wakeups"]:
        print(f"core {row['core']:2d}: average {row['average']:5d} us, worst {row['worst']:6d} us")
    if data["wakeups"]:
        worst = max(row["worst"] for row in data["wakeups"])
        for buffer in (64, 128, 256):
            print(f"{buffer:4d} samples at 48 kHz = {buffer / 48:.1f} ms: {verdict(worst, buffer, 48000)}")

    section(f"Result: {data['verdict']} at a {audio['buffer_ms']} ms buffer")
    for line in data["advice"]:
        print("-", line)
    print("Measure while your heaviest project plays; an idle computer looks better than it is.")


def write(path, text):
    with open(path, "w", encoding="utf-8") as f:
        f.write(text)


def main():
    parser = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    parser.add_argument("--seconds", type=int, default=10, help="how long to measure (default 10)")
    parser.add_argument("--html", metavar="FILE", help="also write the report as a web page")
    parser.add_argument("--json", metavar="FILE", help="write the figures; - prints only them")
    parser.add_argument("--render", metavar="FILE", help="make a web page from saved figures")
    options = parser.parse_args()

    if options.render:
        if not options.html:
            parser.error("--render needs --html")
        with open(options.render, encoding="utf-8") as f:
            write(options.html, report_html.render(json.load(f)))
        return

    # Closing the window must not leave the tracing buffer behind.
    for number in (signal.SIGTERM, signal.SIGHUP):
        signal.signal(number, lambda signum, frame: sys.exit(128 + signum))
    data = collect(max(1, options.seconds))
    if options.json == "-":
        json.dump(data, sys.stdout)
    else:
        print_text(data)
        if options.json:
            write(options.json, json.dumps(data))
    if options.html:
        write(options.html, report_html.render(data))
        progress(f"Report written to {options.html}")


if __name__ == "__main__":
    main()
