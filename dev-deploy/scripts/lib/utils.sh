#!/bin/bash
# lib/utils.sh — Logging helpers and prerequisite checks.
# Sourced by network.sh; do not execute directly.

C_RED='\033[0;31m'
C_GREEN='\033[0;32m'
C_YELLOW='\033[1;33m'
C_BLUE='\033[0;34m'
C_BOLD='\033[1m'
C_NC='\033[0m'

info()    { echo -e "${C_GREEN}[INFO]${C_NC}  $*"; }
warn()    { echo -e "${C_YELLOW}[WARN]${C_NC}  $*"; }
error()   { echo -e "${C_RED}[ERROR]${C_NC} $*" >&2; }
section() { echo -e "\n${C_BOLD}${C_BLUE}══ $* ══${C_NC}"; }

checkBinaries() {
  local missing=0
  for bin in peer osnadmin configtxgen fabric-ca-client; do
    if ! command -v "${bin}" &>/dev/null; then
      warn "'${bin}' not found in PATH"
      missing=$((missing + 1))
    fi
  done
  if [ "${missing}" -gt 0 ]; then
    error "Missing Fabric binaries. Install with:"
    error "  curl -sSL https://bit.ly/2ysbOFE | bash -s -- 3.0.0 1.5.12"
    exit 1
  fi
}
