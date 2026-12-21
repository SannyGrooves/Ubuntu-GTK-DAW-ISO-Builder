#!/usr/bin/env bash
# Move a project's build cache between machines as one archive with a checksum list (v2 U4,
# D-031), for example from a PC that can reach WineHQ to one that cannot.
#   cache.sh build.json export FILE   writes FILE (tar: CACHE-SHA256SUMS, then the cache)
#   cache.sh build.json import FILE   checks every file against CACHE-SHA256SUMS, then replaces
#                                     the matching cache entries
# Run by "isobuilder-cli cache export|import" inside the build sandbox. The list only catches
# damage in transit: the build checks each entry again on its own terms (signed index, sha256,
# git objects) before using it.
STAGE=cache
# shellcheck source=lib.sh
. "$(dirname "$0")/lib.sh"
op="${2:?export or import}"
file="${3:?archive file}"
sums="CACHE-SHA256SUMS"
case "${op}" in
  export)
    tmp=$(mktemp -d)
    trap 'rm -rf "${tmp}"' EXIT
    # Top-level links (id -> id-<sha>) are made again by 15-fetch.sh, so only real entries go in.
    mapfile -t top < <(cd "${CACHE}" && find . -mindepth 1 -maxdepth 1 ! -type l ! -name '*.part' -printf '%P\n' | sort)
    [ "${#top[@]}" -gt 0 ] || die "the cache is empty; build once (or run the fetch stage) first"
    progress running "checksums of ${#top[@]} cache entries"
    (cd "${CACHE}" && find "${top[@]}" -type f -print0 | sort -z | xargs -0 sha256sum) > "${tmp}/${sums}"
    progress running "write the archive"
    tar -cf "${file}.part" -C "${tmp}" "${sums}" -C "${CACHE}" "${top[@]}" || die "cannot write ${file}"
    chmod 0644 "${file}.part"
    mv -f "${file}.part" "${file}"
    progress passed "$(wc -l < "${tmp}/${sums}") files, $(du -h "${file}" | cut -f1)"
    ;;
  import)
    [ -r "${file}" ] || die "cannot read ${file}"
    d="${WORK}/cache-import"
    rm -rf "${d}"; mkdir -p "${d}"
    trap 'rm -rf "${d}"' EXIT
    progress running "unpack"
    # GNU tar refuses member names with "..", and keeps absolute names inside the folder.
    tar -xf "${file}" -C "${d}" --no-same-owner || die "not a readable cache archive: ${file}"
    [ -f "${d}/${sums}" ] || die "not a cache archive (no ${sums}): ${file}"
    # No link may point outside the archive.
    python3 -I - "${d}" <<'PY' || die "the cache archive has a link that points outside it"
import os, sys
root = os.path.realpath(sys.argv[1])
for dp, dn, fn in os.walk(root):
    for n in dn + fn:
        p = os.path.join(dp, n)
        if os.path.islink(p) and not os.path.realpath(p).startswith(root + os.sep):
            sys.exit(1)
PY
    progress running "check $(wc -l < "${d}/${sums}") files"
    bad=$(cd "${d}" && { sha256sum -c --quiet "${sums}" 2>/dev/null || true; } | sed -n 's/: FAILED.*$//p' | head -5)
    (cd "${d}" && sha256sum -c --quiet --status "${sums}") || die "sha256 mismatch in the imported cache: ${bad:-files missing}"
    extra=$(cd "${d}" && comm -13 <(sed -E 's/^[0-9a-f]{64} [ *]//' "${sums}" | sort) \
      <(find . -mindepth 1 -type f ! -name "${sums}" -printf '%P\n' | sort) | head -5)
    [ -z "${extra}" ] || die "sha256 mismatch in the imported cache: files not in ${sums}: ${extra//$'\n'/, }"
    n=0
    while IFS= read -r e; do
      rm -rf "${CACHE:?}/${e}"
      mv "${d}/${e}" "${CACHE}/${e}"
      n=$((n + 1))
    done < <(cd "${d}" && find . -mindepth 1 -maxdepth 1 ! -name "${sums}" -printf '%P\n')
    progress passed "${n} cache entries imported; the build checks each again before use"
    ;;
  *) die "unknown cache operation ${op}" ;;
esac
