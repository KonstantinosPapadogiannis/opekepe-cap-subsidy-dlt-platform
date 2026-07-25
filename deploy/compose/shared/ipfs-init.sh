#!/bin/sh
# ═══════════════════════════════════════════════════════════════════════════════
# Kubo private-swarm hardening (DEV). The official ipfs/kubo image sources every
# /container-init.d/* script ONCE, after `ipfs init` and BEFORE the daemon starts.
# Two jobs here:
#   1) drop every PUBLIC bootstrap peer. With LIBP2P_FORCE_PNET=1 + the shared
#      swarm.key this node already refuses to dial anything outside the private
#      swarm, but removing the public bootstrap list is belt-and-braces.
#   2) bind the HTTP API to 0.0.0.0:5001 so this org's backend container can reach
#      it over the docker network (the port is NOT published to the host).
#
# Peering to the sibling node (opekepe <-> ministry) is triggered ON DEMAND by the
# backend (swarm connect + replica pin during an upload), so no PeerID is hardcoded.
# ═══════════════════════════════════════════════════════════════════════════════
set -e
ipfs bootstrap rm --all || true
ipfs config Addresses.API /ip4/0.0.0.0/tcp/5001
# The `server` profile filters PRIVATE IP ranges from the swarm — but our two nodes
# peer over a DOCKER network (172.16/12, itself private), so those filters would stop
# them ever dialling each other. Clear them: inside a swarm.key-gated private net the
# private-range block is both unnecessary and harmful.
ipfs config --json Swarm.AddrFilters '[]'
# Private 2-node swarm: no public delegated routing. Pin explicitly to DHT (peers are
# reached by direct swarm-connect); this also silences the "auto + pnet" startup error.
ipfs config Routing.Type dht
echo "[ipfs-init] private-swarm hardened: public bootstrap cleared, addr-filters off, API on 0.0.0.0:5001"
