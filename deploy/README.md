# deploy/ — Deployment

Δύο ανεξάρτητα deployment modes:

```
deploy/
├── dev/    ← Single-machine (local development + testing)
└── prod/   ← Multi-machine (παρουσίαση + production)
```

---

## dev/ — Development Deploy (single machine)

Τρέχει ΟΛΑ τα org containers σε ένα μηχάνημα. Για development, testing και demo σε laptop.

**Entrypoint:** `network/scripts/network.sh`

```bash
# Εκκίνηση όλου του δικτύου (6 orgs, channel, 3 chaincodes):
./network/scripts/network.sh up

# Status / logs:
./network/scripts/network.sh status
./network/scripts/network.sh logs peer0.opekepe

# Backends (events + REST API):
./backends/run-backends.sh docker-build   # build image + start
./backends/run-backends.sh docker-logs opekepe
./backends/run-backends.sh docker-stop

# Κατέβασμα:
./network/scripts/network.sh down --clean
```

**Πώς λειτουργεί:**
- Κάθε org = δικό του `docker compose -p <org>` project (`network/compose/<org>.yaml`)
- Shared inter-org network: `fabric-public` (external, δημιουργείται από `network.sh`)
- Ports: org-offset scheme (OPEKEPE=7051, AADE=8051, Regional=9051, ...)
- Backends: ένα container ανά org μέσω `--profile backend` στα per-org compose files

---

## prod/ — Production Deploy (multi-machine, Tailscale VPN)

Κάθε org τρέχει σε **ξεχωριστό φυσικό machine**. Για την τελική παρουσίαση (Σεπτέμβριος 2026, εργαστήριο).

```
deploy/prod/
├── topology.conf          ← Single source of truth: org → IP, MSP, role, ports
├── lib/                   ← Shell libraries (sourced, not executed directly)
│   ├── utils.sh           ← topology parsers, colour logging, port constants
│   ├── crypto.sh          ← per-org CA enrollment, public bundle export
│   └── chaincode.sh       ← CC package/install/approve/commit (multi-host)
├── org/                   ← Τρέχει ON κάθε org's VM
│   ├── org.sh             ← init | enroll | up | join | cc-deploy | status | logs | down
│   ├── docker-compose.yml ← Parametric compose (μία φορά, παντού — τα πάντα από .env)
│   └── .env.template      ← Reference για όλα τα variables
├── ship/                  ← Τρέχει ΑΠΌ τον orchestrator (Lenovo/OPEKEPE)
│   ├── build-and-ship.sh  ← Build backend image + scp crypto + deploy files σε κάθε VM
│   └── <org>/.env         ← Tailscale-aware env ανά org για remote stack
└── infra/                 ← Infrastructure setup (μία φορά ανά περιβάλλον)
    ├── tailscale/
    │   └── hosts.env      ← Headscale IPs (100.64.0.x) + SSH users ανά org
    ├── wireguard/         ← WireGuard full-mesh (εναλλακτικό για lab χωρίς internet)
    │   ├── setup-mesh-peer.sh
    │   ├── distribute-mesh.sh
    │   ├── setup-oracle-hub.sh
    │   ├── setup-org-peer.sh
    │   └── add-peer.sh
    └── oracle/            ← Oracle Cloud VM: Nginx + SSL + farmer-portal
        ├── setup-nginx-ssl.sh
        └── deploy-portal.sh
```

**Ροή deployment (5 machines, Tailscale):**

```bash
# ── Βήμα 1: Κάθε νέο machine — Tailscale ─────────────────────────────────────
curl -fsSL https://tailscale.com/install.sh | sh
sudo tailscale up --login-server http://89.168.23.220:8080
# Πρόσθεσε το deploy key στο ~/.ssh/authorized_keys (βλ. infra/tailscale/hosts.env)

# ── Βήμα 2: Από Lenovo (OPEKEPE/orchestrator) — build + ship ─────────────────
cd deploy/prod/ship
./build-and-ship.sh          # build image + scp crypto + deploy files σε όλα
./build-and-ship.sh aade     # ή μόνο ένα org

# ── Βήμα 3: Σε κάθε remote machine (SSH) — init + up ─────────────────────────
cd /opt/opekepe-hlf/deploy/prod/org
./org.sh init <org>          # παράγει .env + TLS cert (μία φορά)
./org.sh up                  # εκκινεί peer + CouchDB + orderer + CCaaS + backend

# ── Βήμα 4: Από Lenovo — channel + chaincodes (μία φορά) ─────────────────────
./network/scripts/network.sh createChannelDistributed
./network/scripts/network.sh deployCC
```

**Tailscale IPs (Headscale server: 89.168.23.220:8080):**

| Org | IP | Machine | SSH user |
|---|---|---|---|
| OPEKEPE | 100.64.0.3 | Lenovo (Κώστας) | papadooo |
| AADE | 100.64.0.4 | MacBook (Κώστας) | konstantinospapadogiannis |
| Regional | 100.64.0.2 | Laptop (Anastasia) | nasty |
| Ministry | 100.64.0.6 | Laptop (Anastasia) | papadooo |
| Bank | 100.64.0.5 | Laptop (Anastasia) | konstantinospapadogiannis |
| EU Observer | 100.64.0.1 | — | papadooo |

---

## Διαφορά dev vs prod

| | Dev (`network/`) | Prod (`deploy/prod/`) |
|---|---|---|
| Μηχανήματα | 1 (localhost) | 5-6 (ξεχωριστά) |
| Entrypoint | `network.sh up` | `org.sh up` ανά VM |
| Compose files | `network/compose/<org>.yaml` | `deploy/prod/org/docker-compose.yml` |
| Ports | Org-offset (7051, 8051, ...) | Standard (7051 παντού, FQDN διαχωρίζει) |
| Crypto | Κεντρικά στο `network/organizations/` | Κάθε org παράγει μόνο του (`org.sh enroll`) |
| VPN | Δεν χρειάζεται | Tailscale (100.64.0.x) |
| Χρήση | Development + testing | Τελική παρουσίαση |
