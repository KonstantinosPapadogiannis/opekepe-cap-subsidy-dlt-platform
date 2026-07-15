# deploy/ — Unified OPEKEPE-HLF deployment tree (dev + prod, one source)

This tree replaces the old split `dev-deploy/` + `prod-deploy/`. There is **one**
definition of the consortium; **dev** and **prod** are two *modes* of the same
files, not two copies.

## Guiding principles

1. **`topology.conf` is the single source of truth (SSOT).** Every per-org value
   (IP, MSP id, orderer role, consenter id, portal dir, VM size) is declared once
   there. `scripts/gen-env.sh` renders `env/<mode>/<org>.env` from it — nothing is
   hand-maintained twice.
2. **Per-org, per-concern compose files (3 per org).** Each organisation owns
   `compose/<org>/{network,backend,frontend}.yaml`. Explicit, self-contained,
   independently ownable — mirrors "one org = one legal entity = one VM".
3. **Container ports are role-standard in BOTH modes** (peer 7051 · ca 7054 ·
   orderer 7050 · couch 5984 · backend 8090 · portal 443). Only the *publish*
   spec differs and comes from env:
   - **dev**  → published on the host with a unique port per org (all six orgs
     share one machine): `${CA_PUBLISH}:7054` → e.g. `8054:7054`.
   - **prod** → bound to the org's VM IP: `${CA_PUBLISH}:7054` → `10.10.0.20:7054:7054`.
   So dev mirrors prod exactly at the container level.
4. **dev vs prod = overlays + env, never duplicated trees.** The base compose is
   prod-shaped (TLS :443, etc.); `overlays/dev/` adds dev conveniences (HTTP :80
   via `nginx.dev.conf`, host publishing). Data content differs by mode
   (`organizations/` holds all orgs' crypto in dev, only the local org + public
   bundles on a prod VM) but the compose is identical.

## Layout

```
deploy/
├── topology.conf                 # SSOT: the consortium map
├── versions.env                  # pinned versions + channel (mode-agnostic)
├── compose/
│   ├── <org>/network.yaml        # ca, couchdb, peer, [orderer], 3× CCaaS
│   ├── <org>/backend.yaml        # backend  (image opekepe-hlf-backend-<org>)
│   ├── <org>/frontend.yaml       # portal   (+ portal-farmer under opekepe)
│   ├── shared/keycloak.dev.yaml  # dev: ONE instance, all realms (project `keycloak`)
│   ├── shared/keycloak.prod.yaml # prod: ONE per org (name: ${ORG}, profile keycloak)
│   └── nginx.dev.conf            # HTTP nginx template mounted by the dev overlay
├── overlays/
│   ├── dev/<org>.frontend.yaml   # mounts nginx.dev.conf → plain HTTP (no certs)
│   └── prod/<org>.frontend.yaml  # mounts ${TLS_DIR} → TLS :443
├── env/
│   ├── dev/<org>.env             # generated from topology.conf by gen-env.sh
│   └── prod/<org>.env            # rendered on each VM by org.sh init (holds secrets)
├── lib/                          # utils · crypto · channel · chaincode · farmer · observability · keycloak
├── scripts/                      # gen-env · network.sh (dev) · run-stack (backends+frontends) · seed-all
├── org/                          # org.sh — prod per-VM lifecycle driver
├── ship/                         # build-and-ship.sh — prod image + PUBLIC-bundle shipping
├── infra/                        # registry, tailscale, oracle helpers
├── organizations/                # crypto (dev: all orgs; prod VM: local org + public bundles)
├── exchange/                     # PUBLIC bundles + genesis + chaincode package IDs
├── channel-artifacts/ · keycloak/realms/ · mock-data/ · policies/
```

## Mode is one variable

Everything branches on `MODE` (dev|prod), set by the driver. The ONLY thing it
changes is the *endpoint a host-run Fabric CLI dials* (`lib/utils.sh` resolvers):
`localhost:<host-port>` in dev vs `<fqdn>:<role-port>` in prod. The crypto
enrolment, the SmartBFT `configtx`, the CCaaS package IDs and the compose files
are byte-for-byte identical — dev's `fabric-public` net resolves the cross-org
FQDNs that prod resolves via the `/etc/hosts` fragment.

## Drivers & everyday commands

**dev (one host, all orgs)** — `scripts/`:
```
./network.sh up                 # crypto → genesis → all orgs → channel → chaincode
./run-stack.sh                  # ΕΝΙΑΙΟ: build+start backends (+ Keycloak/Mailpit) → μετά frontends (σωστή σειρά)
                                #   επιμέρους: ./run-stack.sh backend <cmd> · ./run-stack.sh frontend <cmd> · stop
./seed-all.sh [N]               # ΕΝΙΑΙΟ seed: policy CAP-2026-v1 + N πολίτες AADE/Taxisnet + external registries (γη·ΛΠΙΣ·τράπεζα·απόθεμα)
./network.sh status | inspect | logs <org> <svc> | channel-info
./network.sh deployCC           # rebuild + redeploy all chaincodes
./network.sh down [--clean]     # stop all (--clean also wipes crypto)
```

**prod (one VM per org)** — `org/org.sh`, orchestrated from `ship/build-and-ship.sh`:
```
build-and-ship.sh push                      # code + build contexts → every VM
[each VM]  org.sh init <org> && org.sh enroll
build-and-ship.sh collect                   # PUBLIC bundles → orchestrator
[orch]     org.sh genesis
build-and-ship.sh distribute                # bundles + genesis → every VM
[each VM]  org.sh up && org.sh join
[orch] org.sh cc-package ; [each] org.sh cc-deploy ; [orch] org.sh cc-commit
```
`build-and-ship.sh` NEVER moves a private key — only PUBLIC bundles travel, and
`collect` aborts if a `*_sk`/`*.key` is ever found in a bundle.

## Status

Fully authored and **statically verified**: all 12 stacks (6 dev + 6 prod) pass
`docker compose config`, all shell scripts pass `bash -n`, `config.go` builds.
Runtime (`network.sh up`) is the operator's step — the legacy `dev-deploy/` +
`prod-deploy/` trees are kept intact until a live run is confirmed. During the
transition `config.go` resolves `deploy/` first, then `dev-deploy/`, so both work.
