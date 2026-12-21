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
| 22 | ISO built, a verification check could not run |
| 30 | cancelled |
| 70 | internal error |
