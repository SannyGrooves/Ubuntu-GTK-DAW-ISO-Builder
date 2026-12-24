// Package system is what the finished system calls itself and how it starts (D-049): its name and
// logo in Settings, the language, keyboard and time zone, and a restart after a kernel crash.
//
// The live session starts with these values. Ubuntu's installer still asks for language, keyboard
// and time zone, and what is chosen there wins on the installed system.
package system

import (
	"fmt"
	"path"
	"regexp"
	"strings"

	"isobuilder/internal/overlay"
)

// Options of the finished system. The zero value changes nothing.
type Options struct {
	// Branding writes the project's name and version into os-release's PRETTY_NAME, and into the
	// boot menu. NAME, ID and VERSION_ID stay Ubuntu's: apt, the release upgrade, snaps and the
	// boot loader look at them.
	Branding bool   `yaml:"branding,omitempty" json:"branding"`
	HomeURL  string `yaml:"home_url,omitempty" json:"homeUrl"`
	Logo     string `yaml:"logo,omitempty" json:"logo"`         // the user's SVG or PNG, host path
	Language string `yaml:"language,omitempty" json:"language"` // a Languages code
	Keyboard string `yaml:"keyboard,omitempty" json:"keyboard"` // layout or layout:variant
	Timezone string `yaml:"timezone,omitempty" json:"timezone"` // Europe/Berlin
	// CrashRestart restarts the machine 30 seconds after a kernel panic, and lets systemd use a
	// hardware watchdog where the machine has one.
	CrashRestart bool `yaml:"crash_restart,omitempty" json:"crashRestart"`
}

// Defaults for new projects.
func Defaults() Options { return Options{Branding: true, CrashRestart: true} }

// Language is one choice of the wizard; Pack is Ubuntu's language-pack name.
type Language struct {
	Code string `json:"code"`
	Name string `json:"name"`
	Pack string `json:"pack"`
}

// Languages with a language pack in both LTS releases (package lists read 2026-12-23).
var Languages = []Language{
	{"en_US.UTF-8", "English (United States)", "en"}, {"en_GB.UTF-8", "English (United Kingdom)", "en"},
	{"en_AU.UTF-8", "English (Australia)", "en"}, {"en_CA.UTF-8", "English (Canada)", "en"},
	{"ar_EG.UTF-8", "العربية", "ar"}, {"bg_BG.UTF-8", "Български", "bg"}, {"ca_ES.UTF-8", "Català", "ca"}, {"cs_CZ.UTF-8", "Čeština", "cs"},
	{"da_DK.UTF-8", "Dansk", "da"}, {"de_DE.UTF-8", "Deutsch (Deutschland)", "de"}, {"de_AT.UTF-8", "Deutsch (Österreich)", "de"},
	{"de_CH.UTF-8", "Deutsch (Schweiz)", "de"}, {"el_GR.UTF-8", "Ελληνικά", "el"}, {"es_ES.UTF-8", "Español (España)", "es"},
	{"es_MX.UTF-8", "Español (México)", "es"}, {"et_EE.UTF-8", "Eesti", "et"}, {"fi_FI.UTF-8", "Suomi", "fi"},
	{"fr_FR.UTF-8", "Français (France)", "fr"}, {"fr_CA.UTF-8", "Français (Canada)", "fr"}, {"he_IL.UTF-8", "עברית", "he"},
	{"hi_IN.UTF-8", "हिन्दी", "hi"}, {"hr_HR.UTF-8", "Hrvatski", "hr"}, {"hu_HU.UTF-8", "Magyar", "hu"}, {"id_ID.UTF-8", "Indonesia", "id"},
	{"it_IT.UTF-8", "Italiano", "it"}, {"ja_JP.UTF-8", "日本語", "ja"}, {"ko_KR.UTF-8", "한국어", "ko"}, {"lt_LT.UTF-8", "Lietuvių", "lt"},
	{"lv_LV.UTF-8", "Latviešu", "lv"}, {"nb_NO.UTF-8", "Norsk bokmål", "nb"}, {"nl_NL.UTF-8", "Nederlands", "nl"}, {"nl_BE.UTF-8", "Nederlands (België)", "nl"},
	{"pl_PL.UTF-8", "Polski", "pl"}, {"pt_BR.UTF-8", "Português (Brasil)", "pt"}, {"pt_PT.UTF-8", "Português (Portugal)", "pt"},
	{"ro_RO.UTF-8", "Română", "ro"}, {"ru_RU.UTF-8", "Русский", "ru"}, {"sk_SK.UTF-8", "Slovenčina", "sk"}, {"sl_SI.UTF-8", "Slovenščina", "sl"},
	{"sr_RS.UTF-8", "Српски", "sr"}, {"sv_SE.UTF-8", "Svenska", "sv"}, {"th_TH.UTF-8", "ไทย", "th"}, {"tr_TR.UTF-8", "Türkçe", "tr"},
	{"uk_UA.UTF-8", "Українська", "uk"}, {"vi_VN.UTF-8", "Tiếng Việt", "vi"}, {"zh_CN.UTF-8", "简体中文", "zh-hans"}, {"zh_TW.UTF-8", "繁體中文", "zh-hant"},
}

