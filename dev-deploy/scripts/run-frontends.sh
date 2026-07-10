#!/bin/bash
# run-frontends.sh — OPEKEPE-HLF frontends dev launcher.
#
# Σηκώνει τα 8 Vite portals σε ΞΕΧΩΡΙΣΤΑ ports (καθένα default 5173 → strictPort),
# όλα μαζί (background) ή ένα-ένα (foreground με live logs/HMR).
#
# Χρήση:
#   ./run-frontends.sh up                 # όλα, background (logs → .frontend-logs/)
#   ./run-frontends.sh up <name>          # ένα, foreground (Ctrl-C για stop)
#   ./run-frontends.sh down [name]        # stop όλα / ένα
#   ./run-frontends.sh status             # port map + running state + URLs
#   ./run-frontends.sh logs <name>        # tail το background log ενός portal
#   ./run-frontends.sh install [name]     # npm install όλα / ένα (αν λείπει node_modules)
#   ./run-frontends.sh open               # τύπωσε (και άνοιξε) τα URLs
#
# Επιλογές (env):
#   REAL=1        # VITE_MOCK_MODE=false — σύνδεση σε πραγματικά backends αντί για mock
#                 # (σημ.: από host είναι exposed ΜΟΝΟ ο OPEKEPE backend στο :8090)
#   HOST=1        # bind σε 0.0.0.0 (πρόσβαση από LAN), αλλιώς μόνο localhost
#   <NAME>=       # names: opekepe aade regional ministry bank observer farmer dapp
#
# Παραδείγματα:
#   ./run-frontends.sh up                 # όλα σε mock mode
#   ./run-frontends.sh up opekepe         # μόνο το OPEKEPE portal, foreground
#   REAL=1 ./run-frontends.sh up opekepe  # OPEKEPE portal → πραγματικό backend :8090

set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT_DIR="$(cd "${SCRIPT_DIR}/../.." && pwd)"
FRONTENDS_DIR="${ROOT_DIR}/frontends"
LOG_DIR="${FRONTENDS_DIR}/.frontend-logs"
mkdir -p "${LOG_DIR}"

