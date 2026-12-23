"""The report as one web page, drawn as the path from hardware interrupt to audio buffer."""
from html import escape


# What each kind of softirq does, in words.
KINDS = {
    "HI": "urgent driver work", "TIMER": "timers", "NET_TX": "network send", "NET_RX": "network receive",
    "BLOCK": "disk", "IRQ_POLL": "disk polling", "TASKLET": "driver work (often USB or sound)",
    "SCHED": "moving work between cores", "HRTIMER": "precise timers", "RCU": "kernel memory cleanup",
}
VERDICT = {"fine": "Fine", "tight": "Tight", "too slow": "Too slow"}

ICONS = {
    "card": '<path d="M14 10v44M14 16h6v26h-6"/><rect x="20" y="16" width="36" height="28" rx="2"/>'
            '<rect x="31" y="23" width="14" height="14"/><path d="M26 44v7h24v-7"/>',
    "gear": '<circle cx="32" cy="32" r="8"/><path stroke-width="7" d="M32 9v9M32 46v9M9 32h9M46 32h9'
            'M16 16l6 6M42 42l6 6M16 48l6-6M42 22l6-6"/><circle cx="32" cy="32" r="15"/>',
    "window": '<rect x="9" y="13" width="46" height="38" rx="4"/><path d="M9 23h46"/>'
              '<rect x="16" y="30" width="12" height="13"/><path d="M34 31h14M34 37h14M34 43h10"/>',
    "wave": '<path d="M8 29v6M14 24v16M20 17v30M26 25v14M32 9v46M38 20v24M44 27v10M50 18v28M56 28v8"/>',
}

STYLE = """
:root { --navy:#0a2266; --blue:#1d6ae5; --pale:#eef5ff; --line:#c3d8f8; --paper:#f8fbff; --grey:#52607d; }
* { box-sizing:border-box; }
body { margin:0; background:var(--paper); color:var(--navy);
       font:15px/1.5 Inter, system-ui, sans-serif; }
main { max-width:1080px; margin:0 auto; padding:32px 20px 48px; }
h1 { font-size:clamp(28px, 5vw, 44px); line-height:1.15; text-align:center; margin:0; }
h2 { font-size:20px; margin:36px 0 10px; }
.when { text-align:center; color:var(--grey); margin:8px 0 28px; }
.chain { display:grid; grid-template-columns:1.2fr 36px 1fr 36px 1fr 36px 1.1fr; align-items:center; }
.stage { background:#fff; border:1px solid var(--line); border-radius:12px; padding:14px 8px; text-align:center; }
.stage.round { background:var(--pale); border-radius:999px; padding:28px 8px; }
.stage svg { width:56px; height:56px; fill:none; stroke:var(--blue); stroke-width:3;
             stroke-linecap:round; stroke-linejoin:round; }
.stage b { display:block; font-size:16px; }
.stage strong { display:block; font-size:22px; margin-top:6px; font-variant-numeric:tabular-nums; }
.stage span { display:block; color:var(--grey); font-size:13px; }
.arrow { text-align:center; color:var(--navy); font-size:30px; }
.ends { display:grid; grid-auto-rows:1fr; gap:14px; }
.fork { align-self:stretch; position:relative; }
.fork::before { content:""; position:absolute; left:45%; right:6px; top:25%; bottom:25%;
                border:3px solid var(--navy); border-right:0; border-radius:9px 0 0 9px; }
.fork::after { content:""; position:absolute; left:2px; width:45%; top:calc(50% - 1px);
               border-top:3px solid var(--navy); }
.fork i { position:absolute; right:0; border:7px solid transparent; border-left:9px solid var(--navy);
          border-right:0; top:calc(25% - 5px); }
.fork i + i { top:auto; bottom:calc(25% - 5px); }
.verdict { margin-top:28px; border-left:6px solid; background:#fff; padding:14px 18px; border-radius:6px; }
.verdict.fine { border-color:#1a7f4b; } .verdict.tight { border-color:#b77900; }
.verdict.slow { border-color:#b3261e; }
.verdict h2 { margin:0 0 4px; } .verdict ul { margin:6px 0 0; padding-left:20px; }
.top { background:var(--navy); color:#fff; border-radius:12px; padding:18px 22px; margin-top:28px;
       display:flex; flex-wrap:wrap; gap:18px 48px; }
.top h2 { margin:0; font-size:15px; font-weight:500; color:#c7dbff; }
.top .name { font-size:28px; font-weight:700; overflow-wrap:anywhere; }
.scroll { overflow-x:auto; }
table { width:100%; border-collapse:collapse; background:#fff; border:1px solid var(--line); }
th, td { text-align:left; padding:7px 10px; border-bottom:1px solid var(--line); overflow-wrap:anywhere; }
th { font-weight:600; background:var(--pale); }
td.n, th.n { text-align:right; font-variant-numeric:tabular-nums; white-space:nowrap; }
.bar { display:block; height:4px; background:var(--blue); border-radius:2px; margin-top:3px; margin-left:auto; }
.note { color:var(--grey); font-size:13px; margin-top:8px; }
@media (max-width:760px) {
  .chain { grid-template-columns:1fr; gap:6px; } .arrow { transform:rotate(90deg); }
  .fork { display:none; } .ends { margin-top:8px; }
  .stage.round { border-radius:16px; padding:14px 8px; }
}
"""


