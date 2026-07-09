# RUNBOOK — Multi-machine Deployment (Σεπτέμβριος 2026)

> Βήμα-βήμα οδηγός για την τελική παρουσίαση σε **6 φυσικά μηχανήματα** (Model Y —
> κάθε org κρατά τα δικά της private keys). Συμπληρώνει το [README.md](README.md)
> (reference)· εδώ είναι η **επιχειρησιακή** ροή: ποιος κάνει τι, με τη σειρά.
>
> **Κατάσταση:** επικυρωμένο στατικά (`docker compose config`, `configtxgen` →
> valid genesis, registry round-trip). **Δεν έχει τρέξει ακόμη σε 6 μηχανήματα** —
> αυτή είναι η πρόβα. Τα βήματα με 🔶 είναι χειροκίνητα (δεν αυτοματοποιούνται από
> τα scripts).

---

## 1. Οι 6 οργανισμοί — ρόλοι

| Org | Consortium IP | Tailscale IP | Ρόλος | Orderer (consenter) | Backend | Portal | Chaincodes που **τρέχει** |
|---|---|---|---|---|---|---|---|
| **OPEKEPE** | 10.10.0.10 | 100.64.0.3 | **orchestrator** | ✓ (ID 1) | ✓ | opekepe-portal | policy · entitlement · subsidy |
| **AADE** | 10.10.0.20 | 100.64.0.4 | member | ✓ (ID 2) | ✓ | aade-portal | entitlement · subsidy |
| **Regional** | 10.10.0.30 | 100.64.0.2 | member | ✓ (ID 3) | ✓ | regional-portal | entitlement · subsidy |
| **Ministry** | 10.10.0.40 | 100.64.0.6 | member | ✓ (ID 4) | ✓ | ministry-portal | policy · entitlement · subsidy |
| **Bank** | 10.10.0.50 | 100.64.0.5 | member | — | ✓ | bank-portal | subsidy |
| **EU Observer** | 10.10.0.60 | 100.64.0.1 | observer | — | — | (audit only) | — (committer only) |

**Ο OPEKEPE (Lenovo) = orchestrator:** τρέχει ΚΑΙ σαν κανονικός org (`org.sh`) ΚΑΙ τα
scripts συντονισμού (`build-and-ship.sh`, `registry.sh`, `org.sh genesis/cc-package/cc-commit`).

Working dirs:
- **Orchestrator (Lenovo):** από τη ρίζα του repo → `prod-deploy/ship`, `prod-deploy/org`, `prod-deploy/infra/registry`
- **Κάθε member VM:** `/opt/opekepe-hlf/prod-deploy/org`, `/opt/opekepe-hlf/prod-deploy/infra/registry`

---

## 2. Προαπαιτούμενα (σε ΚΑΘΕ μηχάνημα, μία φορά)

```bash
# Docker + git
curl -fsSL https://get.docker.com | sudo bash
sudo usermod -aG docker "$USER"        # logout/login μετά

# Tailscale (Headscale server: 89.168.23.220:8080)
curl -fsSL https://tailscale.com/install.sh | sh
sudo tailscale up --login-server http://89.168.23.220:8080
```

**Μόνο ο orchestrator (Lenovo):**
```bash
# SSH key για passwordless πρόσβαση σε όλα τα VMs
ssh-keygen -t ed25519 -f ~/.ssh/opekepe_deploy -N ""
for ip in 100.64.0.4 100.64.0.2 100.64.0.6 100.64.0.5 100.64.0.1; do
  ssh-copy-id -i ~/.ssh/opekepe_deploy.pub <user>@$ip     # βλ. infra/tailscale/hosts.env για users
done
```

> Οι IPs/users ανά org είναι στο [infra/tailscale/hosts.env](infra/tailscale/hosts.env).
> Αν χρησιμοποιήσετε τις consortium IPs (10.10.0.x) αντί Tailscale, ρυθμίστε ανάλογα
> το `/etc/hosts` κάθε VM (το `org.sh init` παράγει έτοιμο `hosts.fragment`).

---

## 3. Η ροή σε φάσεις (master sequence)

Υπάρχουν **3 σημεία συγχρονισμού** (barriers) — κανείς δεν προχωρά πριν ολοκληρώσουν όλοι.

