// Package audio is the audio workstation profile (brief section 8): the options and the files
// they generate. Every item names its source; items with no confirmed value are not applied.
//
// Sources read 2026-12-13:
//   - S46 linuxmusician.com: rtprio, performance governor, 128–256 samples at 44.1/48 kHz.
//   - wiki.linuxaudio.org/wiki/system_configuration (the page rtcqs 0.6.7 links to, S49):
//     "@audio - rtprio 90", "@audio - memlock unlimited", threadirqs, vm.swappiness = 10,
//     RTIRQ_NAME_LIST="rtc snd usb i8042", usbcore.autosuspend=-1, mitigations=off warning.
//   - rtcqs 0.6.7 (S49) checks: rtprio >= 75 and memlock unlimited, governor performance,
//     threadirqs or preempt=full, swappiness <= 10, mitigations.
//   - S47 (Arch wiki) could not be read from this session (bot wall); recorded in decisions.
//   - S48: default.clock.rate / default.clock.quantum from the shipped pipewire.conf (1.0.5).
//   - S50 and the image's kernel config: CONFIG_PREEMPT_DYNAMIC=y, CONFIG_IRQ_FORCED_THREADING=y.
//   - S58 oneuptime.com "How to Tune Ubuntu for Audio Production Workloads" (2026-03-02, read
//     2026-12-21): "@audio - nice -19", processor.max_cstate=1 intel_idle.max_cstate=1, rt-tests
//     (cyclictest -t1 -p80 -i1000 -n -l 10000, max under 200 µs).
//   - S42 lowlatency-kernel 1.3~24.04.1: Ubuntu's own lowlatency boot configuration for the
//     generic kernel is "preempt=full rcu_nocbs=all" (/etc/default/grub.d/99-lowlatency.cfg).
//   - rtcqs 0.6.7 (S49) "Power Management" and "Simultaneous Multithreading" checks, and the
//     linuxaudio wiki: /dev/cpu_dma_latency writable by the audio group (Ardour's
//     tools/udev/99-cpu-dma-latency.rules, read 2026-12-21); SMT off when DSP load spikes.
//   - S59 docs.kernel.org sound/hd-audio/notes: HD-audio power saving "might cause audible
//     click noises at each power-down/up"; options power_save and power_save_controller.
package audio

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"isobuilder/internal/overlay"
)

// Options of the audio profile (page 8, "Kernel adjustments").
type Options struct {
	Enabled           bool `yaml:"enabled" json:"enabled"`
	ThreadIRQs        bool `yaml:"threadirqs" json:"threadirqs"`
	PreemptFull       bool `yaml:"preempt_full" json:"preemptFull"`
	RCUNoCBs          bool `yaml:"rcu_nocbs" json:"rcuNocbs"` // with preempt=full: Ubuntu's lowlatency configuration
	Governor          bool `yaml:"performance_governor" json:"performanceGovernor"`
	USBAutosuspendOff bool `yaml:"usb_autosuspend_off" json:"usbAutosuspendOff"`
	RTIRQ             bool `yaml:"rtirq" json:"rtirq"`
	Quantum           int  `yaml:"quantum" json:"quantum"`
	Rate              int  `yaml:"rate" json:"rate"`
	MitigationsOff    bool `yaml:"mitigations_off" json:"mitigationsOff"` // rule 11: off by default
	CStateLimit       bool `yaml:"cstate_limit" json:"cstateLimit"`       // off by default: more power and heat
	SMTOff            bool `yaml:"smt_off" json:"smtOff"`                 // off by default: fewer CPU threads
	DMALatency        bool `yaml:"cpu_dma_latency" json:"cpuDmaLatency"`  // audio group may write /dev/cpu_dma_latency
	HDAPowerSaveOff   bool `yaml:"hda_power_save_off" json:"hdaPowerSaveOff"`
	Rtcqs             bool `yaml:"rtcqs" json:"rtcqs"`

	// Tools and settings taken over from Nix-DAW-OS (D-046). omitempty: a project confirmed before
	// they existed keeps its recipe byte for byte.
	DAWMode         bool     `yaml:"daw_mode,omitempty" json:"dawMode"`                  // tune while a music program runs, undo afterwards
	DAWModeAlways   bool     `yaml:"daw_mode_always,omitempty" json:"dawModeAlways"`     // from the start, without a music program
	DAWModePrograms []string `yaml:"daw_mode_programs,omitempty" json:"dawModePrograms"` // more programs that switch it on
	LatencyChecker  bool     `yaml:"latency_checker,omitempty" json:"latencyChecker"`
	LatencyTray     bool     `yaml:"latency_tray,omitempty" json:"latencyTray"`
	Tickless        bool     `yaml:"tickless,omitempty" json:"tickless"`        // off by default: nohz_full=all
	IdlePoll        bool     `yaml:"idle_poll,omitempty" json:"idlePoll"`       // off by default: full power, all the time
	PowerParams     bool     `yaml:"power_params,omitempty" json:"powerParams"` // off by default: small power-saving features off
	RateSwitch      bool     `yaml:"rate_switch,omitempty" json:"rateSwitch"`   // PipeWire follows the program's sample rate
}

