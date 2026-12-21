// Package errcat is the error catalogue (brief section 12, Phase 12): every known failure has a
// stable code, a plain message, fix steps, a retry policy and an exit code. Engine failures are
// classified from the stage name and the log tail.
package errcat

import (
	"regexp"
	"strings"

	"isobuilder/internal/exitcode"
)

// Retry policy names.
const (
	RetryNone    = "none"         // the user must act
	RetryBackoff = "backoff"      // automatic: backoff with jitter and a hard cap (internal/netretry)
	RetryStale   = "stale-cache"  // automatic retries, then the cached copy marked stale
	RetryResume  = "resume"       // fix, then build again; finished stages are skipped
	RetryAsk     = "show-options" // stop and show the options (rule 7)
)

// Entry is one catalogue row.
type Entry struct {
	Code    string   `json:"code"`
	Area    string   `json:"area"`
	Message string   `json:"message"`
	Fix     []string `json:"fix"`
	Retry   string   `json:"retry"`
	Exit    int      `json:"exit"`
}

// Catalogue lists every entry; docs/errors.md is generated from it (TestDocsMatch).
var Catalogue = []Entry{
	{"NET-DNS", "network", "The build environment cannot resolve host names.", []string{"Check the internet connection.", "In WSL2, check /etc/resolv.conf or set networkingMode=mirrored in .wslconfig."}, RetryStale, exitcode.NetworkFailed},
	{"NET-TIMEOUT", "network", "A download timed out or the connection was lost.", []string{"Check the connection and build again; finished stages are skipped."}, RetryBackoff, exitcode.NetworkFailed},
	{"NET-5XX", "network", "A server answered with an error (5xx).", []string{"Wait a few minutes and try again."}, RetryBackoff, exitcode.NetworkFailed},
	{"NET-RATE", "network", "GitHub's rate limit was reached.", []string{"Wait until the time shown, or add a personal access token in Settings (stored in the OS keyring)."}, RetryBackoff, exitcode.NetworkFailed},
	{"SRC-SIG", "integrity", "A signature did not verify, so the data was not used.", []string{"Do not use this download. Fetch it again from the official mirror.", "If it keeps failing, your network may be altering downloads."}, RetryNone, exitcode.SourceIntegrity},
	{"SRC-HASH", "integrity", "A file did not match its expected SHA-256, so it was not used.", []string{"Download the file again.", "For a pinned component, the upstream tag may have moved: pick the pin again on page 4/6."}, RetryNone, exitcode.SourceIntegrity},
	{"SRC-ISO", "integrity", "The source ISO is not listed in the signed SHA256SUMS, or is incomplete.", []string{"Download the ISO again from releases.ubuntu.com and check its size.", "Only stock Ubuntu Desktop ISOs from 24.04 to 26.10 are supported (LTS and interim; the interim ones are experimental)."}, RetryNone, exitcode.SourceIntegrity},
	{"SRC-LAYOUT", "integrity", "The ISO's layer layout or install-sources.yaml matches no known release profile, so the build stopped instead of guessing.", []string{"Use an unmodified Ubuntu Desktop ISO from 24.04 to 26.10; remastered ISOs cannot be used as a source.", "The message names what did not match; a new Ubuntu layout needs a new profile in engine/lib/analyze.py."}, RetryNone, exitcode.UnknownLayout},
	{"SRC-INDEX-STALE", "integrity", "The package index could not be refreshed; the cached copy is used and marked stale.", []string{"Search still works offline. Refresh when you are online."}, RetryStale, exitcode.OK},
	{"APT-UNMET", "resolver", "apt cannot install the selection.", []string{"Read the apt lines above the failure: the last ones name the packages that conflict. Remove those from the Ubuntu apps.", "Run check --simulate to see the exact packages."}, RetryNone, exitcode.CompatErrors},
	{"APT-HELD", "resolver", "The selection would change a package the image depends on (kernel, GNOME Shell, installer).", []string{"Remove the app that pulls in the change."}, RetryNone, exitcode.BuildFailed},
	{"ENV-WSL", "environment", "WSL2 is not installed or no Linux distro is set up.", []string{"Run in PowerShell as administrator: wsl --install -d Ubuntu-24.04", "Restart Windows, open Ubuntu once to create a user, then run the pre-flight again."}, RetryNone, exitcode.PreflightFailed},
	{"ENV-DISTRO", "environment", "The WSL2 distro does not start (E-001).", []string{"Run: wsl --shutdown, then open the distro again.", "If it still fails: wsl --update, then restart Windows."}, RetryNone, exitcode.PreflightFailed},
	{"ENV-PKGS", "environment", "Build tools are missing in the build environment.", []string{"Install them with the command the pre-flight shows (sudo apt-get install ...)."}, RetryNone, exitcode.PreflightFailed},
	{"ENV-KVM", "environment", "No hardware virtualisation (/dev/kvm); the boot test uses slow software emulation.", []string{"Enable virtualisation in the firmware, or accept a slower boot test."}, RetryNone, exitcode.OK},
	{"ENV-DISK", "environment", "Not enough free disk space in the work directory.", []string{"Free the space the disk plan names (the build page, or isobuilder-cli preflight --project <folder>), or pick another work directory in Settings.", "Then build again; finished stages are skipped."}, RetryResume, exitcode.BuildFailed},
	{"ENV-RAM", "environment", "Too little memory for the build or the boot test.", []string{"Close other programs. On Windows, raise memory= in .wslconfig to at least 8GB."}, RetryNone, exitcode.PreflightFailed},
	{"ENV-PERM", "environment", "The build needs root in the build environment and did not get it.", []string{"On Linux, enter your password when asked, or allow sudo for your user.", "On Windows, the app uses wsl.exe -u root; check the distro is not locked down."}, RetryNone, exitcode.BuildFailed},
	{"BLD-STAGE", "build", "A build stage failed.", []string{"Read the stage log tail below.", "Fix the cause, then build again; finished stages are skipped."}, RetryResume, exitcode.BuildFailed},
	{"BLD-MOUNTS", "build", "Bind mounts were left under the work directory by an earlier build.", []string{"The app unmounts them before it removes anything. If that fails, restart the build environment (wsl --shutdown, or reboot on Linux)."}, RetryResume, exitcode.BuildFailed},
	{"BLD-CANCEL", "build", "The build was cancelled; binds were released before cleanup.", []string{"Build again to resume."}, RetryResume, exitcode.Cancelled},
	{"THM-FETCH", "theme", "A theme component could not be fetched.", []string{"Check the connection and build again.", "The pinned commit is kept; nothing newer is fetched silently."}, RetryBackoff, exitcode.NetworkFailed},
	{"THM-REF", "theme", "A pinned theme commit no longer exists upstream.", []string{"Choose the theme pin again on page 6; the new commit and hash are shown before the build."}, RetryAsk, exitcode.SourceIntegrity},
	{"THM-INSTALL", "theme", "The WhiteSur installer failed.", []string{"Install sassc, libglib2.0-dev-bin and libxml2-utils in the build environment.", "See report/theme-install.log in the work directory."}, RetryResume, exitcode.BuildFailed},
	{"THM-EXT", "theme", "An extension does not support this GNOME Shell version.", []string{"Use the one-click fix: leave the extension out."}, RetryAsk, exitcode.CompatErrors},
	{"THM-DEFAULT", "theme", "The theme default was not applied in the booted image.", []string{"See the theme check in verify.json; report it with the diagnostics bundle."}, RetryNone, exitcode.VerifyFailed},
	{"WIN-VERSION", "wine", "The requested Wine version is not available for this Ubuntu release.", []string{"Pick one of the versions shown, or switch Wine off."}, RetryAsk, exitcode.CompatErrors},
	{"WIN-KEY", "wine", "The WineHQ key does not have the expected fingerprint.", []string{"Do not continue. Try again later; if it persists, report it."}, RetryNone, exitcode.SourceIntegrity},
	{"WIN-I386", "wine", "A 32-bit (i386) Wine package is missing.", []string{"Pick another Wine version, or use the 64-bit-only build on 26.04."}, RetryAsk, exitcode.BuildFailed},
	{"WIN-INSTALLER", "wine", "An installer did not match its expected hash.", []string{"Download the installer again from the vendor."}, RetryNone, exitcode.SourceIntegrity},
	{"ISO-SQUASH", "iso", "mksquashfs failed.", []string{"Check free disk space, then build again."}, RetryResume, exitcode.BuildFailed},
	{"ISO-XORRISO", "iso", "xorriso could not write the ISO.", []string{"Check free disk space and the volume label, then build again."}, RetryResume, exitcode.BuildFailed},
	{"ISO-SIZE", "iso", "The image is larger than the size limit.", []string{"Remove apps or switch on the lean profile."}, RetryNone, exitcode.BuildFailed},
	{"ISO-STRUCTURE", "iso", "The ISO's boot structure is not as expected.", []string{"Report it with the diagnostics bundle."}, RetryNone, exitcode.VerifyFailed},
	{"ISO-BOOT", "iso", "The ISO did not reach the desktop in the boot test.", []string{"Open the screenshot in the report; report it with the diagnostics bundle."}, RetryNone, exitcode.VerifyFailed},
	{"INP-INVALID", "input", "A name, version or label is not valid.", []string{"Fix the field marked on the page."}, RetryNone, exitcode.ValidationFailed},
}

