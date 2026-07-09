# prod-deploy/ — Multi-machine Production Deployment

Αυτός ο φάκελος περιέχει **ΜΟΝΟ** το multi-machine (production) deployment: κάθε
org τρέχει σε **ξεχωριστό φυσικό machine** για την τελική παρουσίαση (Σεπτέμβριος
2026, εργαστήριο).

> **Single-machine dev/testing δεν ζει εδώ** — τρέχει με `dev-deploy/scripts/network.sh`
> + `dev-deploy/scripts/run-backends.sh` (βλ. πίνακα «dev vs prod» στο τέλος).

```
prod-deploy/
├── topology.conf          ← Single source of truth: org → IP, MSP, role, ports
├── lib/                   ← Shell libraries (sourced, όχι executed απευθείας)
│   ├── utils.sh           ← topology parsers, colour logging, port constants
│   ├── crypto.sh          ← per-org CA enrollment, public bundle export
│   └── chaincode.sh       ← CC package/install/approve/commit (multi-host)
├── org/                   ← Τρέχει ON κάθε org's VM
│   ├── org.sh             ← init | enroll | genesis | up | join | cc-deploy | status | logs | down
│   ├── docker-compose.yml ← Parametric compose (ίδιο παντού — τα πάντα από .env)
│   └── .env.template      ← Reference για όλα τα variables
├── ship/                  ← Τρέχει ΑΠΌ τον orchestrator (Lenovo/OPEKEPE)
│   ├── build-and-ship.sh  ← Build backend image + scp crypto + deploy files σε κάθε VM
│   └── <org>/.env         ← Tailscale-aware env ανά org (παράγεται· δεν commit-άρεται)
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

---

## Ροή deployment — Model Y (per-VM self-enrolled crypto)

**Αρχή:** κάθε org enroll-άρει το **δικό της** crypto στη **δική της** VM· τα private
keys δεν φεύγουν ποτέ. Ανάμεσα στα machines ταξιδεύει **μόνο public** υλικό
(bundles) + το genesis block. Ο orchestrator (OPEKEPE/Lenovo) κάνει μόνο transport
(`ship/build-and-ship.sh`) + assemble genesis.

```bash
# ── Βήμα 0: Κάθε machine — Tailscale (μία φορά) ──────────────────────────────
curl -fsSL https://tailscale.com/install.sh | sh
sudo tailscale up --login-server http://89.168.23.220:8080
# + ssh-copy-id -i ~/.ssh/opekepe_deploy.pub <user>@<tailscale-ip>   (βλ. infra/tailscale/hosts.env)

# ── Βήμα 1: [orchestrator] push κώδικα σε όλες τις VMs ───────────────────────
cd prod-deploy/ship
./build-and-ship.sh push               # prod-deploy/ scripts + build contexts → κάθε VM

# ── Βήμα 2: [κάθε org VM] self-enroll (τα private keys μένουν εδώ) ───────────
cd /opt/opekepe-hlf/prod-deploy/org
./org.sh init <org>                    # .env + secrets + portal TLS (μία φορά)
./org.sh enroll                        # ca.<org> + self crypto → exchange/<MSPID>/ (public)

# ── Βήμα 3: [orchestrator] μάζεψε τα public bundles ─────────────────────────
./build-and-ship.sh collect            # exchange/<MSPID>/ κάθε org → orchestrator

# ── Βήμα 4: [orchestrator] φτιάξε το genesis από τα bundles ──────────────────
cd ../org && ./org.sh genesis          # configtx.yaml + configtxgen → assets/<ch>.block

# ── Βήμα 5: [orchestrator] μοίρασε bundles + genesis σε όλες τις VMs ─────────
cd ../ship && ./build-and-ship.sh distribute

# ── Βήμα 6: [κάθε org VM] σήκωσε stack + κάνε join (τον εαυτό της) ───────────
cd /opt/opekepe-hlf/prod-deploy/org
./org.sh up                            # peer + CouchDB + [orderer] + CCaaS + backend + portal
./org.sh join                          # osnadmin join own orderer + peer channel join own peer

