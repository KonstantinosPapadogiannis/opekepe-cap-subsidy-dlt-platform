# Plan 10 — Αναλυτικός Οδηγός Production Setup
## Ξεκινάς από μηδέν — διάβασε όλο πριν εκτελέσεις οτιδήποτε

---

## Τι έχεις ήδη (δεν χρειάζεται να το ξανακάνεις)

| Τι | Κατάσταση |
|----|-----------|
| `network/organizations/` — crypto certs για όλες τις orgs | ✅ Υπάρχει |
| `network/channel-artifacts/subsidychannel.block` | ✅ Υπάρχει |
| `backends/bin/` — compiled Go backends | ✅ Υπάρχουν |
| `fabric-samples/bin/` — peer, orderer, osnadmin κλπ | ✅ Υπάρχουν |
| `deploy/` — τα scripts που μόλις δημιουργήσαμε | ✅ Υπάρχει |

---

## Χάρτης του τι θα στήσεις

Πριν αρχίσεις, κατανόησε τη δομή:

```
INTERNET
   ↓ HTTPS
Oracle Cloud VM (θα το δημιουργήσεις)
   │ farmers.opekepe.gr — farmer portal
   │ /api/* → WireGuard tunnel
   ↓
Laptop σου (10.99.0.2)
   └── 6 LXC containers (θα τα δημιουργήσεις)
       ├── lxc-opekepe  10.0.1.1  ← OPEKEPE peer + orderer + backend
       ├── lxc-aade     10.0.2.1
       ├── lxc-regional 10.0.3.1
       ├── lxc-ministry 10.0.4.1
       ├── lxc-bank     10.0.5.1
       └── lxc-euobserver 10.0.6.1
```

**Γιατί LXC και όχι Docker;**  
Κάθε οργανισμός παίζει ξεχωριστό υπολογιστή — δικό του network interface, IP, hostname. Μέσα σε κάθε LXC τρέχει Docker για τα Fabric components. Αυτό αντιπροσωπεύει ρεαλιστικά ότι στην πραγματικότητα κάθε οργανισμός θα έχει δικό server.

---

## ΦΑΣΗ Α — Laptop: LXC Setup

### Βήμα Α1 — Εγκατάσταση LXC

**Γιατί:** LXC/LXD δεν είναι εγκατεστημένα. Χρειάζεσαι και το lxcbr0 bridge (10.0.0.0/8) που θα συνδέει όλα τα containers.

```bash
cd ~/Desktop/OPEKEPE-HLF
sudo ./deploy/lxc-setup/01-install-lxc.sh
```

**Τι κάνει:**
- Εγκαθιστά `lxc`, `bridge-utils`, `dnsmasq`, `iptables`
- Δημιουργεί το bridge `lxcbr0` (10.0.0.1/8)
- Ενεργοποιεί IP forwarding
- Ρυθμίζει AppArmor για nested Docker (LXC → Docker μέσα)

**⚠️ Σημαντικό:** Αν το script πει "χρειάζεται REBOOT για cgroup v2", κάνε reboot και τρέξε το ξανά:
```bash
sudo reboot
# Μετά:
sudo ~/Desktop/OPEKEPE-HLF/deploy/lxc-setup/01-install-lxc.sh
```

**Επαλήθευση:**
```bash
ip link show lxcbr0   # Πρέπει να υπάρχει
```

---

### Βήμα Α2 — Δημιουργία 6 containers

**Γιατί:** Θέλουμε 6 απομονωμένα περιβάλλοντα, ένα ανά οργανισμό, με ξεχωριστά IPs.

```bash
sudo ./deploy/lxc-setup/02-create-containers.sh
```

**Τι κάνει:**
- Κατεβάζει Ubuntu 22.04 image (μία φορά, ~200 MB)
- Δημιουργεί 6 containers: `lxc-opekepe`, `lxc-aade`, κλπ.
- Δίνει static IP σε καθένα (10.0.1.1 … 10.0.6.1)
- Κάνει mount το `network/organizations/` ως read-only μέσα σε κάθε container
- Ενημερώνει το `/etc/hosts` του laptop για εύκολη αναφορά