# ── Portal → dev port (καθένα strictPort ώστε να μη «γλιστράει» σε άλλο) ────────
# Σειρά = σειρά εκκίνησης.
PORTALS=(opekepe aade regional ministry bank observer farmer dapp)
declare -A DIR=(
  [opekepe]=opekepe-portal [aade]=aade-portal [regional]=regional-portal
  [ministry]=ministry-portal [bank]=bank-portal [observer]=observer-portal
  [farmer]=farmer-portal [dapp]=dapp
)
declare -A PORT=(
  [opekepe]=5173 [aade]=5174 [regional]=5175 [ministry]=5176
  [bank]=5177 [observer]=5178 [farmer]=5179 [dapp]=5180
)
# Πραγματικό backend REST base ανά org (μόνο ο OPEKEPE είναι exposed στο host).
declare -A REAL_API=( [opekepe]=http://localhost:8090 )

# ── Colours / helpers ──────────────────────────────────────────────────────────
if [ -t 1 ]; then G='\033[0;32m'; Y='\033[0;33m'; R='\033[0;31m'; B='\033[0;34m'; N='\033[0m'; else G=''; Y=''; R=''; B=''; N=''; fi
info()  { echo -e "${G}[frontends]${N} $*"; }
warn()  { echo -e "${Y}[frontends]${N} $*"; }
error() { echo -e "${R}[frontends]${N} $*" >&2; }
die()   { error "$*"; exit 1; }

pidfile() { echo "${LOG_DIR}/$1.pid"; }
logfile() { echo "${LOG_DIR}/$1.log"; }

valid_name() {
  local n="$1"
  [ -n "${DIR[$n]:-}" ] || die "Άγνωστο portal '$n'. Διαθέσιμα: ${PORTALS[*]}"
}

is_running() {
  local n="$1" pf; pf="$(pidfile "$n")"
  [ -f "$pf" ] || return 1
  local pid; pid="$(cat "$pf" 2>/dev/null)"
  [ -n "$pid" ] && kill -0 "$pid" 2>/dev/null
}

vite_bin() {
  local d="${FRONTENDS_DIR}/${DIR[$1]}"
  if [ -x "${d}/node_modules/.bin/vite" ]; then echo "${d}/node_modules/.bin/vite"; else echo ""; fi
}

ensure_deps() {
  local n="$1" d="${FRONTENDS_DIR}/${DIR[$1]}"
  if [ -z "$(vite_bin "$n")" ]; then
    info "  ${n}: εγκατάσταση dependencies (npm install)…"
    ( cd "$d" && npm install ) || die "npm install απέτυχε για ${n}"
  fi
}

# Χτίζει τα κοινά flags/env για ένα portal.
vite_args() {  # $1=name → echoes args after the binary
  local n="$1" args=(--port "${PORT[$n]}" --strictPort)
  [ "${HOST:-0}" = "1" ] && args+=(--host)
  echo "${args[@]}"
}
export_env() {  # $1=name → exports VITE_* for this portal
  if [ "${REAL:-0}" = "1" ]; then
    export VITE_MOCK_MODE=false
    if [ -n "${REAL_API[$1]:-}" ]; then
      export VITE_API_BASE="${REAL_API[$1]}"
    else
      warn "  ${1}: REAL=1 αλλά ο backend του δεν είναι exposed στο host — μπορεί να μη συνδεθεί."
      unset VITE_API_BASE
    fi
  else
    unset VITE_MOCK_MODE VITE_API_BASE
  fi
}

# ── Actions ─────────────────────────────────────────────────────────────────────
start_bg() {  # $1=name — background, πλήρως detached (δικό του session)
  local n="$1" d="${FRONTENDS_DIR}/${DIR[$1]}"
  if is_running "$n"; then warn "  ${n} τρέχει ήδη (:${PORT[$n]})"; return 0; fi
  ensure_deps "$n"
  export_env "$n"
  local bin pf
  bin="$(vite_bin "$n")"
  pf="$(pidfile "$n")"
  local args=(--port "${PORT[$n]}" --strictPort); [ "${HOST:-0}" = "1" ] && args+=(--host)
  rm -f "$pf"
  # setsid → νέο session (επιβιώνει terminal close / SIGHUP). Το inner bash γράφει το
  # δικό του $$ στο pidfile ΚΑΙ μετά κάνει exec στη vite → pidfile = πραγματικό vite pid
  # = pgid (καθαρό group-kill αργότερα).
  setsid bash -c 'cd "$1" || exit 1; echo $$ >"$2"; shift 2; exec "$@"' _ \
    "$d" "$pf" "$bin" "${args[@]}" >"$(logfile "$n")" 2>&1 </dev/null &
  # Περίμενε λίγο να γραφτεί το pidfile από το detached child.
  local i; for i in 1 2 3 4 5 6 7 8 9 10; do [ -s "$pf" ] && break; sleep 0.1; done
  if is_running "$n"; then
    info "  ▸ ${n}$(printf '%*s' $((10-${#n})) '')→ http://localhost:${PORT[$n]}  (log: .frontend-logs/${n}.log)"
  else
    error "  ✗ ${n} δεν ξεκίνησε — δες $(logfile "$n")"
  fi
}

start_fg() {  # $1=name — foreground (Ctrl-C stops)
  local n="$1" d="${FRONTENDS_DIR}/${DIR[$1]}"
  is_running "$n" && die "${n} τρέχει ήδη στο background (:${PORT[$n]}). Κάνε πρώτα: $0 down ${n}"
  ensure_deps "$n"
  export_env "$n"
  local bin; bin="$(vite_bin "$n")"
  info "▸ ${n} → http://localhost:${PORT[$n]}  ${REAL:+[REAL backend]} (Ctrl-C για stop)"
  # shellcheck disable=SC2046
  ( cd "$d" && exec "$bin" $(vite_args "$n") )
}

stop_one() {  # $1=name
  local n="$1" pf; pf="$(pidfile "$n")"
  if is_running "$n"; then
    local pid; pid="$(cat "$pf")"
    # Η vite είναι session/group leader (setsid) → σκότωσε ΟΛΟ το group (vite + esbuild).
    kill -TERM "-${pid}" 2>/dev/null || kill -TERM "$pid" 2>/dev/null
    info "  ⏹ ${n} σταμάτησε (pid ${pid})"
    for _ in 1 2 3 4 5; do kill -0 "$pid" 2>/dev/null || break; sleep 0.2; done
    kill -KILL "-${pid}" 2>/dev/null || kill -KILL "$pid" 2>/dev/null || true
  else
    warn "  ${n} δεν τρέχει"
  fi
  rm -f "$pf"
}

cmd_up() {
  local target="${1:-}"
  if [ -n "$target" ]; then
    valid_name "$target"
    start_fg "$target"           # ένα portal → foreground
  else
    info "Εκκίνηση όλων των portals (${REAL:+REAL backend }${HOST:+LAN }mock=$([ "${REAL:-0}" = 1 ] && echo off || echo on))…"
    for n in "${PORTALS[@]}"; do start_bg "$n"; done
    echo ""
    info "Όλα ξεκίνησαν. Δες κατάσταση: $0 status  ·  logs: $0 logs <name>  ·  stop: $0 down"
  fi
}

cmd_down() {
  local target="${1:-}"
  if [ -n "$target" ]; then valid_name "$target"; stop_one "$target"
  else info "Stop όλων…"; for n in "${PORTALS[@]}"; do stop_one "$n"; done; fi
}

cmd_status() {
  echo ""
  printf "  %-10s %-6s %-9s %s\n" "PORTAL" "PORT" "STATE" "URL"
  printf "  %-10s %-6s %-9s %s\n" "----------" "----" "-------" "---"
  for n in "${PORTALS[@]}"; do
    if is_running "$n"; then st="running"; col="$G"; else st="stopped"; col="$R"; fi
    printf "  %-10s %-6s ${col}%-9s${N} http://localhost:%s\n" "$n" "${PORT[$n]}" "$st" "${PORT[$n]}"
  done
  echo ""
  echo -e "  wallet-extension: Chrome extension (χωρίς dev server) → chrome://extensions → Load unpacked → ${FRONTENDS_DIR}/wallet-extension"
  echo ""
}

cmd_logs() {
  local n="${1:-}"; [ -n "$n" ] || die "Χρήση: $0 logs <name>"
  valid_name "$n"
  local lf; lf="$(logfile "$n")"
  [ -f "$lf" ] || die "Δεν υπάρχει log για ${n} (τρέχει σε background;)"
  tail -n 40 -f "$lf"
}

cmd_install() {
  local target="${1:-}"
  if [ -n "$target" ]; then valid_name "$target"; ( cd "${FRONTENDS_DIR}/${DIR[$target]}" && npm install )
  else for n in "${PORTALS[@]}"; do info "npm install → ${n}"; ( cd "${FRONTENDS_DIR}/${DIR[$n]}" && npm install ); done; fi
}

cmd_open() {
  cmd_status
  local opener=""
  command -v xdg-open >/dev/null 2>&1 && opener=xdg-open
  [ -n "$opener" ] || { warn "xdg-open δεν βρέθηκε — άνοιξε χειροκίνητα τα URLs παραπάνω."; return 0; }
  for n in "${PORTALS[@]}"; do is_running "$n" && "$opener" "http://localhost:${PORT[$n]}" >/dev/null 2>&1 || true; done
}

usage() {
  sed -n '2,30p' "${BASH_SOURCE[0]}" | sed 's/^# \{0,1\}//'
}

case "${1:-help}" in
  up|start)   shift; cmd_up "${1:-}" ;;
  down|stop)  shift; cmd_down "${1:-}" ;;
  restart)    shift; cmd_down "${1:-}"; cmd_up "${1:-}" ;;
  status|ps)  cmd_status ;;
  logs)       shift; cmd_logs "${1:-}" ;;
  install)    shift; cmd_install "${1:-}" ;;
  open)       cmd_open ;;
  help|-h|--help) usage ;;
  *)          error "Άγνωστη εντολή '$1'"; usage; exit 1 ;;
esac
