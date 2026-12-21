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
	"fmt"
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
}

// Defaults: on, with every confirmed low-regret item; mitigations stay on (rule 11).
func Defaults() Options {
	return Options{Enabled: true, ThreadIRQs: true, PreemptFull: true, RCUNoCBs: true, Governor: true, USBAutosuspendOff: true,
		RTIRQ: true, Quantum: 128, Rate: 48000, Rtcqs: true, DMALatency: true, HDAPowerSaveOff: true}
}

// ValidQuanta are the power-of-two sizes offered (PipeWire's quantum is a sample count).
var ValidQuanta = []int{64, 128, 256, 512, 1024}

// ValidRates offered on page 8.
var ValidRates = []int{44100, 48000, 96000}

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
	return nil
}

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
	if o.MitigationsOff {
		p = append(p, "mitigations=off")
	}
	return p
}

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
	s.Add(overlay.File{Path: "/etc/sysctl.d/95-" + osID + "-audio.conf", Feature: "AUD-SYSCTL", Source: "S46 (linuxaudio wiki), S49",
		Content: fmt.Sprintf("# ISO Builder audio profile.\nvm.swappiness = %d", swappiness)})
	if params := o.KernelParams(preemptDynamic); len(params) > 0 {
		// grub-mkconfig sources /etc/default/grub.d/*.cfg after /etc/default/grub (read in the
		// 24.04 root, /usr/sbin/grub-mkconfig line 164), so appending keeps the installer's values.
		s.Add(overlay.File{Path: "/etc/default/grub.d/95-" + osID + "-audio.cfg", Feature: "AUD-KERNEL", Source: "S50, S49",
			Content: "# ISO Builder audio profile: kernel parameters (see docs/audio-tuning.md).\n" +
				"GRUB_CMDLINE_LINUX_DEFAULT=\"${GRUB_CMDLINE_LINUX_DEFAULT} " + strings.Join(params, " ") + "\""})
	}
	s.Add(overlay.File{Path: "/etc/pipewire/pipewire.conf.d/95-" + osID + "-lowlatency.conf", Feature: "AUD-PIPEWIRE", Source: "S48, S46",
		Content: fmt.Sprintf("# ISO Builder audio profile: low-latency clock (property names from pipewire.conf).\n"+
			"context.properties = {\n    default.clock.rate    = %d\n    default.clock.quantum = %d\n}", o.Rate, o.Quantum)})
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
		s.Add(overlay.File{Path: "/etc/modprobe.d/95-" + osID + "-audio.conf", Feature: "AUD-HDAPOWER", Source: "S59",
			Content: "# ISO Builder audio profile: no HD-audio power saving (avoids clicks at power-down/up).\n" +
				"options snd_hda_intel power_save=0 power_save_controller=N"})
	}
	// S58's measurement. The audio group's limits (rtprio 95, memlock unlimited) let the user run
	// it at priority 80 without sudo; -q prints only the summary after the 10,000 loops (~10 s).
	s.Add(overlay.File{Path: "/usr/share/applications/" + osID + "-cyclictest.desktop", Feature: "AUD-LATENCY", Source: "S58",
		Content: "[Desktop Entry]\nType=Application\nName=Audio latency test (cyclictest)\nComment=Measures scheduling latency for about 10 seconds; Max under 200 µs is good\n" +
			"Exec=sh -c \"echo 'Measuring for about 10 seconds...'; cyclictest -t1 -p80 -i1000 -n -l 10000 -q; echo; echo 'Max under 200 us is good for low-latency audio.'; read -p 'Press Enter to close.' x\"\n" +
			"Terminal=true\nCategories=AudioVideo;Audio;Settings;"})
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
	return u
}