**⏱️ Διάρκεια:** 5-10 λεπτά (download + extract × 6)

**Επαλήθευση:**
```bash
sudo lxc-ls -f
# Πρέπει να δείχνει 6 containers σε κατάσταση RUNNING
```

---

### Βήμα Α3 — Εγκατάσταση Docker/Go/Node μέσα στα containers

**Γιατί:** Κάθε container χρειάζεται Docker (για peer/CouchDB/CA/orderer), Go (για backends), και το OPEKEPE container επιπλέον Node 22 (για να κάνουμε build τα portals).

```bash
sudo ./deploy/lxc-setup/03-install-deps.sh
```

**Τι κάνει ανά container:**
- Εγκαθιστά base tools (curl, git, jq, nginx, wireguard-tools)
- Εγκαθιστά Docker CE (nested — μέσα σε LXC)
- Εγκαθιστά Go 1.21.13
- Αντιγράφει Fabric binaries (peer, orderer, osnadmin κλπ.) από `fabric-samples/bin/`
- Ρυθμίζει logrotate για `/var/log/opekepe/`
- **Μόνο στο lxc-opekepe:** εγκαθιστά Node 22

**⏱️ Διάρκεια:** 15-20 λεπτά (packages × 6 containers)

**Επαλήθευση:**
```bash
sudo lxc-attach -n lxc-opekepe -- docker --version
sudo lxc-attach -n lxc-opekepe -- /usr/local/go/bin/go version
```

---

## ΦΑΣΗ Β — Crypto Materials στα Containers

### Βήμα Β1 — Μοίρασμα crypto certs

**Γιατί:** Τα crypto materials (MSP certs, TLS keys) δημιουργήθηκαν παλαιότερα και βρίσκονται στο host. Κάθε container πρέπει να πάρει ΜΟΝΟ τα δικά του — ο AADE container δεν πρέπει να έχει τα keys του OPEKEPE.

**Επίσης:** Αντιγράφονται τα compiled backend binaries (`backends/bin/`) στο αντίστοιχο container.

```bash
sudo ./deploy/lib/distribute-crypto.sh
```

**Τι κάνει:**
- Ανά container: `tar | lxc-attach` pipe για αντιγραφή του αντίστοιχου MSP folder
- Αντιγράφει το `channel-artifacts/` (block αρχεία) σε όλα
- Αντιγράφει τον chaincode στο `lxc-opekepe` (μόνο αυτό κάνει deploy)
- Αντιγράφει τα backend binaries σε κάθε container

**Επαλήθευση:**
```bash
sudo lxc-attach -n lxc-opekepe -- ls /opt/opekepe-hlf/organizations/OpekepeMSP/
# Πρέπει να βλέπεις: msp/, peers/, orderers/, users/
```

---

## ΦΑΣΗ Γ — WireGuard VPN

### Βήμα Γ1 — Δημιουργία Oracle Cloud VM

**Γιατί:** Χρειάζεσαι ένα public VM για να σερβίρεις το farmer-portal και να proxάρεις τα API calls. Oracle Cloud Free Tier δίνει 4 ARM cores + 24GB RAM δωρεάν για πάντα.

