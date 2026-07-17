#!/usr/bin/env bash
# ═══════════════════════════════════════════════════════════════════════════════
# gosec.sh — Go SAST (hardcoded creds, SQL injection, weak crypto, κ.λπ.),
# read-only ανάλυση πάνω στα δύο Go modules. Δεν εγκαθιστά/γράφει τίποτα μέσα
# στα backends/ ή chaincodes/ — μόνο διαβάζει.
# ═══════════════════════════════════════════════════════════════════════════════
set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT_DIR="$(cd "${SCRIPT_DIR}/../.." && pwd)"

if ! command -v gosec >/dev/null 2>&1; then
  echo "gosec δεν είναι εγκατεστημένο — τρέξε:"
  echo "  go install github.com/securego/gosec/v2/cmd/gosec@latest"
  exit 1
fi

# -exclude=G104: G104 (unhandled errors) is gosec's duplicate of errcheck, which
# golangci-lint already runs in tests/static-analysis with proper inline-directive
# support. The flagged sites are deliberate fire-and-forget composite-index writes,
# each already marked `//nolint:errcheck` at its source line; re-reporting them here
# under a directive syntax gosec-standalone doesn't read would be noise. All other
# gosec SAST rules stay enabled; genuine false positives are documented inline with
# `// #nosec Gxxx -- reason` (honored by both gosec and golangci-lint's gosec).
fail=0
for mod in backends chaincodes; do
  echo "== ${mod}/ =="
  if ! (cd "${ROOT_DIR}/${mod}" && gosec -quiet -exclude=G104 ./...); then
    fail=1
  fi
done

echo
if [ "${fail}" -eq 0 ]; then
  echo "gosec: OK — καμία εύρεση."
  exit 0
else
  echo "gosec: ΒΡΕΘΗΚΑΝ ευρήματα — βλ. παραπάνω." >&2
  exit 1
fi
