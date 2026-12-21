#!/usr/bin/env bash
# Fetch every pinned input into the cache and check it (rule 4, D-004): git sources by the full
# commit SHA (init + fetch <sha> + checkout FETCH_HEAD, never a branch), files by sha256, keys by
# fingerprint, and a third-party apt repository's packages (WineHQ) through its signed index
# (lib/aptcache.py, D-031). A cached copy is used only when it checks out (section 7, Failure);
# a cached git checkout or apt cache that no longer matches stops the build (exit 14) instead of
# being fetched again, because it may have been tampered with. With a full cache this stage needs
# no network, so a cache moved with "isobuilder-cli cache import" builds offline.
STAGE=fetch-pinned
# shellcheck source=lib.sh
. "$(dirname "$0")/lib.sh"
curl_get() { curl --proto '=https' --tlsv1.2 -fsSL --retry 4 --retry-delay 3 --connect-timeout 20 -o "$2" "$1"; }
n=0
while IFS= read -r pin; do
  [ -n "${pin}" ] || continue
  id=$(printf '%s' "${pin}" | python3 -I -c 'import json,sys; print(json.load(sys.stdin)["id"])')
  kind=$(printf '%s' "${pin}" | python3 -I -c 'import json,sys; print(json.load(sys.stdin).get("kind",""))')
  url=$(printf '%s' "${pin}" | python3 -I -c 'import json,sys; print(json.load(sys.stdin)["url"])')
  commit=$(printf '%s' "${pin}" | python3 -I -c 'import json,sys; print(json.load(sys.stdin).get("commit",""))')
  sha=$(printf '%s' "${pin}" | python3 -I -c 'import json,sys; print(json.load(sys.stdin).get("sha256",""))')
  fpr=$(printf '%s' "${pin}" | python3 -I -c 'import json,sys; print(json.load(sys.stdin).get("fingerprint",""))')
  case "${kind}" in
    git)
      dir="${CACHE}/${id}-${commit}"
      if [ -d "${dir}/.git" ] && [ "$(git -C "${dir}" rev-parse HEAD 2>/dev/null)" = "${commit}" ]; then
        progress running "${id}: cached ${commit:0:12}"
        # Every object hashes to its name, and the checked-out files are the pinned commit's.
        git -C "${dir}" fsck --no-progress --no-dangling > /dev/null 2>&1 \
          || die "${id}: sha256 mismatch: the cached git objects are damaged (${dir}); remove it to fetch again"
        git -C "${dir}" diff --quiet HEAD -- \
          || die "${id}: sha256 mismatch: cached files differ from commit ${commit} (${dir}); remove it to fetch again"
      else
        progress running "${id}: fetch ${commit:0:12}"
        rm -rf "${dir}"
        git init -q "${dir}"
        git -C "${dir}" fetch -q --depth=1 "${url}" "${commit}" || die "${id}: cannot fetch pinned commit ${commit} from ${url}"
        git -C "${dir}" checkout -q FETCH_HEAD
      fi
      [ "$(git -C "${dir}" rev-parse HEAD)" = "${commit}" ] || die "${id}: checked-out commit differs from the pin"
      ln -sfn "${dir}" "${CACHE}/${id}"
      ;;
    file)
      ext="${url##*.}"; case "${url}" in *.tar.gz) ext=tar.gz ;; esac
      f="${CACHE}/${id}-${sha:0:16}.${ext}"
      if [ -f "${f}" ]; then
        # A cached file that no longer matches its pin is never replaced silently (D-031).
        [ "$(sha256_of "${f}")" = "${sha}" ] \
          || die "${id}: sha256 mismatch: the cached ${f} differs from the pin ${sha}; remove it to fetch again"
        progress running "${id}: cached"
      else
        progress running "${id}: download"
        curl_get "${url}" "${f}.part" || die "${id}: download failed: ${url}"
        mv "${f}.part" "${f}"
      fi
      got=$(sha256_of "${f}")
      [ "${got}" = "${sha}" ] || { rm -f "${f}"; die "${id}: sha256 ${got} does not match the pin ${sha}"; }
      ln -sfn "${f}" "${CACHE}/${id}.${ext}"
      ;;
    vendored)
      # A build of a pinned commit shipped inside the engine (engine/vendor, scripts/vendor):
      # used when the upstream source needs a compiler the build host does not have.
      z="${ENGINE_DIR}/vendor/${id}.zip"
      [ -f "${z}" ] || die "${id}: vendored file ${z} is missing"
      got=$(sha256_of "${z}")
      [ "${got}" = "${sha}" ] || die "${id}: sha256 ${got} does not match the pin ${sha}"
      dir="${CACHE}/${id}-${sha:0:16}"
      if [ -f "${dir}/.vendored-sha256" ] && [ "$(cat "${dir}/.vendored-sha256")" = "${sha}" ]; then
        progress running "${id}: cached"
      else
        progress running "${id}: unpack vendored build of ${commit:0:12}"
        rm -rf "${dir}"
        mkdir -p "${dir}"
        python3 -I -m zipfile -e "${z}" "${dir}" || die "${id}: cannot unpack ${z}"
        printf '%s' "${sha}" > "${dir}/.vendored-sha256"
      fi
      ln -sfn "${dir}" "${CACHE}/${id}"
      ;;
    key)
      f="${CACHE}/${id}.asc"
      fpr_of() { gpg --batch --quiet --show-keys --with-colons "$1" 2>/dev/null | awk -F: '$1=="fpr"{print $10; exit}'; }
      if [ -f "${f}" ] && [ "$(fpr_of "${f}")" = "${fpr}" ]; then
        progress running "${id}: cached ${fpr: -16}"
      else
        curl_get "${url}" "${f}.part" || die "${id}: download failed: ${url}"
        got=$(fpr_of "${f}.part")
        [ "${got}" = "${fpr}" ] || { rm -f "${f}.part"; die "${id}: key fingerprint ${got:-none} is not the pinned ${fpr}"; }
        mv "${f}.part" "${f}"
      fi
      # A keyring with only this key, for gpgv and apt (Signed-By).
      gpg --batch --yes --dearmor -o "${CACHE}/${id}.gpg" "${f}"
      ;;
    aptrepo)
      # The repository's packages for this build, resolved and checked through its signed index
      # with the key pin named in "key" (fetched earlier in this loop).
      keyid=$(printf '%s' "${pin}" | python3 -I -c 'import json,sys; print(json.load(sys.stdin)["key"])')
      [ -f "${CACHE}/${keyid}.gpg" ] || die "${id}: the key ${keyid} is not fetched"
      mapfile -t want < <(printf '%s' "${pin}" | python3 -I -c 'import json,sys; print("\n".join(json.load(sys.stdin)["packages"]))')
      suite=$(printf '%s' "${pin}" | python3 -I -c 'import json,sys; print(json.load(sys.stdin)["suite"])')
      archs=$(printf '%s' "${pin}" | python3 -I -c 'import json,sys; print(",".join(json.load(sys.stdin)["archs"]))')
      progress running "${id}: ${suite} ${want[*]}"
      msg=$(python3 -I "${ENGINE_DIR}/lib/aptcache.py" fetch "${CACHE}/${id}-${suite}" "${url}" "${suite}" "${archs}" \
        "${CACHE}/${keyid}.gpg" "${want[@]}" 2>&1) || die "${id}: ${msg}"
      progress running "${id}: ${msg}"
      ;;
    *) die "${id}: unknown pin kind '${kind}'" ;;
  esac
  printf '%s\n' "${pin}" >> "${STATE}/fetched.jsonl.new"
  n=$((n + 1))
done < <(jget pins)
mv -f "${STATE}/fetched.jsonl.new" "${STATE}/fetched.jsonl" 2>/dev/null || : > "${STATE}/fetched.jsonl"
progress passed "${n} pinned inputs checked"