// Defaults: on, with every confirmed low-regret item; mitigations stay on (rule 11).
func Defaults() Options {
	return Options{Enabled: true, ThreadIRQs: true, PreemptFull: true, RCUNoCBs: true, Governor: true, USBAutosuspendOff: true,
		RTIRQ: true, Quantum: 128, Rate: 48000, Rtcqs: true, DMALatency: true, HDAPowerSaveOff: true,
		DAWMode: true, LatencyChecker: true, LatencyTray: true}
}

// ValidQuanta are the power-of-two sizes offered (PipeWire's quantum is a sample count).
var ValidQuanta = []int{32, 64, 128, 256, 512, 1024, 2048}

// ValidRates offered on page 8.
var ValidRates = []int{44100, 48000, 88200, 96000, 176400, 192000}

// Validate checks the option values.
func (o Options) Validate() error {
	if !o.Enabled {
		return nil
	}
	if !intIn(o.Quantum, ValidQuanta) {
		return fmt.Errorf("audio.quantum: %d is not one of %v", o.Quantum, ValidQuanta)
	}
	if !intIn(o.Rate, ValidRates) {
		return fmt.Errorf("audio.rate: %d is not one of %v", o.Rate, ValidRates)
	}
	if o.RTIRQ && !o.ThreadIRQs {
		return fmt.Errorf("audio.rtirq needs audio.threadirqs: rtirq only reprioritizes threaded interrupt handlers")
	}
	for _, n := range o.DAWModePrograms {
		if !programRe.MatchString(n) {
			return fmt.Errorf("audio.daw_mode_programs: %q: give the program's file name, such as bitwig-studio (letters, digits, '.', '_', '-', at most 64)", n)
		}
	}
	if o.LatencyTray && !o.LatencyChecker && !o.DAWMode {
		return fmt.Errorf("audio.latency_tray needs audio.latency_checker or audio.daw_mode: the icon shows what they report")
	}
	return nil
}

// programRe: a file name DAW mode looks for, matched as plain text by dawmode.py.
var programRe = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)

func intIn(v int, l []int) bool {
	for _, x := range l {
		if x == v {
			return true
		}
	}
	return false
}

// KernelParams returns the boot parameters, in a stable order. preempt=full needs
// CONFIG_PREEMPT_DYNAMIC (U4); the caller passes what the image's kernel config says.
func (o Options) KernelParams(preemptDynamic bool) []string {
	if !o.Enabled {
		return nil
	}
	var p []string
	if o.ThreadIRQs {
		p = append(p, "threadirqs")
	}
	if o.PreemptFull && preemptDynamic {
		p = append(p, "preempt=full")
		// Only together with preempt=full, as Ubuntu's lowlatency-kernel package ships them (S42).
		if o.RCUNoCBs {
			p = append(p, "rcu_nocbs=all")
		}
	}
	if o.USBAutosuspendOff {
		p = append(p, "usbcore.autosuspend=-1")
	}
	if o.CStateLimit {
		// processor.max_cstate covers acpi_idle (AMD and older Intel), intel_idle.max_cstate the
		// intel_idle driver; each is ignored where its driver is not used, so one line fits any CPU.
		p = append(p, CStateParams...)
	}
	if o.SMTOff {
		p = append(p, "nosmt")
	}
	if o.Tickless {
		// Needs CONFIG_NO_HZ_FULL, which Ubuntu's kernel has. The boot core keeps its tick.
		p = append(p, "nohz_full=all")
	}
	if o.IdlePoll {
		p = append(p, "idle=poll")
	}
	if o.PowerParams {
		p = append(p, PowerParams...)
	}
	if o.MitigationsOff {
		p = append(p, "mitigations=off")
	}
	return p
}

