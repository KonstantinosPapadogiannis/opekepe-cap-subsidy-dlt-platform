#!/usr/bin/env bash
# ═══════════════════════════════════════════════════════════════════════════════
# run.sh — στατική ανάλυση, read-only (καμία εκτέλεση stack): golangci-lint (Go)
# + eslint ανά frontend (ήδη devDependency στο κάθε frontend, δεν προσθέτουμε
# δικό μας) + shellcheck (ΟΛΟ το deploy/ + τα ίδια τα tests/ scripts).
# ═══════════════════════════════════════════════════════════════════════════════
set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT_DIR="$(cd "${SCRIPT_DIR}/../.." && pwd)"

fail=0

# ══════════════════════════════════════════════════════════════════════════════
# PLANE INVARIANTS — the architecture, made checkable.
#
# The system is three planes with ONE permitted direction of dependency:
#
#     EXTERNAL  ←  CONNECTOR  →  CONSORTIUM
#
#   external/   the organisations' own registries (tax, cadastre, core banking,
#               national reserve, ΛΠΙΣ). They pre-date the blockchain and must
#               never learn it exists.
#   backends/   the connectors: mTLS gateway, event listeners, REST for the
#               portal. They must never hold a database credential.
#
# The go.mod files already block the obvious mistake — external/go.mod does not
# require fabric-gateway, so importing the Fabric SDK there does not compile.
# That is NOT sufficient: it does not stop a dependency arriving transitively,
# and it does not stop someone opening a socket by hand. `go list -deps` reports
# the REAL transitive import closure, so these four checks are what actually
# holds the architecture in place.
#
# Without them the split is a naming convention, and naming conventions last
# exactly until the first deadline.
# ══════════════════════════════════════════════════════════════════════════════
echo "== plane invariants (EXTERNAL ← CONNECTOR → CONSORTIUM) =="

# The Go toolchain is often installed outside a login shell's PATH
# (/usr/local/go/bin is the standard tarball location and no distro adds it).
# Without this, every `go list` below returned nothing, the two negative checks
# passed vacuously, and only the positive controls noticed — reporting "the
# connectors no longer import Fabric", which is a true statement about an empty
# list and a completely misleading one about the repository.
# ΚΑΙ ΤΑ ΔΥΟ, όχι το πρώτο που ταιριάζει: το `go` έρχεται από το tarball σε
# /usr/local/go/bin, ενώ ό,τι εγκαθιστά το ίδιο το `go install` (golangci-lint)
# προσγειώνεται στο $GOBIN — δηλαδή σε ΑΛΛΟΝ κατάλογο. Ένα `break` στο πρώτο
# εύρημα βρίσκει τον compiler και χάνει τα εργαλεία, οπότε ο linter αναφέρεται ως
# «μη εγκατεστημένος» ενώ είναι εγκατεστημένος.
for _gobin in /usr/local/go/bin /usr/lib/go/bin "$(go env GOBIN 2>/dev/null)" "${GOPATH:-${HOME}/go}/bin"; do
  [ -n "${_gobin}" ] && [ -d "${_gobin}" ] && case ":${PATH}:" in
    *":${_gobin}:"*) : ;;
    *) PATH="${PATH}:${_gobin}"; export PATH ;;
  esac
done
if ! command -v go >/dev/null 2>&1; then
  echo "  FAIL: το Go toolchain δεν βρέθηκε — οι έλεγχοι επιπέδων δεν μπορούν να τρέξουν"
  fail=1
fi

# stderr is kept: a `go list` that fails must look different from one that
# legitimately returns nothing.
_deps() { (cd "${ROOT_DIR}/$1" && GOWORK=off go list -deps ./... 2>/dev/null || echo "__GO_LIST_FAILED__"); }

# ── ΚΑΘΕ MODULE ΣΤΕΚΕΤΑΙ ΜΟΝΟ ΤΟΥ ────────────────────────────────────────────
# GOWORK=off είναι ΑΚΡΙΒΩΣ ο τρόπος που χτίζουν τα images: κάθε Dockerfile
# χτίζει μέσα στο δικό του module, χωρίς τον workspace. Αν σπάσει εδώ, σπάει και
# στο docker build — αλλά εκεί το σφάλμα εμφανίζεται στη μέση ενός deployment.
#
# Η συνηθέστερη αιτία είναι ένα `go work sync`: γράφει στα go.mod τις εκδόσεις
# που επέλεξε ο workspace χωρίς να ενημερώσει τα go.sum. Βλ. το σχόλιο στο
# go.work. Η διόρθωση είναι πάντα ανά module: (cd <m> && GOWORK=off go mod tidy)
for _m in backends external chaincodes; do
  if ! _out="$( (cd "${ROOT_DIR}/${_m}" && GOWORK=off go build ./... ) 2>&1 )"; then
    echo "  FAIL: το module ${_m} ΔΕΝ χτίζει μόνο του (GOWORK=off) — έτσι χτίζουν τα images:"
    echo "${_out}" | head -5 | sed 's/^/          /'
    fail=1
  else
    echo "  ok: ${_m} χτίζει standalone (GOWORK=off, όπως το image)"
  fi
done

if _deps backends | grep -q 'jackc/pgx'; then
  echo "  FAIL: the CONNECTOR plane pulls in a Postgres driver."
  echo "        A connector must reach its organisation's registry over /v1 —"
  echo "        it holds the org's MSP signing key and must not also hold its"
  echo "        database credentials. Offending import chain:"
  (cd "${ROOT_DIR}/backends" && GOWORK=off go list -deps ./... | grep 'jackc/pgx' | sed 's/^/          /')
  fail=1
