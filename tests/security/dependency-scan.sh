#!/usr/bin/env bash
# ═══════════════════════════════════════════════════════════════════════════════
# dependency-scan.sh — γνωστά CVEs στα dependencies (Go + npm), read-only.
#
#   Go:  govulncheck πάνω στα δύο Go modules (backends/, chaincodes/) — ψάχνει
#        CVEs σε ΚΩΔΙΚΟ που όντως καλείται (call-graph aware, όχι απλά «είναι στο
#        go.sum»).
#   npm: `npm audit` σε κάθε frontend που έχει δικό του package.json. Οι
#        taxisnet-mock-portal/ (static nginx) και wallet-extension/ (plain JS,
#        χωρίς npm deps) δεν έχουν τι να σκαναριστεί — παραλείπονται σκόπιμα.
# ═══════════════════════════════════════════════════════════════════════════════
set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT_DIR="$(cd "${SCRIPT_DIR}/../.." && pwd)"

fail=0

echo "== Go: govulncheck =="
if ! command -v govulncheck >/dev/null 2>&1; then
  echo "  govulncheck δεν είναι εγκατεστημένο — τρέξε:"
  echo "    go install golang.org/x/vuln/cmd/govulncheck@latest"
  fail=1
else
  for mod in backends chaincodes; do
    echo "  --- ${mod}/ ---"
    if ! (cd "${ROOT_DIR}/${mod}" && govulncheck ./...); then
      fail=1
    fi
  done
fi

echo
echo "== npm audit =="
for dir in "${ROOT_DIR}"/frontends/*/; do
  [ -f "${dir}/package.json" ] || continue
  name="$(basename "${dir}")"
  echo "  --- ${name} ---"
  if ! (cd "${dir}" && npm audit --audit-level=high); then
    fail=1
  fi
done

echo
if [ "${fail}" -eq 0 ]; then
  echo "dependency-scan: OK — καμία high/critical ευπάθεια."
  exit 0
else
  echo "dependency-scan: ΒΡΕΘΗΚΑΝ ζητήματα — βλ. παραπάνω." >&2
  exit 1
fi