# ── Βήμα 7: chaincode ────────────────────────────────────────────────────────
# [orchestrator] ./org.sh cc-package   → [κάθε endorsing org] ./org.sh cc-deploy
# [orchestrator] ./org.sh cc-commit
```

> **Convenience:** `./build-and-ship.sh remote <org> <org.sh args…>` τρέχει το
> `org.sh` σε μια VM μέσω SSH (π.χ. `remote aade enroll`).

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

## Dev vs Prod — πού ζει το καθένα

| | **Dev** (single machine) | **Prod** (multi-machine) |
|---|---|---|
| Πού | `dev-deploy/` + `backends/` | `prod-deploy/` (αυτός ο φάκελος) |
| Μηχανήματα | 1 (localhost) | 5-6 (ξεχωριστά) |
| Entrypoint | `dev-deploy/scripts/network.sh up` | `prod-deploy/org/org.sh up` ανά VM |
| Compose files | `dev-deploy/compose/<org>.yaml` | `prod-deploy/org/docker-compose.yml` |
| Ports | Org-offset (7051, 8051, …) | Standard (7051 παντού, FQDN διαχωρίζει) |
| Crypto | Κεντρικά στο `dev-deploy/organizations/` | Κάθε org παράγει μόνο του (`org.sh enroll`) |
| VPN | Δεν χρειάζεται | Tailscale (100.64.0.x) |
| Shell libs | `dev-deploy/scripts/lib/` | `prod-deploy/lib/` |
| Χρήση | Development + testing | Τελική παρουσίαση |

> **Σημείωση για τα δύο `lib/`:** είναι εσκεμμένα χωριστά. Το `dev-deploy/scripts/lib/`
> κάνει *κεντρική* crypto/lifecycle σε ένα μηχάνημα· το `prod-deploy/lib/` κάνει *per-org*
> crypto/lifecycle που τρέχει απομονωμένα στη VM κάθε org. Ίδια ονόματα, διαφορετικό
> trust model.

---

## Channel bootstrap (per-VM μοντέλο)

Το `prod-deploy/lib/channel.sh` υλοποιεί το κανάλι στο **per-VM** μοντέλο — κάθε org κάνει
join **τον εαυτό της**:

```bash
# ── Στον orchestrator (OPEKEPE), ΜΙΑ φορά, αφού ΟΛΟΙ έχουν κάνει enroll ──────
./org.sh genesis            # assembleGenesis: render configtx.yaml από τα public
                            # bundles στο exchange/ + configtxgen → assets/<ch>.block
                            # (το block διανέμεται σε κάθε VM μέσω ship/)

# ── Σε ΚΆΘΕ org VM ξεχωριστά ─────────────────────────────────────────────────
./org.sh join               # joinLocal: osnadmin join στον ΔΙΚΟ του orderer (αν έχει)
                            # + peer channel join στον ΔΙΚΟ του peer
```

- `assembleGenesis` διαβάζει **μόνο public** υλικό (`exchange/<MSPID>/msp` + orderer
  sign/TLS certs) — ποτέ private key. Παράγει prod `configtx.yaml` (MSPDir → `exchange/`,
  role-standard ports 7050/7051, SmartBFT ConsenterMapping από `topology.conf`).
- `joinLocal <org>` τρέχει **on** τη VM του org και αγγίζει μόνο τα δικά του containers.

> **Εναλλακτικά (orchestrator-driven):** `dev-deploy/scripts/network.sh createChannelDistributed`
> κάνει genesis + join **όλων** των orgs απομακρυσμένα μέσω Tailscale FQDNs — ένα
> μηχάνημα οδηγεί τα πάντα. Πιο γρήγορο για demo· λιγότερο «κυρίαρχο ανά org».

---

## Infrastructure

### Oracle Cloud VM — δημόσια είσοδος για το farmer-portal
Μία δωρεάν Oracle VM (`VM.Standard.A1.Flex`, Ubuntu 22.04) σερβίρει το farmer-portal
στο public internet και proxάρει `/api/*` → OPEKEPE backend μέσα από το VPN.

1. Security List — άνοιξε: **TCP 22/80/443** και **UDP 51820** (WireGuard, αν χρησιμοποιηθεί).
2. Nginx + Let's Encrypt + portal:
   ```bash
   # στο Oracle VM
   sudo prod-deploy/infra/oracle/setup-nginx-ssl.sh --domain farmers.opekepe.gr
   # από τον orchestrator
   prod-deploy/infra/oracle/deploy-portal.sh <ORACLE_PUBLIC_IP>
   ```

### WireGuard full-mesh (εναλλακτικό του Tailscale, για lab χωρίς internet)
```bash
sudo prod-deploy/infra/wireguard/setup-mesh-peer.sh <org>     # σε κάθε machine
sudo prod-deploy/infra/wireguard/distribute-mesh.sh ...        # ανταλλαγή public keys
sudo prod-deploy/infra/wireguard/setup-oracle-hub.sh           # hub στο Oracle (hub-and-spoke)
```

## Security — ορατότητα ports

| Port | Ορατό πού | Γιατί |
|---|---|---|
| 7051 (peer gRPC) | Μόνο VPN | Peers ↔ peers / endorsement |
| 7050 (orderer) | Μόνο VPN | SmartBFT consensus |
| 7053 (orderer admin) | Μόνο VPN | osnadmin channel join |
| 7054 (CA) | Μόνο localhost/VPN | Enrollment τοπικά ανά org |
| 8090 (backend) | Μόνο VPN | Το Oracle proxάρει μόνο του OPEKEPE |
| 443 (portal) | Public | farmer-portal μόνο |
| 51820/UDP (WireGuard) | Public | VPN tunnel (αν WG αντί Tailscale) |

**Κανένα org δεν έχει access στα private keys των άλλων** — τα `keystore/*_sk` δεν
φεύγουν ποτέ από τη VM του org (βλ. `prod-deploy/lib/crypto.sh::exportPublicBundle`).

## Troubleshooting

```bash
./org.sh status                     # containers αυτού του org
./org.sh logs peer0.<org>           # peer logs
docker exec peer0.<org> peer channel list   # σε ποια κανάλια είναι joined
ping <VM_IP>                        # VPN reachability (Tailscale/WireGuard)
```