def icon(name):
    return f'<svg viewBox="0 0 64 64" aria-hidden="true">{ICONS[name]}</svg>'


def stage(picture, title, figure, detail, extra=""):
    return (f'<div class="stage {extra}">{icon(picture)}<b>{title}</b>'
            f'<strong>{figure}</strong><span>{detail}</span></div>')


def table(headings, rows, empty="Nothing was seen."):
    """headings are (title, is_number). Cells must already be escaped."""
    if not rows:
        return f'<p class="note">{empty}</p>'
    head = "".join(f'<th class="{"n" if number else ""}">{title}</th>' for title, number in headings)
    body = "".join(
        "<tr>" + "".join(f'<td class="{"n" if headings[i][1] else ""}">{cell}</td>' for i, cell in enumerate(row))
        + "</tr>" for row in rows)
    return f'<div class="scroll"><table><thead><tr>{head}</tr></thead><tbody>{body}</tbody></table></div>'


def kinds_text(kinds):
    return escape(", ".join(f"{name} {count}" for name, count in list(kinds.items())[:3]))


def with_bar(count, most):
    return f'{count}<span class="bar" style="width:{max(2, round(60 * count / most))}px"></span>'


def tally_table(title, rows, name_heading):
    most = max((row["count"] for row in rows), default=1)
    return f"<h2>{title}</h2>" + table(
        [(name_heading, False), ("Count", True), ("Total ms", True), ("Longest us", True), ("Kinds", False)],
        [[escape(row["name"]), with_bar(row["count"], most), f'{row["total_us"] / 1000:.2f}',
          f'{row["max_us"]:.0f}', kinds_text(row["kinds"])] for row in rows[:12]])


def dpc_sections(dpc):
    if "error" in dpc:
        return f'<h2>DPC counts</h2><p>{escape(dpc["error"])}</p>'
    parts = []
    top = dpc["top"]
    driver = next((row for row in dpc["sources"] if row.get("driver")), None)
    callout = []
    if top:
        callout.append(
            f'<div><h2>Highest DPC count: thread</h2><div class="name">{escape(top["thread"])}</div>'
            f'<div>process {escape(top["process"])}, PID {top["pid"]}, thread {top["tid"]}</div>'
            f'<div>{top["count"]} DPCs, {top["total_us"] / 1000:.2f} ms in total, longest {top["max_us"]:.0f} us'
            f' ({kinds_text(top["kinds"])})</div></div>')
    if driver:
        callout.append(
            f'<div><h2>Busiest driver</h2><div class="name">{escape(driver["name"])}</div>'
            f'<div>queued {driver["count"]} DPCs, longest {driver["max_us"]:.0f} us</div>'
            f'<div>{kinds_text(driver["kinds"])}</div></div>')
    if callout:
        parts.append(f'<section class="top">{"".join(callout)}</section>')
    threads = dpc["threads"][:15]
    most = max((row["count"] for row in threads), default=1)
    parts.append("<h2>Threads by DPC count</h2>" + table(
        [("Process", False), ("Thread", False), ("PID", True), ("TID", True), ("DPCs", True),
         ("Total ms", True), ("Longest us", True), ("Kinds", False)],
        [[escape(row["process"]), escape(row["thread"]) + (" (this checker)" if row["own"] else ""),
          row["pid"], row["tid"], with_bar(row["count"], most), f'{row["total_us"] / 1000:.2f}',
          f'{row["max_us"]:.0f}', kinds_text(row["kinds"])] for row in threads],
        "No DPC ran inside a thread."))
    idle = dpc["idle"]
    parts.append(f'<p class="note">{idle["count"]} more DPCs ran while a processor was idle; they delayed no thread. '
                 'A thread in this table is where a DPC ran, which is not always what caused it. '
                 'The next table shows the cause.</p>')
    parts.append(tally_table("What queued the DPCs", dpc["sources"], "Driver or thread"))
    parts.append(tally_table("Hardware interrupts by driver (ISR)", dpc["devices"], "Driver"))
    parts.append('<p class="note">With threaded interrupts the handler only wakes the driver\'s own thread '
                 '(irq/...), so these times are short.</p>')
    parts.append("<h2>DPC types</h2>" + table(
        [("Type", False), ("Meaning", False), ("Count", True), ("Longest us", True)],
        [[escape(row["name"]), KINDS.get(row["name"], ""), row["count"], f'{row["max_us"]:.0f}']
         for row in dpc["kinds"]]))
    if dpc.get("lost"):
        parts.append(f'<p class="note">{dpc["lost"]} events were lost because they came too fast; '
                     'the counts are lower than the truth.</p>')
    return "".join(parts)


