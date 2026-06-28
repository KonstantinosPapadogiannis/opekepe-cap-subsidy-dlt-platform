#!/usr/bin/env bash
# Shared color + logging helpers — sourced by all deploy scripts

RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
CYAN='\033[0;36m'
BOLD='\033[1m'
NC='\033[0m'

info()    { echo -e "${BLUE}[INFO]${NC}  $*"; }
success() { echo -e "${GREEN}[OK]${NC}    $*"; }
warn()    { echo -e "${YELLOW}[WARN]${NC}  $*"; }
error()   { echo -e "${RED}[ERROR]${NC} $*" >&2; }
step()    { echo -e "\n${BOLD}${CYAN}>>> $*${NC}"; }
die()     { error "$*"; exit 1; }

require_root() {
    [[ $EUID -eq 0 ]] || die "Αυτό το script χρειάζεται root (sudo $0)"
}

require_cmd() {
    command -v "$1" &>/dev/null || die "Λείπει το εργαλείο: $1"
}

check_lxc_running() {
    local container="$1"
    lxc-ls --running | grep -q "^${container}$"
}

wait_for_container() {
    local container="$1"
    local max=30
    local i=0
    while ! lxc-attach -n "$container" -- true &>/dev/null 2>&1; do
        i=$((i+1))
        [[ $i -ge $max ]] && die "Timeout: container $container δεν ξεκίνησε"
        sleep 2
    done
    success "Container $container ready"
}
