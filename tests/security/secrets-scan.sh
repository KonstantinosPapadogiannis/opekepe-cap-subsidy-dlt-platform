#!/usr/bin/env bash
# ═══════════════════════════════════════════════════════════════════════════════
# secrets-scan.sh — gitleaks πάνω σε ΟΛΟ το git history (όχι μόνο working tree),
# read-only. Ψάχνει hardcoded API keys/tokens/private keys/passwords που τυχόν
# committαρίστηκαν σε οποιοδήποτε σημείο του ιστορικού, ακόμα κι αν έχουν πλέον
# διαγραφεί από το HEAD.
#
# Χρησιμοποιεί gitleaks μέσω Docker (δεν χρειάζεται τοπική εγκατάσταση binary).
# ═══════════════════════════════════════════════════════════════════════════════
set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT_DIR="$(cd "${SCRIPT_DIR}/../.." && pwd)"

if ! command -v docker >/dev/null 2>&1; then
  echo "docker δεν είναι διαθέσιμο — απαιτείται για το gitleaks scan." >&2
  exit 1
fi

if docker run --rm -v "${ROOT_DIR}:/repo" zricethezav/gitleaks:latest \
    detect --source=/repo -v --redact; then
  echo "secrets-scan: OK — κανένα secret δεν βρέθηκε στο git history."
  exit 0
else
  echo "secrets-scan: ΒΡΕΘΗΚΑΝ πιθανά secrets — βλ. παραπάνω." >&2
  exit 1
fi
