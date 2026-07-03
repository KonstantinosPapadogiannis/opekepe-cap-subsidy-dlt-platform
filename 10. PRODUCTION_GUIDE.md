# Plan 10 — Production Infrastructure Guide
## Docker Scenario B: Ξεχωριστό machine ανά οργανισμό

---

## Αρχιτεκτονική

```
INTERNET
    │ HTTPS :443
    ▼
Oracle Cloud Free Tier VM  (public IP, ARM 4vCPU 24GB — δωρεάν)
    ├── Nginx + Let's Encrypt → farmers.opekepe.gr
    ├── Serve farmer-portal/dist/ (static React)
    ├── Proxy /api/* → 10.99.1.1:8090 (OPEKEPE backend μέσω WireGuard)
    └── WireGuard HUB  10.99.0.1  ← όλοι συνδέονται εδώ
              │
              │ WireGuard VPN (hub-and-spoke)
              │ Κάθε machine συνδέεται OUT → Oracle (δεν χρειάζεται public IP)
              │
    ┌─────────┼─────────────────────────────────────────────┐
    ▼         ▼         ▼           ▼          ▼            ▼
OPEKEPE    AADE     Regional    Ministry     Bank       EU Observer
10.99.1.1  10.99.1.2  10.99.1.3  10.99.1.4  10.99.1.5   10.99.1.6
    │
    └── Docker containers (ανά machine):
        ├── ca.<org>          (Fabric CA 1.5.12)
        ├── couchdb.<org>     (CouchDB 3.3)
        ├── peer0.<org>       (Fabric peer 3.0.0)
        ├── orderer0.<org>    (μόνο OPEKEPE/AADE/Regional/Ministry)
        └── backend.<org>     (Go binary — ΜΟΝΟ δικά του certs)
```

**Βασική αρχή:** Κάθε org machine τρέχει **μόνο** τα δικά του Docker containers.
Το Docker image του AADE περιέχει ΜΟΝΟ `AAADEMSP` certs — τίποτα από OPEKEPE, Regional κλπ.

---

## Τι έχεις ήδη (δεν ξαναφτιάχνεις)

| Αρχείο/Dir | Κατάσταση |
|------------|-----------|
| `network/organizations/` — crypto certs όλων | ✅ Υπάρχει |
| `network/channel-artifacts/subsidychannel.block` | ✅ Υπάρχει |
| `backends/` — Go source + compiled binaries | ✅ Υπάρχει |
| `fabric-samples/bin/` — peer, orderer, osnadmin | ✅ Υπάρχει |
| `deploy/docker/` — νέα per-org αρχεία | ✅ Δημιουργήθηκαν |

### Νέα αρχεία (deploy/docker/)

```
deploy/docker/
├── build-and-ship.sh              ← build images + scp σε κάθε machine
├── wireguard/
│   ├── setup-oracle-hub.sh        ← WireGuard hub στο Oracle VM
│   ├── setup-org-peer.sh          ← WireGuard peer σε κάθε org machine
│   └── add-peer.sh                ← Προσθήκη peer στο Oracle hub
├── opekepe/
│   ├── Dockerfile.backend         ← Image με ΜΟΝΟ OpekepeMSP + opekepe binary
│   ├── docker-compose.yml         ← CA + CouchDB + Peer + Orderer + Backend
│   └── .env                       ← WireGuard IPs
├── aade/       (ίδια δομή)
├── regional/   (ίδια δομή)
├── ministry/   (ίδια δομή)
├── bank/       (ίδια δομή — χωρίς orderer)
└── euobserver/ (ίδια δομή — χωρίς orderer, χωρίς backend)
```

---

## Πριν ξεκινήσεις — τι χρειάζεσαι

- **6 machines** (laptops, PCs, Raspberry Pi, VMs — οτιδήποτε τρέχει Linux)
- **Docker** εγκατεστημένο σε κάθε machine
- **Oracle Cloud Free Tier** account (δωρεάν, χρειάζεται κάρτα για επαλήθευση)
- **SSH key** για deployment: `~/.ssh/opekepe_deploy`

---

## ΦΑΣΗ Α — Oracle Cloud VM

### Α1. Δημιουργία Oracle VM

