# v2 U1: Safe engine runs (sandbox runner and project lock)

## Goal
After this phase, a crash, kill or cancel of a build leaves no mounts and no running processes behind, and two builds of the same project cannot run at the same time.

## Scope
- `engine/run-sandboxed.sh` (new);
- `engine/lib.sh` (enters the sandbox);
- `engine/embed.go`;
- `internal/build/sandbox.go` (new), `build.go` (stage kill before chroot-down);
- `internal/workflow` (lock around `new`, `build` and `check --simulate`);
- `internal/exitcode` and `docs/exit-codes.md` (code 16);
- `internal/host/hosttest` (fake keeper);
- `scripts/ci/sandbox-test.sh` and a CI step.

## What's done
- [x] Sandbox keeper: `flock` on `<work>/.lock`, then one private mount and PID namespace per build. Its init waits for EOF on stdin (D-023).
- [x] Every engine script re-enters the namespace through `lib.sh` (`nsenter`). A script started outside a sandbox stops with a plain message. `ISOBUILDER_SANDBOX=0` is for manual debugging only.
- [x] Project lock: a second build exits **16** and names the holder (PID, host, start time).
- [x] Cancel and failure: every process in the namespace except its init is killed before chroot-down (P15).
- [x] Unit tests: lock ready and unlock, lock refused, keeper failure, and stage kill before chroot-down (`internal/build/sandbox_test.go`, run with `-race -count=5`).
- [x] Integration test as root, `scripts/ci/sandbox-test.sh`, also run in CI on `ubuntu-latest`. It covers:
  - the keeper reports ready;
  - a second keeper is refused;
  - stage mounts exist only inside the namespace;
  - SIGKILL of a stage leaves no host mount;
  - the cancel kill empties the namespace;
  - closing stdin ends the namespace and frees the lock.

## Errors encountered
| Symptom | Cause | Fix |
|---|---|---|
| Integration test: `kill -- -1` through `nsenter` left the stage's `bash` and `sleep` running | `kill(-1)` from the entered process did not reach them | The kill walks `/proc` inside the namespace and kills every PID except 1 and itself |
| Integration test: `grep /proc/self/mounts` failed after `nsenter --mount` | The namespace has its own `/proc` (`--mount-proc`), so a process outside its PID namespace has no `/proc/self` there | Enter with `--mount --pid` |
| Unit tests: "sandbox ended before it was ready" instead of "locked" | The keeper exited before its output was read (race) | `Lock` waits for the reader to finish before deciding |

## Incompatibilities found and the fallback chosen
- **No stale locks.** The plan's stale-lock detection and `--force-unlock` are not needed: a `flock` is released by the kernel when its holder dies (D-023).
- **A zombie is left after a stage is killed.** It stays in the namespace until the namespace ends, because its parent `nsenter` is outside the namespace and the namespace init does not reap it. A zombie holds no mounts or files, so this is harmless.

## Open items
- WSL2 (V1, V2): `unshare`, `nsenter` and `flock` through `wsl.exe`, and whether killing `wsl.exe` closes the keeper's stdin. **Not run** until U8.

## Test evidence
Real 24.04.5.1 work dir, project `studio-desk` (U0 settings), CLI built from this branch:

| Test | Result |
|---|---|
| SIGKILL of the builder during chroot-up, theme, audio, legacy, apps (`scripts/ci/crash-loop.sh`, one resumed run per stage) | each time: host mounts under the work dir **0**, engine processes **0**, lock **free** |
| Ctrl+C during theme (fresh run, `--resume=false`) | exit **30**, "build cancelled; the chroot binds were released", 0 mounts, 0 processes, lock free |
| Second build while one runs | exit **16**: "the work directory … is in use by pid 12242 on vm since 2026-12-14T16:30:19Z" |
| Full build with BIOS and UEFI boots after the cancel (resumed) | **62 passed, 0 failed, 7 not run**, identical to U0; boots 521 s / 511 s; afterwards 0 mounts, 0 processes |

## Exit criteria
| Criterion | Status |
|---|---|
| No mount survives a SIGKILL in any stage | **Met on Linux** for the chroot stages above and the integration test; WSL2 in U8 |
| The second concurrent build is refused with the documented code | **Met** (16) |
| A real 24.04 build meets rule 12 | **Met** (62 / 0 / 7, same as the U0 baseline) |

Evidence: `docs/evidence/v2/u1/`.

The ISO SHA-256 differs from U0 (`7af80b62…`), as expected while apt packages float (P3, U4).

The regression build ran with a CLI built before the `Lock` race fix. That fix touches only how the lock's reply is read; the engine and the stages are the same.