else
  echo "  ok: connectors have no database driver"
fi

if _deps external | grep -q 'hyperledger'; then
  echo "  FAIL: the EXTERNAL plane depends on Hyperledger Fabric."
  echo "        The ΑΑΔΕ's tax registry existed decades before this consortium"
  echo "        and must not know it exists. Offending import chain:"
  (cd "${ROOT_DIR}/external" && GOWORK=off go list -deps ./... | grep 'hyperledger' | sed 's/^/          /')
  fail=1
else
  echo "  ok: external registries have no Fabric dependency"
fi

# Positive controls: if these ever stop matching, the checks above have gone
# vacuous (e.g. a rename made `go list` return nothing) and would silently pass.
_deps backends | grep -q 'hyperledger' \
  || { echo "  FAIL: connectors do not import Fabric — either the plane broke or 'go list' did"; fail=1; }
_deps external | grep -q 'jackc/pgx' \
  || { echo "  FAIL: external registries do not import pgx — either the plane broke or 'go list' did"; fail=1; }

if grep -rn 'Getenv("DATABASE_URL")' "${ROOT_DIR}/backends" --include='*.go' | grep -q .; then
  echo "  FAIL: a connector reads DATABASE_URL:"
  grep -rn 'Getenv("DATABASE_URL")' "${ROOT_DIR}/backends" --include='*.go' | sed 's/^/          /'
  fail=1
else
  echo "  ok: no connector reads DATABASE_URL"
fi

echo
echo "== golangci-lint (backends/, external/, chaincodes/) =="
if ! command -v golangci-lint >/dev/null 2>&1; then
  echo "  golangci-lint δεν είναι εγκατεστημένο — τρέξε:"
  echo "    go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@latest"
  fail=1
else
  for mod in backends external chaincodes; do
    echo "  --- ${mod}/ ---"
    if ! (cd "${ROOT_DIR}/${mod}" && golangci-lint run --config "${SCRIPT_DIR}/.golangci.yml" ./...); then
      fail=1
    fi
  done
fi

echo
echo "== eslint (ανά frontend, δικό του τοπικό eslint) =="
for dir in "${ROOT_DIR}"/frontends/*/; do
  name="$(basename "${dir}")"
  if ! grep -q '"lint"' "${dir}/package.json" 2>/dev/null; then
    echo "  --- ${name}: χωρίς npm run lint, παράλειψη ---"
    continue
  fi
  echo "  --- ${name} ---"
  if ! (cd "${dir}" && npm run --silent lint); then
    fail=1
  fi
done

echo
echo "== shellcheck (deploy/, tests/) =="
# The binary if it is installed; otherwise the pinned image — docker is already a
# hard requirement of this repository, so "not installed locally" is a reason to
# run it differently, not a reason to skip the check and call the run green.
_shellcheck() {
  if command -v shellcheck >/dev/null 2>&1; then
    shellcheck "$@"
  else
    docker run --rm -v "${ROOT_DIR}:/mnt" -w /mnt \
      "koalaman/shellcheck:${SHELLCHECK_VERSION:-stable}" "$@"
  fi
}

if ! command -v shellcheck >/dev/null 2>&1 && ! docker info >/dev/null 2>&1; then
  echo "  ούτε shellcheck ούτε docker — τρέξε: apt install shellcheck"
  fail=1
else
  command -v shellcheck >/dev/null 2>&1 || echo "  (μέσω docker: koalaman/shellcheck)"
  # ΟΛΟ το deploy/, όχι ένας υποφάκελος: ο orchestrator (ctl), τα βήματα
  # (steps/), οι βιβλιοθήκες (lib/), οι γεννήτριες (gen/) και τα εργαλεία του
  # φορέα (org/) είναι εξίσου κώδικας παραγωγής. Ο παλιός κατάλογος έδειχνε στο
  # deploy/scripts, που δεν υπάρχει πια — άρα το shellcheck έτρεχε πάνω σε
  # ΚΑΝΕΝΑ αρχείο deploy και περνούσε σιωπηλά.
  # Repo-RELATIVE paths: the docker variant mounts the repo at /mnt, so an
  # absolute host path would not exist inside the container.
  mapfile -t sh_files < <(cd "${ROOT_DIR}" && find deploy tests \
    -name node_modules -prune -o -name '*.sh' -type f -print | sort)
  # `ctl` is the entry point and has no .sh suffix, so the glob above misses it.
  sh_files+=(deploy/ctl)
  # -x: follow `source`d sibling libraries (lib/*.sh) instead of reporting SC1091.
  # --severity=warning: fail on genuine bugs (warning/error) but let purely
  # advisory info/style notes (e.g. SC2015 intentional A&&B||C logging idioms,
  # SC2004 cosmetic arithmetic) through — verified-benign false positives are
  # documented with inline `# shellcheck disable=CODE` directives at their site.
  if ! (cd "${ROOT_DIR}" && _shellcheck -x --severity=warning "${sh_files[@]}"); then
    fail=1
  fi
fi

echo
if [ "${fail}" -eq 0 ]; then
  echo "static-analysis: OK."
  exit 0
else
  echo "static-analysis: ΒΡΕΘΗΚΑΝ ζητήματα — βλ. παραπάνω." >&2
  exit 1
fi
