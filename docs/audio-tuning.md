# Audio tuning (section 8)

What the audio workstation profile changes, why, and how to turn each part off. The options are on page 8, **Kernel adjustments**; every file is shown on page 10 before anything is written. Sources: S46 (wiki.linuxaudio.org system configuration, the page rtcqs links to), S48 (PipeWire 1.0.5 `pipewire.conf`), S49 (rtcqs 0.6.7), S58 (oneuptime.com, "How to Tune Ubuntu for Audio Production Workloads", 2026-03-02), S59 (docs.kernel.org HD-Audio notes), S42 (`lowlatency-kernel` 1.3~24.04.1).

| Item | Default | File or setting | Notes |
|---|---|---|---|
| Real-time limits | on | `/etc/security/limits.d/95-<id>-audio.conf`: `@audio - rtprio 95`, `@audio - memlock unlimited`, `@audio - nice -19` | rtcqs wants rtprio ≥ 75 and unlimited memlock; `nice -19` from S58. |
| Users in `audio` | on | `<id>-audio-group.service` adds `sudo` members (UID ≥ 1000) to `audio` each boot (C1-6) | Covers the live user and the first installed user. |
| `threadirqs` | on | boot menu (`grub.cfg`, `loopback.cfg`) and `/etc/default/grub.d/95-<id>-audio.cfg` | |
| `preempt=full` | on when the kernel has `CONFIG_PREEMPT_DYNAMIC=y` | same | 24.04's 7.0 kernel has it; otherwise shown disabled with the reason. |
| `rcu_nocbs=all` | on, with `preempt=full` | same | S42: Ubuntu's `lowlatency-kernel` package for 24.04 sets exactly `preempt=full rcu_nocbs=all` on the generic kernel, so the two together give the lowlatency configuration without another kernel. RCU callbacks move off the CPUs that run audio threads. |
| `usbcore.autosuspend=-1` | on | same | Avoids USB audio interface dropouts (S46). |
| C-state limit | **off** | same: `processor.max_cstate=1 intel_idle.max_cstate=1` | S58. Deep CPU idle states wake slowly and cause xruns. Off by default because the CPU then uses more power and runs hotter (laptops lose battery life); warned at the gate with a one-click fix back. Each parameter is ignored by the idle driver it does not belong to, so one line serves Intel and AMD. |
| `nosmt` | **off** | same | rtcqs (S49) and the linuxaudio wiki: SMT "can cause spikes in DSP load at higher DSP loads". Off by default because it halves the CPU threads; warned at the gate (`CMP-SMT`, fix `smt-on`). |
| `mitigations=off` | **off** | same | Opt-in only, with a warning and a one-click fix back (rule 11). |
| CPU governor | on | `<id>-cpu-performance.service` | Skipped where there is no cpufreq (VMs). |
| CPU DMA latency | on | `/etc/udev/rules.d/99-<id>-cpu-dma-latency.rules`: `/dev/cpu_dma_latency` root:audio 0660 (Ardour's `99-cpu-dma-latency.rules`) | rtcqs "Power Management" check. Ardour and Reaper hold the CPU awake only while they run, the targeted alternative to the C-state limit. |
| HD-audio power saving | off (`power_save=0`) | `/etc/modprobe.d/95-<id>-audio.conf`: `options snd_hda_intel power_save=0 power_save_controller=N` | S59: power saving "might cause audible click noises at each power-down/up". Built-in sound chips only; USB interfaces are covered by the autosuspend item. |
| rtirq | on | `rtirq-init`, `/etc/default/rtirq` (`RTIRQ_NAME_LIST="rtc snd usb i8042"`, `PRIO_HIGH=90`, `DECR=5`) | Needs threaded IRQs. |
| Swappiness | 10 | `/etc/sysctl.d/95-<id>-audio.conf` | 100 when zram is active (D-010). |
| inotify | not set | — | No sourced value (D-009). |
| PipeWire | quantum 128 (32 to 2048 offered), 48 kHz (44.1 to 192 offered) | `/etc/pipewire/pipewire.conf.d/95-<id>-lowlatency.conf`; `pipewire-jack` | In a VM PipeWire forces min-quantum 1024 (D-013). |
| Latency test | on | `rt-tests` and an "Audio latency test (cyclictest)" launcher running `cyclictest -t1 -p80 -i1000 -n -l 10000 -q` | S58: Max under 200 µs is a well-tuned system. Runs without sudo through the audio group's limits. |
| DAW mode | on | `daw-mode.service`, `/etc/daw-mode.json`, `/usr/lib/daw-tuning/dawmode.py` | From Nix-DAW-OS (D-046). While a music program runs: governor `performance`, CPU kept awake through `/dev/cpu_dma_latency`, interrupts of the sound card first. Undone when it closes. `daw-mode on\|off\|auto\|status`. |
| Latency Checker | on | `latency-check`, "Latency Checker" in the menu | From Nix-DAW-OS (D-046). Says which interrupt, driver or program delays the sound. |
| Latency status icon | on | `/etc/xdg/autostart/<id>-latency-tray.desktop` | Shows DAW mode and opens the Latency Checker. |
| `nohz_full=all` | **off** | boot menu and `/etc/default/grub.d/` | No timer tick on a core that runs one task. One core keeps the tick, so small machines gain nothing. |
| Small power-saving pauses | **off** | same: `pcie_aspm.policy=performance workqueue.power_efficient=0 nmi_watchdog=0 skew_tick=1` | PCI Express links stay awake, no background work on sleeping cores, no watchdog interrupts. |
| `idle=poll` | **off** | same | The CPU never rests. Lowest wake-up time, highest heat and power use; warned (`CMP-IDLEPOLL`). |
| Rate switching | **off** | `default.clock.allowed-rates` in the PipeWire file | PipeWire follows the sample rate of the program that plays. |
| rtcqs | on | `/usr/local/bin/rtcqs` (CLI) and a terminal launcher | GUI not shipped (D-008). |

Checked in build 3 (QEMU): kernel parameters, limits, group, swappiness, rtcqs output. Latency and xruns need real audio hardware and were not run.

Not taken from S58 (D-033): the lowlatency kernel (SC9 and C1-3 stand), JACK2 and QjackCtl (PipeWire's JACK layer is used instead), per-IRQ CPU pinning (not persistent and machine-specific; rtirq sets priorities instead), and PipeWire `min-quantum`/`max-quantum` (S58's 32 is already the shipped default; a larger maximum has no latency benefit).