// Lookup returns the entry for code.
func Lookup(code string) (Entry, bool) {
	for _, e := range Catalogue {
		if e.Code == code {
			return e, true
		}
	}
	return Entry{}, false
}

type rule struct {
	stage string // "" matches any stage
	re    *regexp.Regexp
	code  string
}

// Order matters: the first match wins, specific causes before stage defaults.
var rules = []rule{
	{"analyze", regexp.MustCompile(`(?i)unknown ISO layout`), "SRC-LAYOUT"},
	{"", regexp.MustCompile(`(?i)no space left on device`), "ENV-DISK"},
	{"", regexp.MustCompile(`(?i)temporary failure (in )?resolving|could not resolve host|name resolution`), "NET-DNS"},
	{"", regexp.MustCompile(`(?i)binds are still mounted|still mounted under|target is busy`), "BLD-MOUNTS"},
	{"", regexp.MustCompile(`(?i)held packages \(SC11\)`), "APT-HELD"},
	{"", regexp.MustCompile(`(?i)apt cannot resolve|unmet dependencies`), "APT-UNMET"},
	{"", regexp.MustCompile(`(?i)fingerprint`), "WIN-KEY"},
	{"wine", regexp.MustCompile(`(?i)not available|no candidate|madison`), "WIN-VERSION"},
	{"wine", regexp.MustCompile(`(?i):i386`), "WIN-I386"},
	{"", regexp.MustCompile(`(?i)bad signature|gpgv|signature (did not|does not) verify`), "SRC-SIG"},
	{"verify-source", regexp.MustCompile(`(?i)not listed|SHA256SUMS`), "SRC-ISO"},
	{"", regexp.MustCompile(`(?i)sha256 mismatch|checksum mismatch|hash mismatch`), "SRC-HASH"},
	{"fetch-pinned", regexp.MustCompile(`(?i)(reference|ref|commit).*(not found|is not a tree|unadvertised)|couldn't find remote ref`), "THM-REF"},
	{"fetch-pinned", regexp.MustCompile(`(?i)(curl|fetch|clone).*(fail|error)|timed out|connection`), "THM-FETCH"},
	{"", regexp.MustCompile(`(?i)\b(429|rate limit)\b`), "NET-RATE"},
	{"", regexp.MustCompile(`(?i)\b50[0-4]\b.*(error|gateway|unavailable)|server error`), "NET-5XX"},
	{"", regexp.MustCompile(`(?i)timed out|connection (reset|refused)`), "NET-TIMEOUT"},
	{"theme", regexp.MustCompile(`.`), "THM-INSTALL"},
	{"", regexp.MustCompile(`(?i)permission denied|operation not permitted|a password is required|sudo:`), "ENV-PERM"},
	{"squash", regexp.MustCompile(`.`), "ISO-SQUASH"},
	{"iso", regexp.MustCompile(`.`), "ISO-XORRISO"},
	{"extract", regexp.MustCompile(`(?i)missing layer|install-sources`), "SRC-LAYOUT"},
}