```
Φ1 push ─► Φ2 enroll (×6) ─►[BARRIER 1]─► Φ3 collect ─► Φ4 genesis ─► Φ5 distribute
   └─► Φ6 registry (CC images) ─►[BARRIER 2]─► Φ7 up + join (×6) ─►[BARRIER 3]─► Φ8 chaincode
```

### Φάση 1 — Push κώδικα · **ORCHESTRATOR**
```bash
cd prod-deploy/ship
./build-and-ship.sh push          # prod-deploy/ scripts + build contexts → και τα 6 VMs
```

### Φάση 2 — Self-enroll · **ΚΑΘΕ ORG** (τα private keys μένουν στη VM)
Σε κάθε μηχάνημα (ή driven από Lenovo με `remote`, βλ. §4):
```bash
cd /opt/opekepe-hlf/prod-deploy/org          # ο orchestrator: cd prod-deploy/org
./org.sh init <org>                     # .env + secrets + portal TLS + hosts.fragment
./org.sh enroll                         # ca.<org> up → self crypto → exchange/<MSPID>/ (public)
```
🔶 **BARRIER 1:** και οι 6 πρέπει να έχουν κάνει `enroll` πριν συνεχίσει ο orchestrator.

### Φάση 3 — Collect public bundles · **ORCHESTRATOR**
```bash
cd prod-deploy/ship
./build-and-ship.sh collect       # exchange/<MSPID>/ κάθε VM → orchestrator (έλεγχος: κανένα private key)
```

### Φάση 4 — Assemble genesis · **ORCHESTRATOR**
```bash
cd prod-deploy/org
./org.sh genesis                  # exchange/ → configtx.yaml → configtxgen → assets/subsidychannel.block
```

### Φάση 5 — Distribute bundles + genesis · **ORCHESTRATOR**
```bash
cd prod-deploy/ship
./build-and-ship.sh distribute    # exchange/ (bundles) + assets/*.block → και τα 6 VMs
```

### Φάση 6 — CCaaS registry (Λύση 3) 
**ORCHESTRATOR:**
```bash
cd prod-deploy/infra/registry
./registry.sh up                  # registry:2 + build 3 CC images + push (localhost:5000)
```
**ΚΑΘΕ member VM** (ο orchestrator τα έχει ήδη τοπικά):
```bash
cd /opt/opekepe-hlf/prod-deploy/infra/registry
REGISTRY_ADDR=100.64.0.3:5000 ./registry.sh pull    # trust registry + pull + retag στα bare names
```
🔶 **BARRIER 2:** genesis + CC images σε κάθε VM πριν το `up`.

### Φάση 7 — Up + join · **ΚΑΘΕ ORG** (κάθε org κάνει join τον εαυτό της)
```bash
cd /opt/opekepe-hlf/prod-deploy/org
./org.sh up                       # ca · couch · peer0 · [orderer0] · 3× CCaaS · [backend] · [portal]
./org.sh join                     # osnadmin join δικός του orderer (αν έχει) + peer channel join δικός του peer
```
🔶 **BARRIER 3:** όλοι οι peers up + joined πριν το chaincode commit.

### Φάση 8 — Chaincode lifecycle
**ORCHESTRATOR — package:**
```bash
cd prod-deploy/org
BUILD_CC_IMAGES=no ./org.sh cc-package    # (τα images τα έχτισε ήδη το registry.sh) → exchange/chaincode/
cd ../ship
./build-and-ship.sh distribute            # στέλνει το exchange/chaincode/ (packages + package-ids) στους members
```

🔶 **ΚΑΘΕ ENDORSING VM — γράψε τα πραγματικά package IDs στο .env + restart CCaaS:**
```bash
cd /opt/opekepe-hlf/prod-deploy/org
set -a; source ../exchange/chaincode/package-ids.env; set +a
sed -i \
 -e "s|^ENTITLEMENT_CC_PACKAGE_ID=.*|ENTITLEMENT_CC_PACKAGE_ID=${ENTITLEMENT_CC_PACKAGE_ID}|" \
 -e "s|^SUBSIDY_CC_PACKAGE_ID=.*|SUBSIDY_CC_PACKAGE_ID=${SUBSIDY_CC_PACKAGE_ID}|" \
 -e "s|^POLICY_CC_PACKAGE_ID=.*|POLICY_CC_PACKAGE_ID=${POLICY_CC_PACKAGE_ID}|" .env
./org.sh up                               # ξανα-apply → οι CCaaS containers σηκώνονται με τα σωστά IDs
```
> Γιατί: ο CCaaS server χρειάζεται `CORE_CHAINCODE_ID_NAME = <package id>`. Το `.env`
> ξεκινά με `:pending`· τα αληθινά IDs βγαίνουν από το `cc-package`.

