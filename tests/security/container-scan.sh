#!/usr/bin/env bash
# ═══════════════════════════════════════════════════════════════════════════════
# container-scan.sh — Trivy πάνω σε ΟΛΑ τα project-built Docker images (OS
# packages + language deps ήδη ψημένα μέσα στο image, όχι μόνο go.mod/package.json).
# Καλύπτει CVEs που ένα source-level scan (dependency-scan.sh) δεν βλέπει καθόλου —
# π.χ. musl/OS package CVEs στη βάση alpine/nginx/distroless, ή ένα go.mod fix που
# ξέχασε να γίνει rebuild.
#
# Χρησιμοποιεί Trivy μέσω Docker (δεν χρειάζεται τοπική εγκατάσταση binary).
# Σκανάρει μόνο images που ήδη υπάρχουν τοπικά (docker images) — αν λείπει κάποιο,
# χτίσ' το πρώτα (./deploy/scripts/run-stack.sh backend|frontend build).
# ═══════════════════════════════════════════════════════════════════════════════
set -uo pipefail

if ! command -v docker >/dev/null 2>&1; then
  echo "docker δεν είναι διαθέσιμο — απαιτείται για το Trivy scan." >&2
  exit 1
fi

mapfile -t IMAGES < <(docker images --format '{{.Repository}}:{{.Tag}}' | grep '^opekepe-hlf-' | sort -u)

if [ "${#IMAGES[@]}" -eq 0 ]; then
  echo "Δεν βρέθηκαν τοπικά opekepe-hlf-* images — χτίσε πρώτα:" >&2
  echo "  ./deploy/scripts/run-stack.sh backend build" >&2
  echo "  ./deploy/scripts/run-stack.sh frontend" >&2
  exit 1
fi

fail=0
for img in "${IMAGES[@]}"; do
  echo "== ${img} =="
  if ! docker run --rm \
      -v /var/run/docker.sock:/var/run/docker.sock \
      -v trivy-cache:/root/.cache/ \
      aquasec/trivy:latest image \
      --severity HIGH,CRITICAL --scanners vuln --quiet --exit-code 1 "${img}"; then
    fail=1
  fi
  echo
done

if [ "${fail}" -eq 0 ]; then
  echo "container-scan: OK — καμία HIGH/CRITICAL ευπάθεια σε ${#IMAGES[@]} images."
  exit 0
else
  echo "container-scan: ΒΡΕΘΗΚΑΝ ευπάθειες — βλ. παραπάνω." >&2
  exit 1
fi