// Classify maps a failed stage and its log tail to a catalogue entry (BLD-STAGE when nothing
// more specific matches).
func Classify(stage string, logTail []string) Entry {
	text := strings.Join(logTail, "\n")
	for _, r := range rules {
		if (r.stage == "" || r.stage == stage) && r.re.MatchString(text) {
			e, _ := Lookup(r.code)
			return e
		}
	}
	e, _ := Lookup("BLD-STAGE")
	return e
}

// Markdown renders the catalogue as docs/errors.md.
func Markdown() string {
	var b strings.Builder
	b.WriteString("# Error catalogue\n\nGenerated from `internal/errcat` (do not edit by hand; run `UPDATE_DOCS=1 go test ./internal/errcat`).\n")
	b.WriteString("Retry policies: `backoff` retries automatically with jitter and a hard cap; `stale-cache` falls back to the cached copy marked stale; `resume` means fix and build again (finished stages are skipped); `show-options` stops and shows choices; `none` needs the user.\n\n")
	b.WriteString("| Code | Area | Message | What to do | Retry | Exit |\n|---|---|---|---|---|---|\n")
	for _, e := range Catalogue {
		b.WriteString("| " + e.Code + " | " + e.Area + " | " + e.Message + " | " + strings.Join(e.Fix, " ") + " | " + e.Retry + " | " + itoa(e.Exit) + " |\n")
	}
	return b.String()
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	s := ""
	for n > 0 {
		s = string(rune('0'+n%10)) + s
		n /= 10
	}
	return s
}