**ΚΑΘΕ ENDORSING ORG — install + approve για τον εαυτό του:**
```bash
./org.sh cc-deploy                # install (αν το endorse-άρει) + approveformyorg
```
Ποιος τρέχει τι:
- policy → **opekepe, ministry** (install) · approve: +aade, regional, bank
- entitlement → **opekepe, aade, regional, ministry**
- subsidy → **opekepe, aade, regional, ministry, bank**
- **euobserver → τίποτα** (committer only)

**ORCHESTRATOR — commit (αφού approve-άρουν όλοι):**
```bash
cd prod-deploy/org
./org.sh cc-commit                # commit 3 defs, μαζεύει endorsements ΑΠΟ όλα τα VMs (FQDN + TLS από exchange)
```

---

## 4. Ανά οργανισμό — τι τρέχει το κάθε μηχάνημα (command sheets)

> Ο orchestrator μπορεί να οδηγήσει ΟΛΑ τα βήματα των members από το Lenovo με:
> `cd prod-deploy/ship && ./build-and-ship.sh remote <org> <org.sh args…>`
> (π.χ. `./build-and-ship.sh remote aade enroll`). Τα παρακάτω sheets δείχνουν τι
> εκτελείται **σε κάθε μηχάνημα** — είτε τοπικά είτε μέσω `remote`.

### 🟦 OPEKEPE (Lenovo) — orchestrator + org
```bash
# — συντονισμός —
cd prod-deploy/ship        && ./build-and-ship.sh push
# (περίμενε enroll όλων) → collect → genesis → distribute:
cd prod-deploy/org         && ./org.sh init opekepe && ./org.sh enroll
cd ../ship            && ./build-and-ship.sh collect
cd ../org             && ./org.sh genesis
cd ../ship            && ./build-and-ship.sh distribute
cd ../infra/registry  && ./registry.sh up
# — σαν org —
cd ../../org          && ./org.sh up && ./org.sh join
# — chaincode —
BUILD_CC_IMAGES=no ./org.sh cc-package
cd ../ship && ./build-and-ship.sh distribute        # μοίρασε τα packages
cd ../org  && ./org.sh cc-deploy                    # opekepe: policy+entitlement+subsidy
# (αφού κάνουν cc-deploy όλοι) →
./org.sh cc-commit
```

### 🟩 AADE / Regional / Ministry — members με orderer
```bash
cd /opt/opekepe-hlf/prod-deploy/org
./org.sh init <org>            # <org> = aade | regional | ministry
./org.sh enroll                # → BARRIER 1
# (orchestrator: collect/genesis/distribute + registry up)
cd /opt/opekepe-hlf/prod-deploy/infra/registry && REGISTRY_ADDR=100.64.0.3:5000 ./registry.sh pull
cd /opt/opekepe-hlf/prod-deploy/org
./org.sh up && ./org.sh join   # σηκώνει ΚΑΙ orderer0 (consenter) → BARRIER 3
# (orchestrator: cc-package + distribute) → package-id bridge (§3 Φ8) →
./org.sh cc-deploy             # aade/regional: entitlement+subsidy · ministry: +policy
```

### 🟨 Bank — member χωρίς orderer
```bash
cd /opt/opekepe-hlf/prod-deploy/org
./org.sh init bank && ./org.sh enroll
cd ../infra/registry && REGISTRY_ADDR=100.64.0.3:5000 ./registry.sh pull
cd ../../org && ./org.sh up && ./org.sh join      # ΧΩΡΙΣ orderer (μόνο peer)
# package-id bridge →
./org.sh cc-deploy                                 # bank: μόνο subsidy
```