**Οδηγίες:**
1. Πήγαινε στο [cloud.oracle.com](https://cloud.oracle.com) και φτιάξε λογαριασμό (χρειάζεται κάρτα αλλά ΔΕΝ χρεώνεται)
2. Create Instance → **Ampere ARM** (free tier)
3. OS: **Ubuntu 22.04**
4. Shape: **VM.Standard.A1.Flex** — 4 OCPUs, 24 GB RAM
5. Κατέβασε το private key για SSH
6. Σημείωσε την **Public IP** του VM

**Security List (firewall):**
- Ports που πρέπει να ανοίξεις: **TCP 22** (SSH), **TCP 80** (HTTP), **TCP 443** (HTTPS), **UDP 51820** (WireGuard)
- Τα βρίσκεις: Oracle Console → Networking → Virtual Cloud Networks → Security Lists

---

### Βήμα Γ2 — WireGuard στο laptop

**Γιατί:** Το laptop δεν έχει public IP (είναι πίσω από NAT στο σπίτι). Το WireGuard επιτρέπει στο laptop να ανοίγει σύνδεση **προς** το Oracle VM (outbound), οπότε δεν χρειάζεσαι port forwarding ή static IP σπίτι.

```bash
sudo ./deploy/wireguard/setup-laptop.sh
```

**Τι κάνει:**
- Εγκαθιστά WireGuard αν λείπει
- Δημιουργεί key pair για το laptop
- Γράφει `/etc/wireguard/wg0.conf` (IP: 10.99.0.2)
- Ρυθμίζει iptables NAT: packets από Oracle → laptop → lxcbr0 (για να φτάνουν τα containers)
- Εκκινεί το `wg0` interface

**Μετά:**
```bash
cat ~/Desktop/OPEKEPE-HLF/deploy/wireguard/keys/laptop-public.key
# Αντίγραψε αυτό το string — θα το χρειαστείς στο επόμενο βήμα
```

---

### Βήμα Γ3 — WireGuard στο Oracle VM

**Γιατί:** Το Oracle VM πρέπει να ξέρει πώς να μιλά με το laptop μέσω WireGuard tunnel.

**SSH στο Oracle VM:**
```bash
ssh -i <your-key.pem> ubuntu@<ORACLE_PUBLIC_IP>
```

**Μέσα στο Oracle VM:**
```bash
# Κατέβασε το script (ή κάνε scp από laptop)
scp -i <key.pem> ~/Desktop/OPEKEPE-HLF/deploy/wireguard/setup-oracle.sh ubuntu@<ORACLE_IP>:~/

# Εκτέλεσε:
sudo ./setup-oracle.sh <LAPTOP_PUBLIC_KEY>
# (το LAPTOP_PUBLIC_KEY το πήρες στο Βήμα Γ2)
```

**Μετά το script, αντίγραψε το Oracle public key** που εμφανίζεται στην οθόνη, και **πίσω στο laptop:**
```bash
echo '<ORACLE_PUBLIC_KEY>' > ~/Desktop/OPEKEPE-HLF/deploy/wireguard/keys/oracle-public.key

# Ανανέωσε το WireGuard config του laptop:
sudo wg-quick down wg0 && sudo wg-quick up wg0
```

---

### Βήμα Γ4 — Test connectivity

```bash
sudo ./deploy/wireguard/test-connectivity.sh
```

**Τι περιμένεις:**
- `wg0 interface: OK`
- `Ping Oracle WG IP (10.99.0.1): OK`
- `Ping lxc-opekepe (10.0.1.1): OK`
- `Ping lxc-aade (10.0.2.1): OK`
- ... κλπ.

**Αν αποτύχει το ping στα containers:** Έλεγξε ότι το IP forwarding είναι ενεργό:
```bash
cat /proc/sys/net/ipv4/ip_forward  # Πρέπει να είναι 1
sudo sysctl -w net.ipv4.ip_forward=1
```

---

## ΦΑΣΗ Δ — Εκκίνηση Fabric Network

### Βήμα Δ1 — Start all containers

**Γιατί:** Αυτό εκκινεί μέσα σε κάθε LXC container: CA, CouchDB, Peer, Orderer (όπου αρμόζει), Nginx, και Go backend.

```bash
# Laptop 26GB:
sudo ./deploy/start-all.sh

# Συνεργάτης 15GB:
sudo ./deploy/start-all.sh --lite
```

**Τι κάνει (ανά container, παράλληλα):**
1. Εκκινεί LXC container αν δεν τρέχει
2. Μέσα: `docker compose up` για CA → CouchDB → Peer → Orderer
3. Περιμένει κάθε service να είναι healthy (healthcheck)
4. Εκκινεί Nginx (intranet portal)
5. Εκκινεί Go backend ως systemd service
6. Περιμένει ειδικά το OPEKEPE backend (http://10.0.1.1:8090/health)

**⏱️ Διάρκεια:** 3-5 λεπτά (docker image pull + boot)

**Επαλήθευση:**
```bash
sudo ./deploy/start-all.sh --status
# Δείχνει: LXC state + backend health ανά container

# Ή manually:
curl http://10.0.1.1:8090/health   # OPEKEPE backend
curl http://10.0.2.1:8091/health   # AADE backend
```

---

### Βήμα Δ2 — Fabric init (ΜΙΑ ΦΟΡΑ μόνο)

**Γιατί:** Τα containers τρέχουν αλλά δεν έχουν κάνει join το channel και δεν έχουν εγκατεστημένα τα chaincodes. Αυτό γίνεται μία φορά στη ζωή του network (ή αν κάνεις πλήρες reset).

```bash
sudo lxc-attach -n lxc-opekepe -- \
    bash /opt/opekepe-hlf/deploy/opekepe/fabric-init.sh
```

**Τι κάνει:**
1. Όλοι οι peers κάνουν join στο `subsidychannel`
2. Οι 4 orderers (OPEKEPE, AADE, Regional, Ministry) κάνουν join
3. Deploy των 3 chaincodes: `policy-chaincode` → `entitlement-chaincode` → `subsidy-chaincode`
4. Seed: εισάγει την CAP 2026 policy

**⏱️ Διάρκεια:** 5-10 λεπτά (chaincode packaging + approval × 6 orgs × 3 chaincodes)

**Επαλήθευση:**
```bash
sudo lxc-attach -n lxc-opekepe -- bash -c "
    export PATH=/opt/opekepe-hlf/bin:\$PATH
    export CORE_PEER_LOCALMSPID=OpekepeMSP
    export CORE_PEER_TLS_ENABLED=true
    export CORE_PEER_ADDRESS=10.0.1.1:7051
    peer channel list
"
# Πρέπει να δείχνει: subsidychannel
```

---

## ΦΑΣΗ Ε — Oracle VM: Nginx + SSL + farmer-portal

### Βήμα Ε1 — Nginx + SSL στο Oracle VM

**Γιατί:** Το Oracle VM πρέπει να σερβίρει το farmer-portal με HTTPS και να proxάρει τα `/api/*` calls μέσω WireGuard στο laptop.

**SSH στο Oracle VM:**
```bash
ssh -i <key.pem> ubuntu@<ORACLE_PUBLIC_IP>
```

**Αν έχεις domain (π.χ. farmers.opekepe.gr):**
```bash
# Σιγουρέψου ότι το DNS δείχνει στο Oracle IP πρώτα
# Μετά:
sudo ./setup-nginx-ssl.sh --domain farmers.opekepe.gr
```

**Αν ΔΕΝ έχεις domain (demo με self-signed cert):**
```bash
sudo ./setup-nginx-ssl.sh --no-ssl
```

**Τι κάνει:**
- Εγκαθιστά Nginx + Certbot
- Ρυθμίζει Nginx: serve static files από `/opt/opekepe/farmer-portal/` + proxy `/api/*` → `10.99.0.2:8090` (laptop μέσω WireGuard)
- Security headers (HSTS, CSP, X-Frame-Options)
- Rate limiting (10 req/s για /api/, 30 req/s γενικά)
- Let's Encrypt SSL + auto-renewal

---

### Βήμα Ε2 — Deploy farmer-portal στο Oracle VM

**Γιατί:** Το Oracle VM χρειάζεται τα compiled React files (dist/) του farmer-portal. Αυτό γίνεται κάθε φορά που αλλάζεις κώδικα στο farmer-portal.

**Στο laptop:**
```bash
# Συμπλήρωσε πρώτα το ORACLE_PUBLIC_IP στο config:
nano ~/Desktop/OPEKEPE-HLF/deploy/lib/config.sh
# Βρες: ORACLE_PUBLIC_IP="" και βάλε την IP σου

# Deploy:
./deploy/oracle-vm/deploy-portal.sh <ORACLE_PUBLIC_IP>
```

**Τι κάνει:**
1. `npm run build` στο farmer-portal (με `VITE_API_BASE=https://farmers.opekepe.gr/api`)
2. `rsync` του `dist/` στο Oracle VM
3. Επαλήθευση HTTP 200

**Μετά:** Άνοιξε browser → `https://farmers.opekepe.gr` (ή `https://<ORACLE_IP>` για demo)

---

## ΣΥΝΟΨΗ — Σειρά εντολών από μηδέν

```bash
# ─── ΦΑΣΗ Α: LXC ────────────────────────────────────────────────────────────
cd ~/Desktop/OPEKEPE-HLF
sudo ./deploy/lxc-setup/01-install-lxc.sh
# → REBOOT αν χρειαστεί, μετά ξανά:
# sudo ./deploy/lxc-setup/01-install-lxc.sh

sudo ./deploy/lxc-setup/02-create-containers.sh   # ~10 λεπτά
sudo ./deploy/lxc-setup/03-install-deps.sh         # ~20 λεπτά

# ─── ΦΑΣΗ Β: Crypto ──────────────────────────────────────────────────────────
sudo ./deploy/lib/distribute-crypto.sh

# ─── ΦΑΣΗ Γ: WireGuard ───────────────────────────────────────────────────────
sudo ./deploy/wireguard/setup-laptop.sh
cat ./deploy/wireguard/keys/laptop-public.key   # ← αντίγραψε αυτό

# [Στο Oracle VM:]
# sudo ./setup-oracle.sh <LAPTOP_PUBLIC_KEY>
# [Αντίγραψε Oracle public key πίσω στο laptop:]

echo '<ORACLE_PUBLIC_KEY>' > ./deploy/wireguard/keys/oracle-public.key
sudo wg-quick down wg0 && sudo wg-quick up wg0
sudo ./deploy/wireguard/test-connectivity.sh      # ← επαλήθευση

# ─── ΦΑΣΗ Δ: Fabric ──────────────────────────────────────────────────────────
sudo ./deploy/start-all.sh                         # ή --lite για 15GB
# Περίμενε να τελειώσει (~5 λεπτά)

sudo lxc-attach -n lxc-opekepe -- \
    bash /opt/opekepe-hlf/deploy/opekepe/fabric-init.sh   # ← ΜΙΑ ΦΟΡΑ

# ─── ΦΑΣΗ Ε: Oracle VM ───────────────────────────────────────────────────────
# [Στο Oracle VM:]
# sudo ./setup-nginx-ssl.sh --domain farmers.opekepe.gr

./deploy/oracle-vm/deploy-portal.sh <ORACLE_PUBLIC_IP>
```

---

## Μετά το πρώτο setup — Καθημερινή χρήση

```bash
# Εκκίνηση (π.χ. μετά από reboot laptop):
sudo ./deploy/start-all.sh

# Status:
sudo ./deploy/start-all.sh --status

# Διακοπή:
sudo ./deploy/stop-all.sh

# Logs OPEKEPE backend:
sudo lxc-attach -n lxc-opekepe -- journalctl -u opekepe-backend -f

# Docker logs peer:
sudo lxc-attach -n lxc-opekepe -- docker logs peer0.opekepe -f

# Deploy νέο farmer-portal (μετά από αλλαγές κώδικα):
./deploy/oracle-vm/deploy-portal.sh <ORACLE_IP>
```

---

## RAM — Τι να περιμένεις

| Profile | Ανά container | Σύνολο | Ελεύθερο (laptop 26GB) |
|---------|--------------|--------|------------------------|
| `--full` (default) | ~2.3 GB | ~14 GB | ~12 GB |
| `--lite` | ~1.0 GB | ~6 GB  | ~20 GB |

**Για τον συνεργάτη (15GB):** χρησιμοποίησε πάντα `--lite`. Έχει ~9GB ελεύθερο.

---

## Πιθανά προβλήματα

| Πρόβλημα | Λύση |
|----------|------|
| Container δεν ξεκινά | `sudo dmesg \| tail -20` — ίσως χρειάζεται reboot για cgroup v2 |
| Docker δεν τρέχει μέσα σε LXC | Έλεγξε `lxc.apparmor.allow_nesting = 1` στο config |
| WireGuard tunnel δεν συνδέεται | Ελέγξε UDP 51820 στο Oracle Security List |
| Peer δεν μπαίνει στο channel | `docker logs peer0.opekepe` — ίσως λάθος TLS cert path |
| Backend δεν ξεκινά | `journalctl -u opekepe-backend -n 50` |
| Oracle VM δεν proxάρει | `ping 10.99.0.2` από Oracle — ελέγξε tunnel |