var (
	keyboardRe = regexp.MustCompile(`^[a-z]{2,8}(:[a-z0-9_-]{1,40})?$`)
	timezoneRe = regexp.MustCompile(`^(UTC|[A-Za-z]+(/[A-Za-z0-9_+-]+){1,2})$`)
	urlRe      = regexp.MustCompile(`^https?://[A-Za-z0-9._~:/?#@%&=+,;-]{3,200}$`)
)

func language(code string) (Language, bool) {
	for _, l := range Languages {
		if l.Code == code {
			return l, true
		}
	}
	return Language{}, false
}

// Validate checks the options.
func (o Options) Validate() error {
	if _, ok := language(o.Language); o.Language != "" && !ok {
		return fmt.Errorf("system.language: %q is not offered", o.Language)
	}
	if o.Keyboard != "" && !keyboardRe.MatchString(o.Keyboard) {
		return fmt.Errorf("system.keyboard: %q: use a layout such as de, or layout and variant such as us:intl", o.Keyboard)
	}
	if o.Timezone != "" && !timezoneRe.MatchString(o.Timezone) {
		return fmt.Errorf("system.timezone: %q: use a name such as Europe/Berlin", o.Timezone)
	}
	if o.HomeURL != "" && !urlRe.MatchString(o.HomeURL) {
		return fmt.Errorf("system.home_url: %q is not a web address", o.HomeURL)
	}
	if o.Logo != "" && o.LogoExt() == "" {
		return fmt.Errorf("system.logo: use an SVG or PNG picture")
	}
	return nil
}

