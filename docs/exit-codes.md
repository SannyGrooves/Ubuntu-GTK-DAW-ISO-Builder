# isobuilder-cli exit codes

These codes are stable. Scripts may rely on them. `internal/exitcode` is the source; a test keeps this table in step.

| Code | Meaning |
|---:|---|
| 0 | success |
| 1 | failure |
| 2 | bad command line |
| 10 | a preflight check failed |
| 11 | project or recipe input is invalid |
| 12 | compatibility checker found blocking errors |
| 13 | recipe not written: confirmation missing |
| 14 | signature or hash check failed |
| 15 | network failed and no usable cache |
| 16 | another build is using this project |
| 17 | the source ISO's layout matches no known release profile |
| 20 | a build stage failed |
| 21 | ISO built, a verification check failed |
| 22 | ISO built, a required verification check could not run or was not ready |
| 30 | cancelled |
| 70 | internal error |

Code 22 counts only **required** checks (D-035). Checks that need real hardware (CPU governor, PipeWire quantum, latency) and the manual installer test are listed with their reasons but do not make a VM build return 22. A check that is "not ready" (the live session did not come up within the boot check's readiness gate) counts as not run.