def chain(data):
    dpc, audio, wakeups = data["dpc"], data["audio"], data["wakeups"]
    counted = "error" not in dpc
    isr = max((row["max_us"] for row in dpc.get("devices", [])), default=None)
    longest = max((row["max_us"] for row in dpc.get("kinds", [])), default=None)
    worst = max((row["worst"] for row in wakeups), default=None)
    dropouts = "dropouts unknown" if audio["xruns"] is None else f'{audio["xruns"]} dropouts'
    buffer = f'{audio["quantum"]} frames at {audio["rate"]} Hz, {dropouts}'
    if audio.get("assumed"):
        buffer += " (buffer assumed)"
    arrow = '<div class="arrow" aria-hidden="true">&#10142;</div>'
    return (
        '<div class="chain">'
        + stage("card", "Hardware interrupt", f'{data["interrupts_per_s"]:.0f}/s', "from all devices", "round")
        + arrow
        + stage("gear", "ISR", "-" if isr is None else f"{isr:.0f} us", "longest handler")
        + arrow
        + stage("gear", "DPC", str(dpc["total"]) if counted else "-",
                "no counts" if longest is None else f"softirqs in {data['seconds']} s, longest {longest:.0f} us")
        + '<div class="fork" aria-hidden="true"><i></i><i></i></div>'
        + '<div class="ends">'
        + stage("window", "App thread", "-" if worst is None else f"{worst} us", "worst wake-up")
        + stage("wave", "Audio buffer", f'{audio["buffer_ms"]} ms', buffer)
        + "</div></div>")


def render(data):
    audio = data["audio"]
    settings = data["settings"]
    verdict = data["verdict"]
    advice = "".join(f"<li>{escape(line)}</li>" for line in data["advice"])
    wake = table([("Core", True), ("Average us", True), ("Worst us", True)],
                 [[r["core"], r["average"], r["worst"]] for r in data["wakeups"]],
                 "Not measured. It needs sudo and cyclictest.")
    streams = table(
        [("Card", False), ("Direction", False), ("Rate", True), ("Period", True), ("Buffer", True)],
        [[escape(s["card"]), s["direction"], s["rate"], s["period"], s["buffer"]] for s in audio["alsa"]],
        "No sound card stream was open.")
    dropouts = table([("Where", False), ("Dropouts", True)],
                     [[escape(d["name"]), d["count"]] for d in audio["dropouts"]],
                     "Unknown: PipeWire did not answer." if audio["xruns"] is None else "No dropouts were reported.")
    return f"""<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>DPC and audio latency report</title>
<link rel="icon" href="data:,">
<style>{STYLE}</style>
</head>
<body>
<main>
<h1>DPC latency<br>diagnose and fix</h1>
<p class="when">{escape(data["host"])}, {escape(data["when"])}, measured for {data["seconds"]} s</p>
{chain(data)}
<section class="verdict {"slow" if verdict == "too slow" else verdict}">
<h2>{VERDICT[verdict]} at a {audio["buffer_ms"]} ms buffer</h2>
<ul>{advice}</ul>
</section>
{dpc_sections(data["dpc"])}
<h2>Wake-up time of a realtime thread</h2>
{wake}
<h2>Sound card streams</h2>
{streams}
<h2>Dropouts during the test</h2>
{dropouts}
<p class="note">Kernel {escape(settings["release"])}, governor {escape(settings["governor"])}, DAW mode
{escape(settings["dawmode"] or "not running")}. Boot settings: {escape(settings["boot"] or "none")}.
The buffer delay is calculated from the buffer size. It is not a measured round trip, which also includes
the interface's converters. Linux has no DPCs; softirqs are the closest thing.</p>
</main>
</body>
</html>
"""