// PowerParams switch off power saving and housekeeping that delay a core now and then (kernel
// documentation, admin-guide/kernel-parameters).
var PowerParams = []string{"pcie_aspm.policy=performance", "workqueue.power_efficient=0", "nmi_watchdog=0", "skew_tick=1"}

// CStateParams keep the CPU out of deep idle states, whose wake-up time causes xruns (S58).
var CStateParams = []string{"processor.max_cstate=1", "intel_idle.max_cstate=1"}

// Packages the profile installs from the locked Ubuntu suites.
func (o Options) Packages() []string {
	if !o.Enabled {
		return nil
	}
	// rt-tests ships cyclictest, the scheduling-latency measurement S58 uses.
	pk := []string{"pipewire-jack", "rt-tests"}
	if o.RTIRQ {
		pk = append(pk, "rtirq-init")
	}
	if o.LatencyTray {
		pk = append(pk, "python3-gi", "gir1.2-gtk-3.0", "gir1.2-ayatanaappindicator3-0.1")
	}
	return pk
}

// Files returns the overlay files. swappiness is decided by the caller (interplay with zram).
func (o Options) Files(osID string, preemptDynamic bool, swappiness int) overlay.Set {
	var s overlay.Set
	if !o.Enabled {
		return s
	}
	s.Add(overlay.File{Path: "/etc/security/limits.d/95-" + osID + "-audio.conf", Feature: "AUD-LIMITS", Source: "S46, S49, linuxaudio wiki",
		Content: "# ISO Builder audio profile: real-time limits for the audio group.\n" +
			"@audio - rtprio 95\n@audio - memlock unlimited\n@audio - nice -19"})
	sysctl := fmt.Sprintf("# ISO Builder audio profile.\nvm.swappiness = %d", swappiness)
	if o.PowerParams {
		// No memory compaction in the background: it moves pages while audio runs.
		sysctl += "\nvm.compaction_proactiveness = 0"
	}
	s.Add(overlay.File{Path: "/etc/sysctl.d/95-" + osID + "-audio.conf", Feature: "AUD-SYSCTL", Source: "S46 (linuxaudio wiki), S49",
		Content: sysctl})
	if params := o.KernelParams(preemptDynamic); len(params) > 0 {
		// grub-mkconfig sources /etc/default/grub.d/*.cfg after /etc/default/grub (read in the
		// 24.04 root, /usr/sbin/grub-mkconfig line 164), so appending keeps the installer's values.
		s.Add(overlay.File{Path: "/etc/default/grub.d/95-" + osID + "-audio.cfg", Feature: "AUD-KERNEL", Source: "S50, S49",
			Content: "# ISO Builder audio profile: kernel parameters (see docs/audio-tuning.md).\n" +
				"GRUB_CMDLINE_LINUX_DEFAULT=\"${GRUB_CMDLINE_LINUX_DEFAULT} " + strings.Join(params, " ") + "\""})
	}
	s.Add(overlay.File{Path: "/etc/pipewire/pipewire.conf.d/95-" + osID + "-lowlatency.conf", Feature: "AUD-PIPEWIRE", Source: "S48, S46",
		Content: fmt.Sprintf("# ISO Builder audio profile: low-latency clock (property names from pipewire.conf).\n"+
			"context.properties = {\n    default.clock.rate    = %d\n    default.clock.quantum = %d%s\n}", o.Rate, o.Quantum, o.clockExtra())})
	if o.Governor {
		s.Add(overlay.File{Path: "/etc/systemd/system/" + osID + "-cpu-performance.service", Feature: "AUD-GOVERNOR", Source: "S46, S49",
			Content: "[Unit]\nDescription=ISO Builder: CPU frequency governor 'performance' (audio profile)\n" +
				"ConditionPathExists=/sys/devices/system/cpu/cpu0/cpufreq/scaling_governor\n\n" +
				"[Service]\nType=oneshot\nExecStart=/bin/sh -c 'for g in /sys/devices/system/cpu/cpu*/cpufreq/scaling_governor; do echo performance > \"$g\" || true; done'\n\n" +
				"[Install]\nWantedBy=multi-user.target"})
	}
	if o.RTIRQ {
		s.Add(overlay.File{Path: "/etc/default/rtirq", Feature: "AUD-RTIRQ", Source: "linuxaudio wiki (S49)",
			Content: "# ISO Builder audio profile (values from the linuxaudio.org system configuration page).\n" +
				"RTIRQ_NAME_LIST=\"rtc snd usb i8042\"\nRTIRQ_PRIO_HIGH=90\nRTIRQ_PRIO_DECR=5\nRTIRQ_RESET_ALL=0"})
	}
	// U7 / C1-6: add admin users (sudo group, UID >= 1000) to audio on every boot, before login.
	s.Add(overlay.File{Path: "/usr/libexec/" + osID + "/audio-group", Mode: "0755", Feature: "AUD-GROUP", Source: "U7, C1-6",
		Content: "#!/bin/sh\n# Adds every member of the sudo group with UID >= 1000 to the audio group.\nset -eu\n" +
			"members=$(getent group sudo | cut -d: -f4 | tr ',' ' ')\nfor u in ${members}; do\n" +
			"  uid=$(id -u \"$u\" 2>/dev/null || echo 0)\n  if [ \"$uid\" -ge 1000 ] && ! id -nG \"$u\" | tr ' ' '\\n' | grep -qx audio; then\n" +
			"    usermod -a -G audio \"$u\"\n  fi\ndone"})
	s.Add(overlay.File{Path: "/etc/systemd/system/" + osID + "-audio-group.service", Feature: "AUD-GROUP", Source: "U7, C1-6",
		Content: "[Unit]\nDescription=ISO Builder: admin users join the audio group\nBefore=display-manager.service systemd-user-sessions.service\n" +
			"After=local-fs.target\n\n[Service]\nType=oneshot\nExecStart=/usr/libexec/" + osID + "/audio-group\n\n[Install]\nWantedBy=multi-user.target"})
	if o.Rtcqs {
		s.Add(overlay.File{Path: "/usr/share/applications/" + osID + "-rtcqs.desktop", Feature: "AUD-RTCQS", Source: "S49",
			Content: "[Desktop Entry]\nType=Application\nName=Real-time configuration check (rtcqs)\nComment=Checks the system for low-latency audio\n" +
				"Exec=sh -c \"rtcqs; echo; read -p 'Press Enter to close.' x\"\nTerminal=true\nCategories=AudioVideo;Audio;Settings;"})
	}
	if o.DMALatency {
		// Lets DAWs such as Ardour and Reaper hold the CPU awake only while they run, instead of
		// the always-on C-state limit (rtcqs "Power Management" check).
		s.Add(overlay.File{Path: "/etc/udev/rules.d/99-" + osID + "-cpu-dma-latency.rules", Feature: "AUD-DMALATENCY", Source: "S49, Ardour 99-cpu-dma-latency.rules",
			Content: "# ISO Builder audio profile: the audio group may set the CPU DMA latency (PM QoS).\n" +
				"DEVPATH==\"/devices/virtual/misc/cpu_dma_latency\", OWNER=\"root\", GROUP=\"audio\", MODE=\"0660\""})
	}
	if o.HDAPowerSaveOff {
		ac97 := ""
		if o.PowerParams {
			ac97 = "\noptions snd_ac97_codec power_save=0"
		}
		s.Add(overlay.File{Path: "/etc/modprobe.d/95-" + osID + "-audio.conf", Feature: "AUD-HDAPOWER", Source: "S59",
			Content: "# ISO Builder audio profile: no HD-audio power saving (avoids clicks at power-down/up).\n" +
				"options snd_hda_intel power_save=0 power_save_controller=N" + ac97})
	}
	// S58's measurement. The audio group's limits (rtprio 95, memlock unlimited) let the user run
	// it at priority 80 without sudo; -q prints only the summary after the 10,000 loops (~10 s).
	s.Add(overlay.File{Path: "/usr/share/applications/" + osID + "-cyclictest.desktop", Feature: "AUD-LATENCY", Source: "S58",
		Content: "[Desktop Entry]\nType=Application\nName=Audio latency test (cyclictest)\nComment=Measures scheduling latency for about 10 seconds; Max under 200 µs is good\n" +
			"Exec=sh -c \"echo 'Measuring for about 10 seconds...'; cyclictest -t1 -p80 -i1000 -n -l 10000 -q; echo; echo 'Max under 200 us is good for low-latency audio.'; read -p 'Press Enter to close.' x\"\n" +
			"Terminal=true\nCategories=AudioVideo;Audio;Settings;"})
	return append(s, o.tuningFiles(osID)...)
}