1. [cloud.oracle.com](https://cloud.oracle.com) → Create Account (δωρεάν)
2. **Create Instance**:
   - Shape: `VM.Standard.A1.Flex` (Ampere ARM)
   - OCPUs: 4, RAM: 24 GB
   - OS: Ubuntu 22.04
   - Κατέβασε το SSH private key
3. **Security List** → άνοιξε:
   - TCP 22 (SSH)
   - TCP 80 (HTTP)
   - TCP 443 (HTTPS)
   - **UDP 51820** (WireGuard — κρίσιμο)
4. Σημείωσε την **Public IP** του VM

### Α2. WireGuard Hub στο Oracle VM

```bash
ssh -i <your-key.pem> ubuntu@<ORACLE_PUBLIC_IP>

# Ανέβασε το script (από τον laptop σου):
scp -i <key.pem> deploy/docker/wireguard/setup-oracle-hub.sh ubuntu@<ORACLE_IP>:~/

# Εκτέλεσε:
sudo ./setup-oracle-hub.sh
```

**Αντίγραψε το Oracle Hub Public Key** που εμφανίζεται — θα το χρειαστεί κάθε org.

---

## ΦΑΣΗ Β — Κάθε Org Machine

**Επανάλαβε για κάθε ένα από τα 6 machines.**

### Β1. Εγκατάσταση Docker (αν λείπει)

```bash
curl -fsSL https://get.docker.com | sudo bash
sudo usermod -aG docker $USER
# logout + login για να εφαρμοστεί
```

### Β2. WireGuard Peer

```bash
# Ανέβασε το script:
scp deploy/docker/wireguard/setup-org-peer.sh user@<ORG_MACHINE_IP>:~/

# Στο org machine:
sudo ./setup-org-peer.sh <ORG_NAME> <ORACLE_HUB_PUBLIC_KEY> <ORACLE_PUBLIC_IP>

# Παράδειγμα για AADE:
sudo ./setup-org-peer.sh aade "abc123...publickey..." "140.xxx.xxx.xxx"
```

**Αντίγραψε το Org Public Key** που εμφανίζεται.

**Πίσω στο Oracle VM:**
```bash
sudo ./add-peer.sh aade <AADE_PUBLIC_KEY>
```

**Επαλήθευση:**
```bash
ping 10.99.0.1    # Oracle hub
ping 10.99.1.1    # OPEKEPE (αν έχει συνδεθεί ήδη)
```

### Β3. Αποστολή αρχείων + Docker image

**Από το OPEKEPE machine** (αυτό που έχει όλα τα crypto):

```bash
cd ~/Desktop/OPEKEPE-HLF

# SSH key για deployment:
ssh-keygen -t ed25519 -f ~/.ssh/opekepe_deploy -N ""
# Αντίγραψε το public key σε κάθε org machine:
ssh-copy-id -i ~/.ssh/opekepe_deploy.pub ubuntu@10.99.1.2  # AADE
ssh-copy-id -i ~/.ssh/opekepe_deploy.pub ubuntu@10.99.1.3  # Regional
# ... κλπ

# Build + Ship όλα:
./deploy/docker/build-and-ship.sh

# Ή μόνο ένα org:
./deploy/docker/build-and-ship.sh aade
```

**Τι κάνει το script:**
1. `docker build` για κάθε org — **μόνο τα δικά του certs μπαίνουν στο image**
2. `docker save | gzip` → `/tmp/<org>-backend.tar.gz`
3. `scp` deploy files στο org machine (μέσω WireGuard)
4. `scp` **ΜΟΝΟ** τα crypto materials του αντίστοιχου org
5. `docker load` στο remote machine

### Β4. Εκκίνηση services στο org machine

**Στο κάθε org machine:**
```bash
cd /opt/opekepe-hlf/deploy/docker/<org>
docker compose up -d

# Παρακολούθηση:
docker compose logs -f
docker compose ps
```

**Σειρά εκκίνησης** (σημαντική):
1. OPEKEPE (orderer leader, gossip bootstrap)
2. AADE
3. Regional
4. Ministry
5. Bank
6. EU Observer

**Health check:**
```bash
# Από οποιοδήποτε machine μέσω WireGuard:
curl http://10.99.1.1:8090/health   # OPEKEPE backend
curl http://10.99.1.2:8091/health   # AADE (αν exposed)
```

---

## ΦΑΣΗ Γ — Fabric Channel Init (μία φορά)

**Στο OPEKEPE machine**, αφού όλοι οι peers είναι healthy:

```bash
# Χρησιμοποίησε το υπάρχον script:
cd ~/Desktop/OPEKEPE-HLF
export PATH="$PWD/fabric-samples/bin:$PATH"
export FABRIC_CFG_PATH="$PWD/network"

# Channel join + chaincode deploy:
./network/scripts/network.sh deployCC
```

Ή χειροκίνητα μέσω Docker exec:
```bash
docker exec peer0.opekepe peer channel list
```

---

## ΦΑΣΗ Δ — Oracle VM: Nginx + SSL + farmer-portal

```bash
# Στο Oracle VM:
scp deploy/docker/../oracle-vm/setup-nginx-ssl.sh ubuntu@<ORACLE_IP>:~/
sudo ./setup-nginx-ssl.sh --domain farmers.opekepe.gr

# Build + deploy farmer-portal (από OPEKEPE machine):
./deploy/oracle-vm/deploy-portal.sh <ORACLE_PUBLIC_IP>
```

Ο Nginx στο Oracle VM proxάρει `/api/*` → `10.99.1.1:8090` (OPEKEPE backend μέσω WireGuard).

---

## Σύνοψη εντολών από μηδέν

```bash
# ── ΦΑΣΗ Α: Oracle VM ────────────────────────────────────────────────────────
# [Oracle VM]
sudo ./setup-oracle-hub.sh
# → Αντίγραψε HUB_PUBLIC_KEY

# ── ΦΑΣΗ Β: Κάθε org machine (×6) ────────────────────────────────────────────
# [Κάθε org machine]
sudo apt-get install -y docker.io
sudo ./setup-org-peer.sh <org> <HUB_PUBLIC_KEY> <ORACLE_IP>
# → Αντίγραψε ORG_PUBLIC_KEY

# [Oracle VM — για κάθε org]
sudo ./add-peer.sh <org> <ORG_PUBLIC_KEY>

# ── ΦΑΣΗ Β3: Αποστολή αρχείων (OPEKEPE machine) ─────────────────────────────
cd ~/Desktop/OPEKEPE-HLF
./deploy/docker/build-and-ship.sh          # build + scp σε όλα

# ── ΦΑΣΗ Β4: Εκκίνηση (κάθε org machine, με σειρά) ──────────────────────────
# [OPEKEPE machine]   cd /opt/opekepe-hlf/deploy/docker/opekepe && docker compose up -d
# [AADE machine]      cd /opt/opekepe-hlf/deploy/docker/aade     && docker compose up -d
# [Regional machine]  cd /opt/opekepe-hlf/deploy/docker/regional && docker compose up -d
# [Ministry machine]  cd /opt/opekepe-hlf/deploy/docker/ministry && docker compose up -d
# [Bank machine]      cd /opt/opekepe-hlf/deploy/docker/bank     && docker compose up -d
# [EU Observer]       cd /opt/opekepe-hlf/deploy/docker/euobserver && docker compose up -d

# ── ΦΑΣΗ Γ: Fabric init (OPEKEPE machine, μία φορά) ──────────────────────────
./network/scripts/network.sh deployCC

# ── ΦΑΣΗ Δ: Oracle Nginx + farmer-portal ─────────────────────────────────────
# [Oracle VM]  sudo ./setup-nginx-ssl.sh --domain farmers.opekepe.gr
./deploy/oracle-vm/deploy-portal.sh <ORACLE_IP>
```

---

## Τι βλέπει κάθε org

| Machine | Docker images | Certs | Ports exposed (WG) |
|---------|--------------|-------|-------------------|
| OPEKEPE | `opekepe-backend:latest` | OpekepeMSP ΜΟΝΟ | 7051, 7050, 8090 |
| AADE | `aade-backend:latest` | AAADEMSP ΜΟΝΟ | 7051, 7050 |
| Regional | `regional-backend:latest` | RegionalMSP ΜΟΝΟ | 7051, 7050 |
| Ministry | `ministry-backend:latest` | MinistryMSP ΜΟΝΟ | 7051, 7050 |
| Bank | `bank-backend:latest` | BankMSP ΜΟΝΟ | 7051 |
| EU Observer | (χωρίς backend) | EUObserverMSP ΜΟΝΟ | 7051 |

**Κανένα org δεν έχει access στα private keys των άλλων.**
Το Fabric gRPC (7051) είναι ορατό μόνο μέσω WireGuard VPN — **ποτέ public**.

---

## Security

| Port | Πού είναι ορατό | Γιατί |
|------|-----------------|-------|
| 7051 (Fabric gRPC) | Μόνο WireGuard (10.99.x.x) | Peers επικοινωνούν μεταξύ τους |
| 7050 (Orderer) | Μόνο WireGuard | SmartBFT consensus |
| 7054 (CA) | Μόνο localhost | Enrollment γίνεται μόνο τοπικά |
| 8090-8094 (Backend) | Μόνο WireGuard | Oracle VM proxάρει μόνο 8090 |
| 443 (HTTPS) | Public internet | farmer-portal μόνο |
| 51820/UDP (WireGuard) | Public internet | VPN tunnel |

---

## Troubleshooting

```bash
# Peers δεν επικοινωνούν:
ping 10.99.1.1         # Test WireGuard
wg show wg0            # WG status
docker logs peer0.aade # Peer logs

# Backend δεν συνδέεται στον peer:
docker logs backend.opekepe
# Ελέγξε: OPEKEPE_PEER_ENDPOINT=peer0.opekepe:7051 (στο .env)

# Docker image δεν έχει τα σωστά certs:
docker run --rm opekepe-backend:latest ls /app/network/organizations/
# Πρέπει να δείχνει ΜΟΝΟ opekepeMSP/

# Oracle proxy δεν φτάνει backend:
# [Oracle VM] curl http://10.99.1.1:8090/health
# Αν αποτύχει: ελέγξε WireGuard tunnel + backend port binding

# Logs:
docker compose logs -f backend.opekepe
docker compose logs -f peer0.opekepe
```

---

## Μετά το Plan 10 — Επόμενα βήματα

Αφού η υποδομή είναι σε production:

1. **Plan 8 — E2E Integration Tests**: farmer υποβάλλει ΕΑΕ → αυτόματη αλυσίδα → πληρωμή
2. **Real Backend σύνδεση**: `VITE_MOCK_MODE=false` στα portals
3. **Plan 9 — Demo Prep**: seed data, ARCHITECTURE.md, demo script

> Σημείωση: Για γρήγορο testing/development χρησιμοποίησε το υπάρχον
> `network/docker-compose.yaml` (single machine). Το Plan 10 είναι για
> production παρουσίαση με ξεχωριστά machines.
