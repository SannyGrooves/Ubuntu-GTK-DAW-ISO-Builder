"""The audio side: how long one buffer lasts, dropouts, and what to do about them."""
import glob
import os
import pwd
import re
import shutil
import subprocess

from dpc import EARLIER_SOURCE, TIMER_SOURCE, read_text


def as_desktop_user(command):
    """Run a PipeWire tool. Under sudo it must run as the person who owns the sound session."""
    if not shutil.which(command[0]):
        return ""
    options = {}
    uid = os.environ.get("SUDO_UID")
    if os.geteuid() == 0 and uid and uid != "0":
        user = pwd.getpwuid(int(uid))
        options = {
            "user": user.pw_uid,
            "group": user.pw_gid,
            "extra_groups": os.getgrouplist(user.pw_name, user.pw_gid),
            "env": dict(os.environ, XDG_RUNTIME_DIR=f"/run/user/{user.pw_uid}", HOME=user.pw_dir),
        }
    try:
        return subprocess.run(command, capture_output=True, text=True, check=False, timeout=20,
                              **options).stdout
    except (OSError, subprocess.SubprocessError):
        return ""


def parse_metadata(text):
    """Read `pw-metadata -n settings`."""
    found = dict(re.findall(r"key:'clock\.([\w-]+)' value:'(\d+)'", text))
    return {key.replace("-", "_"): int(value) for key, value in found.items()}


def parse_pw_top(text):
    """The rows of the last reading in `pw-top -b -n 2`; the first one is still empty."""
    rows, name_at = [], None
    for line in text.splitlines():
        fields = line.split()
        if fields[:3] == ["S", "ID", "QUANT"]:
            rows, name_at = [], line.index("NAME")
        elif name_at and len(fields) > 9 and fields[1].isdigit() and fields[8].isdigit():
            name = line[name_at:].strip() or fields[-1]
            rows.append({
                "state": fields[0], "id": int(fields[1]), "quant": int(fields[2]), "rate": int(fields[3]),
                "errors": int(fields[8]), "follower": name.startswith(("+", "=")),
                "name": name.lstrip("+= "),
            })
    return rows


def buffer_in_use(settings, rows):
    """(frames, rate) of the buffer PipeWire is working with, or None if it cannot be told."""
    rate = settings.get("force_rate") or settings.get("rate")
    if settings.get("force_quantum") and rate:
        return settings["force_quantum"], rate
    for row in rows:
        if row["state"] == "R" and not row["follower"] and row["quant"] and row["rate"]:
            return row["quant"], row["rate"]
    if settings.get("quantum") and rate:
        return settings["quantum"], rate
    return None


def new_dropouts(before, after):
    """Dropouts (PipeWire calls them errors) counted between two readings."""
    old = {row["id"]: row["errors"] for row in before}
    return [{"name": row["name"], "count": row["errors"] - old.get(row["id"], 0)}
            for row in after if row["errors"] > old.get(row["id"], 0)]


def dropouts_between(first, last):
    """(where, total), with a total of None when either reading of PipeWire failed."""
    if not first or not last:
        return [], None
    found = new_dropouts(first, last)
    return found, sum(d["count"] for d in found)


def parse_hw_params(text):
    found = dict(re.findall(r"^(rate|period_size|buffer_size): (\d+)", text, re.MULTILINE))
    if len(found) < 3:
        return None
    return {"rate": int(found["rate"]), "period": int(found["period_size"]), "buffer": int(found["buffer_size"])}


def open_streams(root="/proc/asound"):
    """Sound card streams that are open right now, as the ALSA driver sees them."""
    streams = []
    for path in sorted(glob.glob(f"{root}/card*/pcm*/sub*/hw_params")):
        values = parse_hw_params(read_text(path))
        if values:
            card = path[len(root) + 1:].split("/")[0]
            direction = "playback" if path.split("/")[-3].endswith("p") else "recording"
            name = read_text(f"{root}/{card}/id").strip() or card
            streams.append(dict(values, card=name, direction=direction))
    return streams


LARGEST_BUFFER = 2048  # default.clock.max-quantum in pipewire.conf


def advise(facts):
    """Plain suggestions, most direct first. `facts` holds what was measured."""
    half = facts["period_us"] / 2
    advice = []
    if facts.get("xruns"):
        dropouts, bigger = f"{facts['xruns']} dropouts during the test.", facts["quantum"] * 2
        if bigger <= LARGEST_BUFFER:
            advice.append(f"{dropouts} Use a larger buffer, for example: "
                          f"pw-metadata -n settings 0 clock.force-quantum {bigger}")
        else:
            advice.append(f"{dropouts} The buffer is already {facts['quantum']} frames, so making it larger "
                          "is not the answer. Close other programs and measure again.")

    longest = facts.get("longest_dpc")
    if longest and longest["us"] >= half:
        name, kind = longest["name"], longest["kind"]
        took = f"The longest DPC took {longest['us']:.0f} us and was queued by {name}."
        lower = name.lower()
        if name in (TIMER_SOURCE, EARLIER_SOURCE):
            advice.append(f"A {kind} DPC took {longest['us']:.0f} us and no single driver can be named. "
                          "Measure again while your DAW is playing.")
        elif kind in ("NET_RX", "NET_TX") or re.search(r"wl|wifi|ath\d|rtw|mt7|brcm", lower):
            advice.append(f"{took} This is network work: switch Wi-Fi and networking off "
                          "(rfkill block wifi) and measure again.")
        elif re.search(r"nvidia|amdgpu|i915|nouveau|\bxe\b|drm", lower):
            advice.append(f"{took} This is the graphics driver: close animated windows and try another "
                          "driver version.")
        elif re.search(r"xhci|ehci|usb", lower):
            advice.append(f"{took} This is USB: give the audio interface a port of its own, without a hub.")
        elif kind == "BLOCK" or re.search(r"nvme|ahci|ata", lower):
            advice.append(f"{took} This is disk work: close programs that copy or index files while recording.")
        else:
            advice.append(f"{took} Try without that device, or look for a newer driver or firmware.")

    wake = facts.get("worst_wake_us")
    if wake is not None and wake >= half:
        advice.append(f"A realtime thread woke {wake} us late. Use mains power, turn processor power saving "
                      "off in the firmware, and close other programs.")

    if facts.get("dawmode") == "off" and facts.get("governor") not in (None, "not available", "performance"):
        advice.append("DAW mode is off: start your DAW, or run daw-mode on, and measure again.")

    return advice or ["Nothing needs changing. Measure again while your heaviest project plays."]
