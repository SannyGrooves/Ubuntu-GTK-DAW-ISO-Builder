// Package exitcode holds the stable exit codes of isobuilder-cli (brief section 9).
// The table is documented in docs/exit-codes.md; change both together.
package exitcode

const (
	OK               = 0  // success
	Failure          = 1  // generic failure not covered below
	Usage            = 2  // bad command line
	PreflightFailed  = 10 // a preflight check failed
	ValidationFailed = 11 // project or recipe input is invalid
	CompatErrors     = 12 // the compatibility checker found blocking errors
	NotConfirmed     = 13 // recipe write refused: the confirmation gate was not passed
	SourceIntegrity  = 14 // signature or hash check failed on fetched data
	NetworkFailed    = 15 // network error after all retries, and no usable cache
	Busy             = 16 // another build holds the project's work dir (D-023)
	UnknownLayout    = 17 // the source ISO matches no known release profile (D-030)
	BuildFailed      = 20 // a build stage failed
	VerifyFailed     = 21 // the ISO was built but a verification check failed
	VerifyIncomplete = 22 // the ISO was built, a required check could not run or was not ready, none failed (D-035)
	Cancelled        = 30 // the user cancelled
	Internal         = 70 // a bug
)

// Describe returns the one-line meaning of a code, for help text and the docs test.
func Describe(code int) string {
	switch code {
	case OK:
		return "success"
	case Failure:
		return "failure"
	case Usage:
		return "bad command line"
	case PreflightFailed:
		return "a preflight check failed"
	case ValidationFailed:
		return "project or recipe input is invalid"
	case CompatErrors:
		return "compatibility checker found blocking errors"
	case NotConfirmed:
		return "recipe not written: confirmation missing"
	case SourceIntegrity:
		return "signature or hash check failed"
	case NetworkFailed:
		return "network failed and no usable cache"
	case Busy:
		return "another build is using this project"
	case UnknownLayout:
		return "the source ISO's layout matches no known release profile"
	case BuildFailed:
		return "a build stage failed"
	case VerifyFailed:
		return "ISO built, a verification check failed"
	case VerifyIncomplete:
		return "ISO built, a required verification check could not run or was not ready"
	case Cancelled:
		return "cancelled"
	case Internal:
		return "internal error"
	}
	return "unknown"
}

// All lists every defined code in ascending order.
func All() []int {
	return []int{OK, Failure, Usage, PreflightFailed, ValidationFailed, CompatErrors, NotConfirmed,
		SourceIntegrity, NetworkFailed, Busy, UnknownLayout, BuildFailed, VerifyFailed, VerifyIncomplete, Cancelled, Internal}
}
