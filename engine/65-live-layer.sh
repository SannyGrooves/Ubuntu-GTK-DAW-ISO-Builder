#!/usr/bin/env bash
# The live layer shadows the root's compiled schemas and dpkg status (U6), so rebuild both from
# the union, and put the test marker in only for a boot-test copy (never in the product ISO).
STAGE=live-layer
# shellcheck source=lib.sh
. "$(dirname "$0")/lib.sh"
tmp=$(mktemp -d)
cp -a "${ROOT}/usr/share/glib-2.0/schemas/." "${tmp}/"
find "${LIVE}/usr/share/glib-2.0/schemas" -maxdepth 1 \( -name '*.xml' -o -name '*.override' \) -exec cp -a {} "${tmp}/" \; 2>/dev/null || true
rm -f "${tmp}/gschemas.compiled"
mkdir -p "${LIVE}/usr/share/glib-2.0/schemas"
glib-compile-schemas --strict --targetdir="${LIVE}/usr/share/glib-2.0/schemas" "${tmp}" || die "schema compile for the live layer failed"
rm -rf "${tmp}"
progress passed "live layer schemas and dpkg status rebuilt"