// clockExtra are the PipeWire clock lines only some choices need. PipeWire starts with its limits
// at 32 and 2048 samples (pipewire.conf), so every offered buffer fits without changing them.
func (o Options) clockExtra() string {
	if !o.RateSwitch {
		return ""
	}
	rates := []string{strconv.Itoa(o.Rate)}
	for _, r := range ValidRates {
		if r != o.Rate {
			rates = append(rates, strconv.Itoa(r))
		}
	}
	return "\n    default.clock.allowed-rates = [ " + strings.Join(rates, " ") + " ]"
}

// TuningDir holds DAW mode, the Latency Checker and its tray icon in the image (engine/tuning).
const TuningDir = "/usr/lib/daw-tuning"

// Tools are the commands 40-audio.sh installs from engine/tuning.
func (o Options) Tools() []string {
	var t []string
	if !o.Enabled {
		return t
	}
	if o.DAWMode {
		t = append(t, "daw-mode")
	}
	if o.LatencyChecker {
		t = append(t, "latency-check", "latency-report")
	}
	if o.LatencyTray {
		t = append(t, "latency-tray")
	}
	return t
}

func (o Options) tuningFiles(osID string) overlay.Set {
	var s overlay.Set
	if o.DAWMode {
		extra := o.DAWModePrograms
		if extra == nil {
			extra = []string{}
		}
		conf, _ := json.MarshalIndent(struct {
			Extra  []string `json:"extra"`
			Always bool     `json:"always"`
		}{extra, o.DAWModeAlways}, "", "  ")
		s.Add(overlay.File{Path: "/etc/daw-mode.json", Feature: "AUD-DAWMODE", Source: "Nix-DAW-OS", Content: string(conf)})
		// Root with one capability: it writes the CPU governor and moves sound interrupts up. The
		// audio group switches it by hand through /run/daw-mode/override.
		s.Add(overlay.File{Path: "/etc/systemd/system/daw-mode.service", Feature: "AUD-DAWMODE", Source: "Nix-DAW-OS",
			Content: "[Unit]\nDescription=DAW mode: tunes the machine while a music program runs\n\n" +
				"[Service]\nExecStart=/usr/bin/daw-mode daemon\nRestart=on-failure\nGroup=audio\nRuntimeDirectory=daw-mode\nRuntimeDirectoryMode=0775\n" +
				"CapabilityBoundingSet=CAP_SYS_NICE\nNoNewPrivileges=yes\nProtectSystem=strict\nProtectHome=yes\nPrivateNetwork=yes\nPrivateTmp=yes\nRestrictAddressFamilies=AF_UNIX\n\n" +
				"[Install]\nWantedBy=multi-user.target"})
	}
	if o.LatencyChecker {
		s.Add(overlay.File{Path: "/usr/share/applications/latency-checker.desktop", Feature: "AUD-CHECKER", Source: "Nix-DAW-OS",
			Content: "[Desktop Entry]\nType=Application\nName=Latency Checker\nComment=Finds what interrupts the sound and shows a report\n" +
				"Exec=/usr/bin/latency-report\nIcon=utilities-system-monitor\nTerminal=true\nCategories=AudioVideo;Audio;"})
	}
	if o.LatencyTray {
		s.Add(overlay.File{Path: "/etc/xdg/autostart/" + osID + "-latency-tray.desktop", Feature: "AUD-TRAY", Source: "Nix-DAW-OS",
			Content: "[Desktop Entry]\nType=Application\nName=Latency status icon\nComment=DAW mode and the last latency check in the top bar\n" +
				"Exec=/usr/bin/latency-tray\nIcon=utilities-system-monitor\nX-GNOME-Autostart-Delay=5"})
	}
	return s
}

// Units to enable in the image.
func (o Options) Units(osID string) []string {
	if !o.Enabled {
		return nil
	}
	u := []string{osID + "-audio-group.service"}
	if o.Governor {
		u = append(u, osID+"-cpu-performance.service")
	}
	if o.DAWMode {
		u = append(u, "daw-mode.service")
	}
	return u
}