### 🟥 EU Observer — committer only (read-only audit)
```bash
cd /opt/opekepe-hlf/prod-deploy/org
./org.sh init euobserver && ./org.sh enroll
cd ../infra/registry && REGISTRY_ADDR=100.64.0.3:5000 ./registry.sh pull   # προαιρετικό
cd ../../org && ./org.sh up && ./org.sh join       # peer joins & COMMIT-άρει blocks — δεν endorse-άρει
# ΚΑΝΕΝΑ cc-deploy — δεν εγκαθιστά chaincode
```
> Ο EU Observer βλέπει/επικυρώνει κάθε block (audit) αλλά δεν συμμετέχει σε
> endorsement. Είναι committer-only — γι' αυτό δεν τρέχει chaincode ούτε backend.

---

## 5. Oracle VM + farmer-portal (δημόσια είσοδος)

Ξεχωριστό Oracle Cloud VM· δημόσιο farmer-portal με proxy `/api/*` → OPEKEPE backend
μέσα από το VPN.
```bash
# [Oracle VM]
sudo prod-deploy/infra/oracle/setup-nginx-ssl.sh --domain farmers.opekepe.gr
# [orchestrator]
prod-deploy/infra/oracle/deploy-portal.sh <ORACLE_PUBLIC_IP>
```

---

## 6. Επαλήθευση (μετά το commit)

```bash
# σε κάθε VM
./org.sh status                                   # όλα τα containers healthy;
docker exec peer0.<org> peer channel list         # → subsidychannel
# chaincode committed;
docker exec peer0.opekepe peer lifecycle chaincode querycommitted --channelID subsidychannel
# backend health (κάθε org με backend)
curl http://<VM_IP>:8090/health
# portals: https://portal.<org>  (self-signed) · farmer: https://farmers.opekepe.gr
```

**Demo flow (Plan 9):** farmer υποβάλλει ΕΑΕ (farmer-portal) → AADE (tax) → Regional
(land) → OPEKEPE (LPIS + eligibility) → Ministry (escalation) → OPEKEPE (approval) →
Bank (payment) → EU Observer βλέπει όλα τα blocks.

---

## 7. Troubleshooting

| Σύμπτωμα | Έλεγχος |
|---|---|
| `org.sh enroll` κολλάει στο "Waiting for CA" | `./org.sh logs ca` · ελέγξε ότι το `ca.<org>:7054` δένει στο σωστό `VM_IP` |
| `collect` δεν βρίσκει bundle | ο org δεν έκανε `enroll`, ή SSH — `ssh-copy-id` πρώτα |
| `org.sh genesis` → "missing public bundle" | κάποιος δεν έκανε `enroll`/`collect` — τρέξε ξανά collect |
| `docker compose up` → image not found (`*-cc:1.0`) | δεν έγινε `registry.sh pull` σε αυτό το VM |
| `registry.sh pull` → http/https error | δεν προστέθηκε το `insecure-registries` — `sudo systemctl restart docker` μετά |
| CCaaS container restart loop | το `.env` έχει `:pending` — κάνε το package-id bridge (§3 Φ8) |
| peer δεν κάνει join | το genesis block δεν έφτασε — ξανά `distribute`· δες `assets/subsidychannel.block` στο VM |
| `cc-commit` δεν μαζεύει endorsements | member peer down/όχι joined, ή λείπει το TLS root στο `exchange/<MSPID>/` |
| cross-host FQDN δεν λύνεται | λείπει το `/etc/hosts` fragment — `cat prod-deploy/org/hosts.fragment >> /etc/hosts` σε κάθε VM |

---

## 8. Γρήγορη λίστα (μία σελίδα)

```
[Lenovo]  ship/build-and-ship.sh push
[×6]      org/org.sh init <org> && org/org.sh enroll
[Lenovo]  ship/build-and-ship.sh collect
[Lenovo]  org/org.sh genesis
[Lenovo]  ship/build-and-ship.sh distribute
[Lenovo]  infra/registry/registry.sh up
[×5]      infra/registry/registry.sh pull            (REGISTRY_ADDR=100.64.0.3:5000)
[×6]      org/org.sh up && org/org.sh join
[Lenovo]  BUILD_CC_IMAGES=no org/org.sh cc-package && ship/build-and-ship.sh distribute
[×endors] <package-id bridge> && org/org.sh cc-deploy
[Lenovo]  org/org.sh cc-commit
[verify]  peer channel list · querycommitted · curl :8090/health · portals
```