// LogoExt is ".svg" or ".png", or "" for anything else.
func (o Options) LogoExt() string {
	switch e := strings.ToLower(path.Ext(strings.ReplaceAll(o.Logo, `\`, "/"))); e {
	case ".svg", ".png":
		return e
	}
	return ""
}

// Packages are the language packs.
func (o Options) Packages() []string {
	l, ok := language(o.Language)
	if !ok {
		return nil
	}
	return []string{"language-pack-" + l.Pack, "language-pack-gnome-" + l.Pack}
}

// LiveParams go only into the ISO's boot menu: casper, which starts the live session, reads them.
func (o Options) LiveParams() []string {
	var p []string
	if o.Language != "" {
		p = append(p, "locale="+o.Language)
	}
	if o.Keyboard != "" {
		layout, variant, _ := strings.Cut(o.Keyboard, ":")
		p = append(p, "keyboard-configuration/layoutcode="+layout)
		if variant != "" {
			p = append(p, "keyboard-configuration/variantcode="+variant)
		}
	}
	return p
}

// KernelParams apply to the live session and the installed system.
func (o Options) KernelParams() []string {
	if o.CrashRestart {
		return []string{"panic=30"}
	}
	return nil
}

// quote writes a value for os-release: double quotes, with the shell's special signs escaped.
func quote(v string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`, "$", `\$`, "`", "\\`").Replace(v) + `"`
}

// PrettyName is what Settings and the boot messages show.
func PrettyName(name, version string) string { return strings.TrimSpace(name + " " + version) }

// Files returns the overlay files.
func (o Options) Files(osID, name, version string) overlay.Set {
	var s overlay.Set
	if o.Language != "" {
		// systemd and the desktop read this file; /etc/default/locale is a link to it (57-system.sh).
		s.Add(overlay.File{Path: "/etc/locale.conf", Feature: "SYS-LANGUAGE", Source: "locale.conf(5)", Content: "LANG=" + o.Language})
	}
	if o.Keyboard != "" {
		layout, variant, _ := strings.Cut(o.Keyboard, ":")
		s.Add(overlay.File{Path: "/etc/default/keyboard", Feature: "SYS-KEYBOARD", Source: "keyboard(5)",
			Content: fmt.Sprintf("XKBMODEL=\"pc105\"\nXKBLAYOUT=%q\nXKBVARIANT=%q\nXKBOPTIONS=\"\"\nBACKSPACE=\"guess\"", layout, variant)})
	}
	if o.Timezone != "" {
		s.Add(overlay.File{Path: "/etc/timezone", Feature: "SYS-TIMEZONE", Source: "timezone(5)", Content: o.Timezone})
	}
	if o.CrashRestart {
		s.Add(overlay.File{Path: "/etc/default/grub.d/94-" + osID + "-system.cfg", Feature: "SYS-CRASH", Source: "kernel-parameters",
			Content: "# ISO Builder: restart 30 seconds after a kernel panic.\nGRUB_CMDLINE_LINUX_DEFAULT=\"${GRUB_CMDLINE_LINUX_DEFAULT} " + strings.Join(o.KernelParams(), " ") + "\""})
		s.Add(overlay.File{Path: "/etc/systemd/system.conf.d/94-" + osID + "-watchdog.conf", Feature: "SYS-CRASH", Source: "systemd-system.conf(5)",
			Content: "# ISO Builder: a hung machine restarts, where it has a hardware watchdog.\n[Manager]\nRuntimeWatchdogSec=60s"})
	}
	if o.Branding {
		lines := []string{"PRETTY_NAME=" + quote(PrettyName(name, version))}
		if o.HomeURL != "" {
			lines = append(lines, "HOME_URL="+quote(o.HomeURL))
		}
		if o.Logo != "" {
			lines = append(lines, "LOGO="+osID+"-logo")
		}
		data := "/usr/share/" + osID + "/os-release"
		script := "/usr/libexec/" + osID + "/branding"
		s.Add(overlay.File{Path: data, Feature: "SYS-BRANDING", Source: "os-release(5)", Content: strings.Join(lines, "\n")})
		s.Add(overlay.File{Path: script, Mode: "0755", Feature: "SYS-BRANDING", Source: "os-release(5)", Content: brandingScript(data)})
		// An update of base-files brings Ubuntu's own file back; this puts the name in again.
		s.Add(overlay.File{Path: "/etc/apt/apt.conf.d/94" + osID + "-branding", Feature: "SYS-BRANDING", Source: "apt.conf(5)",
			Content: "DPkg::Post-Invoke { \"" + script + " || true\"; };"})
	}
	return s
}

func brandingScript(data string) string {
	return `#!/bin/sh
# Puts this system's name into os-release and keeps every other line as Ubuntu wrote it.
set -eu
file=/usr/lib/os-release
data=` + data + `
[ -f "$file" ] && [ -f "$data" ] || exit 0
new=$(mktemp /usr/lib/os-release.XXXXXX)
trap 'rm -f "$new"' EXIT
keys=$(sed 's/=.*//' "$data" | paste -sd '|')
{ cat "$data"; grep -vE "^(${keys})=" "$file"; } > "$new"
cmp -s "$new" "$file" && exit 0
chmod 644 "$new"
mv "$new" "$file"
`
}
