# OPEKEPE-HLF — RUNBOOK: Πλήρης Προσομοίωση (End-to-End)

> **Σκοπός:** Ένα ενιαίο, αναλυτικό runbook που σε πάει από το **μηδέν** μέχρι μια **πλήρη
> προσομοίωση** της ροής επιδοτήσεων ΚΑΠ — δίκτυο, backends, portals, seed data, ενέργειες στο UI
> (υπάλληλοι + αγρότης self-custody) και επαλήθευση στο ledger.
>
> Για βαθύτερες λεπτομέρειες ανά κομμάτι δες: [docs/00 Architecture](docs/00.%20ARCHITECTURE%20&%20GETTING%20STARTED.md) ·
> [docs/5 Seed & Query](docs/05.%20SEED-AND-QUERY-GUIDE.md) · [docs/8 Portals](docs/07.%20FRONTENDS%20%26%20PORTALS%20GUIDE.md) ·
> [docs/9 Farmer Self-Custody](docs/08.%20FARMER%20SELF-CUSTODY.md) · [docs/09 Farmer Registration](docs/09.%20FARMER%20REGISTRATION.md).

---

## 0. Πόσα terminals χρειάζομαι;

**Σημαντικό:** τα scripts **δεν μπλοκάρουν** το terminal — σηκώνουν containers με `docker up -d`
και επιστρέφουν (εξαίρεση μόνο τα `local` modes). Άρα **1 terminal αρκεί** για όλο το setup.

Για *προσομοίωση* όμως θέλεις να **βλέπεις live τα events** ενώ κάνεις ενέργειες στο UI και να **ρωτάς
το ledger** — γι' αυτό προτείνονται **3 terminals + 1 browser**:

| # | Ρόλος | Path εργασίας | Τι κάνει |
|---|---|---|---|
| **T1** | **Χειριστής** (control) | `~/Desktop/OPEKEPE-HLF/deploy` | network → backends → frontends → seed (σειριακά) |
| **T2** | **Παρατηρητής** (logs) | `~/Desktop/OPEKEPE-HLF/deploy` | live logs chaincode/peer — βλέπεις τα events καθώς συμβαίνουν |
| **T3** | **Ερωτήσεις** (queries) | `~/Desktop/OPEKEPE-HLF/deploy` | `peer` CLI + `curl` CouchDB — επαλήθευση του ledger |
| **🌐** | Browser | — | Τα UI portals + farmer wallet-extension |

> **Γιατί χωριστά terminals;** Το T2 (logs) «τρέχει συνεχώς» με `-f` (follow) και μπλοκάρει — δεν μπορείς
> να γράψεις άλλη εντολή εκεί. Το T3 (queries) θέλει τα δικά του `export` env vars (βλ. Φάση 8).

---

## 🔢 Η ΣΩΣΤΗ ΣΕΙΡΑ από το μηδέν — **μία εντολή**

```bash
cd ~/Desktop/OPEKEPE-HLF
./deploy/ctl up
```

Αυτό είναι όλο. Εννέα βήματα, με τη σειρά, με **πραγματικές πύλες** ανάμεσά τους:

```
platform → external → identity → ordering → ledger → contracts → connectors → portals → seed
```

| βήμα | τι σηκώνει | η πύλη του |
|---|---|---|
| `platform` | τίποτα — ελέγχει docker, Fabric CLI, δίκτυο, env, ονόματα | `docker info` · `fabric-public` |
| `external` | **τα μητρώα των φορέων** + τα δεδομένα τους | `/v1/ready` = «η βάση απαντά ΚΑΙ το schema εφαρμόστηκε» |
| `identity` | CA → ταυτότητες → δημόσια bundles | bundle ανά MSP · το `ca.farmers` **μένει πάνω** |
| `ordering` | orderers + genesis + join consenters | `osnadmin channel list` |
| `ledger` | CouchDB → peers → join | `peer channel list` |
| `contracts` | package → CCaaS → install/approve/commit | `querycommitted` = 3 |
| `connectors` | gateway · listeners · REST | `/ready` = «μητρώο ∧ peer» |
| `portals` | οι πύλες nginx | `GET /` → 200 |
| `seed` | η ενεργή πολιτική ΚΑΠ, **on-chain** | query στο policy-chaincode |

**Γιατί αυτή η σειρά:** τα εξωτερικά συστήματα **προϋπάρχουν** της κοινοπραξίας —
η ΑΑΔΕ τηρούσε φορολογικό μητρώο δεκαετίες πριν υπάρξει Fabric. Το βήμα `external`
τρέχει ΟΛΟΚΛΗΡΟ χωρίς ούτε ένα peer, και αυτό είναι η απόδειξη ότι ο διαχωρισμός
είναι αληθινός. Μετά έρχεται η κοινοπραξία, και τελευταίοι οι connectors — μια
αρχή που δεν μπορεί να συμβουλευτεί το μητρώο της δεν έχει τι να υπογράψει.

Το `up` είναι **idempotent**: κάθε βήμα ελέγχει πρώτα την πύλη του και, αν είναι
πράσινη, το προσπερνά. Ένα διακομμένο bootstrap συνεχίζεται με την **ίδια** εντολή.

```bash
./deploy/ctl status                 # πού βρίσκομαι — χωρίς καμία παρενέργεια
./deploy/ctl up external            # ΕΝΑ βήμα
./deploy/ctl up connectors aade     # ΕΝΑ βήμα, ΕΝΑΣ φορέας
SEED_COUNT=300 ./deploy/ctl up external   # περισσότεροι πολίτες στα μητρώα
```

> Τα `env/dev/*.env` είναι στο git και δεν σβήνονται· σε φρέσκο clone τα παράγει
> μόνο του το βήμα `platform`. Χειροκίνητα: `./deploy/ctl gen-env`.

> **🎓 Diploma-gate (νέος γεωργός · IPFS)** — **μόνιμος κανόνας, δεν απενεργοποιείται** (commit
> `fe13f44`): κάθε εγγραφή κατηγορίας `YOUNG` ανεβάζει **υποχρεωτικά** πτυχίο και περνά από human
> review υπαλλήλου ΟΠΕΚΕΠΕ. Το παλιό flag `DIPLOMA_GATE_ENABLED` **έχει αφαιρεθεί** — το σκέτο
> `./deploy/ctl up --from connectors` σηκώνει από μόνο του και τους **2 Kubo κόμβους** (`ipfs.opekepe`,
> `ipfs.ministry`). Το κοινό `swarm.key` το παράγει ήδη το `ctl gen-env` (βήμα 0, gitignored) — σε
> **νέο μηχάνημα** τρέξε `./deploy/ctl gen-env` μία φορά. Πλήρης οδηγός: [docs/10 IPFS Diploma Storage](docs/10.%20IPFS%20DIPLOMA%20STORAGE.md).

**Teardown → από την αρχή:** `./deploy/ctl reset` → `./deploy/ctl up`. Το
`reset` σβήνει και τα IPFS volumes → **τελείως φρέσκο**
(καθαρό από παλιές δοκιμές: registrations, on-chain farmers, ανεβασμένα πτυχία).

---

## Φάση 0 — Προαπαιτούμενα (μία φορά στη ζωή του μηχανήματος)

| Εργαλείο | Έκδοση | Έλεγχος |
|---|---|---|
| Docker + Compose v2 | — | `docker compose version` |
| Go | ≥ 1.21 | `go version` |
| Node | ≥ 22 | `node -v` |
| Python3 | any | `python3 --version` (για `json.tool`) |

**Fabric binaries** (peer, orderer, configtxgen, osnadmin, fabric-ca-client) — **T1**:
```bash
cd ~/Desktop/OPEKEPE-HLF
./install-fabric.sh          # → fabric-samples/bin  (το ctl τα βάζει μόνο του στο PATH)
```

**Keycloak hostname για τον browser** (μία φορά) — απαραίτητο για login υπαλλήλου:
```bash
echo "127.0.0.1 keycloak" | sudo tee -a /etc/hosts
```
> Ο browser κάνει το OIDC token exchange απευθείας με το host `keycloak` — χωρίς αυτή τη γραμμή το
> login υπαλλήλου στα org-portals αποτυγχάνει. Ο **αγρότης** (farmer-portal + wallet) **δεν** το χρειάζεται.

**Env files** (`env/dev/<org>.env`) — παράγονται από το `topology.conf`:
```bash
./deploy/ctl gen-env          # ΜΟΝΟ σε φρέσκο checkout χωρίς env/dev, ή όταν αλλάξεις topology.conf
```
> Είναι **committed** στο git, οπότε συνήθως υπάρχουν ήδη. Το `ctl reset` **δεν** τα σβήνει, άρα στον
> κανονικό κύκλο δεν χρειάζεται να ξανατρέξει· σε φρέσκο clone τα παράγει μόνο του το βήμα `platform`.

---

## Φάση 1 — Δίκτυο Fabric  ·  **T1**

```bash
cd ~/Desktop/OPEKEPE-HLF/deploy
./deploy/ctl up
```
**Τι κάνει (~3–5 λεπτά):** χτίζει τα chaincode images → σηκώνει 7 CAs (6 orgs + `farmers-ca`) → παράγει
crypto/MSP/TLS για κάθε org (η `farmers` παίρνει **μόνο** CA+MSP, χωρίς peer) → σηκώνει 6 peers, 4 orderers
(SmartBFT), 6 CouchDB → φτιάχνει **genesis** με το **FarmersMSP ως Application org** → join στο κανάλι
`subsidychannel` → install/approve/commit τα 3 chaincodes (`policy`, `entitlement`, `subsidy`).

**Έλεγχος:**
```bash
./deploy/ctl status          # όλα τα containers Up;
./deploy/ctl channel    # ίδιο block height παντού + 3 chaincodes committed (Sequence: 1)
```
Πρέπει να δεις: 6 peers, 4 orderers, 7 CAs, 6 CouchDB, **15 chaincode containers** (3 × 5 orgs — ο
**Παρατηρητής ΕΕ δεν τρέχει chaincode**, είναι read-only: μόνο peer + CouchDB + CA).

---

## Φάση 1.5 — Monitoring: Prometheus + Grafana (προαιρετικό)  ·  **T1**

> Παρακολουθεί **μόνο το Fabric layer** (6 peers + 4 orderers) — dev-only, δικό του compose project,
> μηδενική εξάρτηση από backends/frontends (χρειάζεται μόνο το `fabric-public` network της Φάσης 1).
> **Ήδη αυτόματο:** ανεβαίνει μόνο του μαζί με τα backends στη **Φάση 2** — αυτό το βήμα χρειάζεται
> μόνο αν θες monitoring **χωρίς** backends, ή θες να καταλάβεις τι είναι/πώς να το ανοίξεις.

**Τι είναι:** το κάθε peer/orderer εκθέτει ήδη μετρικές (`CORE_METRICS_PROVIDER=prometheus` /
`ORDERER_METRICS_PROVIDER=prometheus`, ήδη ενεργό σε όλα τα org configs). Το **Prometheus** είναι ο
συλλέκτης — κάθε 15s «τραβάει» (scrape) αυτές τις μετρικές και τις αποθηκεύει σαν time-series. Το
**Grafana** διαβάζει από το Prometheus και τις οπτικοποιεί σε dashboards (γραφήματα, όχι μόνο νούμερα
σε log γραμμές).

**Χειροκίνητα (standalone, αν δεν έτρεξες ακόμα Φάση 2):**
```bash
docker compose -f compose/shared/monitoring.dev.yaml -p monitoring --project-directory . up -d
```

**Πού ανοίγω τι:**
| Τι | URL | Credentials |
|---|---|---|
| Prometheus (raw targets/queries) | http://localhost:9090 | — |
| Grafana (dashboards) | http://localhost:3000 | `admin` / `admin` |

Στο Grafana, dashboard **"Fabric Overview"** (φάκελος "Fabric") — auto-provisioned, δείχνει: πόσα
peers/orderers είναι up, target health ανά org, ledger block height ανά org (πρέπει να είναι ίδιο
παντού — αν όχι, κάτι δεν έχει sync-άρει), και scrape latency.

**Teardown:** ξεχωριστό project — `docker compose -p monitoring down -v` το αφαιρεί πλήρως χωρίς καμία
επίδραση στο υπόλοιπο stack. (Καλύπτεται επίσης από το `./deploy/ctl down`.)

> **Scope:** μόνο Fabric layer προς το παρόν — backend Go `/metrics`, node-exporter/cAdvisor,
> Alertmanager είναι εκτός scope (βλ. memory.md, κδ' συνεδρία).

---

## Φάση 2 — Backends + Keycloak  ·  **T1**

```bash
./deploy/ctl up connectors            # 6 Go backends + shared dev Keycloak + Mailpit + Monitoring (περιμένει τα realms)
```
**Τι κάνει:** σηκώνει το shared Keycloak (realm-per-org, seeded staff), Mailpit, το Prometheus+Grafana
monitoring (βλ. Φάση 1.5), τις **5 Postgres βάσεις** των εξωτερικών μητρώων (ΟΠΕΚΕΠΕ/ΑΑΔΕ/Περιφέρεια/
Υπουργείο/Τράπεζα), τους **2 κόμβους Kubo** (IPFS diploma store) και τα 6 org backends. Κάθε backend
συνδέεται ως `backend@<org>` (δικό του MSP), εκθέτει REST στο `:8090+i`, και ο **OPEKEPE** backend είναι
επιπλέον **orchestrator** (ακούει chaincode events) + host του **farmer self-custody gateway**.

**Έλεγχος:**
```bash
for p in 8090 8091 8092 8093 8094 8095; do curl -s http://localhost:$p/health; echo; done
# → 6 × {"channel":"subsidychannel","msp":"…MSP","status":"ok"}  (Opekepe/AADE/Regional/Ministry/Bank/EUObserver)
docker logs opekepe-backend-1 2>&1 | grep "farmer self-custody"
# → "farmer self-custody routes mounted (FarmersMSP · offline signing + reads · CA https://ca.farmers:7054)"
```

---

## Φάση 3 — Frontends (7 portals + Taxisnet mock)  ·  **T1**

```bash
./deploy/ctl up portals           # χτίζει + σηκώνει nginx για κάθε portal (same-origin /api → backend)
```
Τα images χτίζονται με **`VITE_MOCK_MODE=false`** + `VITE_KEYCLOAK_URL` → **πραγματικό** mode (Keycloak login,
δεδομένα από το ledger μέσω backend).

| Portal | URL | | Portal | URL |
|---|---|---|---|---|
| ΟΠΕΚΕΠΕ | http://localhost:8175 | | Τράπεζα | http://localhost:8179 |
| ΑΑΔΕ | http://localhost:8176 | | EU Observer | http://localhost:8180 |
| Περιφέρεια | http://localhost:8177 | | **Αγρότης** | **http://localhost:8181** |
| Υπουργείο | http://localhost:8178 | | **Taxisnet mock** | **http://localhost:8182** |
| | | | **Mailpit** | **http://localhost:8025** |
| **Grafana** (Φάση 1.5) | **http://localhost:3000** | | **Prometheus** (Φάση 1.5) | **http://localhost:9090** |

**Έλεγχος:** τα 7 portals (`:8175`–`:8181`) πρέπει να επιστρέφουν **200**. Το **Taxisnet mock (`:8182`)
επιστρέφει 401 στο «/» — φυσιολογικό**, είναι OAuth proxy και όχι SPA· τσέκαρέ το με
`curl -o /dev/null -w '%{http_code}' http://localhost:8182/health` (→ 200). Το Grafana δίνει **302**
(redirect στο login), επίσης φυσιολογικό.

---

## Φάση 4 — Seed test data  ·  **T1**

```bash
./deploy/ctl up seed [N]            # ΕΝΙΑΙΟ seed· default N=100
```
**Τι κάνει (με τη σειρά):** (1) **Policy** `CAP-2026-v1` (endorsement AND OPEKEPE+Ministry) on-chain →
(2) **πολίτες** στο Taxisnet/ΑΑΔΕ (ΑΦΜ + bcrypt κωδικός + φορολογικό) → (3) τους **ίδιους** στα external
Postgres registries (Regional γη · ΛΠΙΣ · τράπεζα · Εθνικό Απόθεμα). Δικαιώματα/ΕΑΕ τα υποβάλλει πλέον ο ίδιος
ο αγρότης μέσω self-custody wallet (δεν seed-άρονται). Ίδιο N ⇒ ταιριάζουν τα ΑΦΜ.

> **Πόσοι πολίτες τελικά;** Το `N` (default **100**) είναι μόνο η **τυχαία δεξαμενή**. Πάνω σε αυτήν το
> `deploy/gen/citizens.sh` προσθέτει **202 deterministic showcase πολίτες** (ένας ανά σενάριο επίδειξης, ΑΦΜ που
> ξεκινούν από `9`), άρα με το default seed παίρνεις **302 συνολικά** — αυτό δείχνει και η έξοδος
> (`provisioned=302`). Η αντιστοίχιση σεναρίου↔ΑΦΜ γράφεται στο git-ignored
> **`deploy/.showcase-scenarios`**.

> **Taxisnet login (πύλη αγρότη):** κάθε πολίτης έχει **δικό του κωδικό** (production-grade local IdP,
> bcrypt, account lockout). Οι dev κωδικοί γράφονται στο git-ignored **`deploy/.taxisnet-citizens`**
> (ΑΦΜ + κωδικός ανά χρήστη· π.χ. ο 1ος πολίτης με το default seed είναι `449470347 / Ioannis!1966`).
> Νέος πολίτης: **«Ενεργοποίηση λογαριασμού»** στο `:8182` (ΑΦΜ + κωδικός, χωρίς κλειδάριθμο).
> Λεπτομέρειες: [docs/09](docs/09.%20FARMER%20REGISTRATION.md).

> **ΣΗΜΑΝΤΙΚΟ (2026-07-15):** Δεν υπάρχουν πια «7 curated αγρότες» με σταθερά ΑΦΜ. Η σπορά των μητρώων παράγει
> **N deterministic bulk πολίτες** με τυχαία (έγκυρα) ΑΦΜ/ονόματα/γη/IBAN. **Διάλεξε οποιονδήποτε ΑΦΜ** από
> το `.taxisnet-citizens` (ή `./show-farmer.sh <afm>`). Τα σενάρια της ροής **εξακολουθούν να συμβαίνουν
> αναδυόμενα** μέσα στα bulk δεδομένα:

| Σενάριο | Πώς προκύπτει στα bulk δεδομένα |
|---|---|
| Happy path | Ο τυπικός compliant πολίτης (declared == validated) → έγκριση & πληρωμή |
| Young farmer bonus (+25%) | ~15% των πολιτών είναι `YOUNG` (Ministry allocation +25%) |
| **Tax rejection** | ~8% είναι **μη-compliant** (tax debt/AFM inactive) → η ροή σταματά στην ΑΑΔΕ |
| **Escalation** | Πολίτες με μεγάλα εκτάρια/ποσό > threshold → συνυπογραφή Υπουργείου |
| Penalty | Αν declared > validated (over-declaration) → KAP penalty στον υπολογισμό |

> Δηλαδή αντί για «τρέξε τον Μαυρίδη», κάνεις: `show-farmer.sh <afm>` για να δεις τι θα κάνει ο κάθε
> πολίτης (π.χ. `tax_compliant=f` → tax rejection), και οδηγείς **αυτόν** στη ροή.

---

## Φάση 5 — UI: Portals υπαλλήλων  ·  **🌐 Browser**

Η **staff ταυτοποίηση** είναι **Μοντέλο Β**: ο υπάλληλος κάνει login μέσω **Keycloak** (realm του org του),
αλλά **δεν** κρατά blockchain κλειδί — το **backend** υπογράφει τα transactions με το `OrgMSP` server-side.

**Login (ίδια creds παντού):** χρήστης `admin` · κωδικός `<org>2026`
(π.χ. `admin / aade2026`). Άλλοι χρήστες: πίνακας στο [docs/8 §5.1](docs/07.%20FRONTENDS%20%26%20PORTALS%20GUIDE.md).

**Σειρά που «οδηγεί» μια ΕΑΕ μέχρι την πληρωμή** — ο OPEKEPE orchestrator αντιδρά αυτόματα στα events
(ΛΠΙΣ cross-check, συλλογή validations, αξιολόγηση επιλεξιμότητας), ενώ οι **δύο ανθρώπινες αποφάσεις**
(τελική έγκριση escalation + εκτέλεση πληρωμής) γίνονται με **κουμπιά** από τα portals:

1. **ΟΠΕΚΕΠΕ** (8175) — Πίνακας · Αγρότες · Αιτήσεις · **Εκκρεμότητες**. Οι μη-escalated αιτήσεις
   εγκρίνονται αυτόματα· οι **υψηλής αξίας (escalation)** σταματούν σε `ELIGIBILITY_ASSESSED` και
   περιμένουν στην καρτέλα **«Εκκρεμότητες»** για χειροκίνητη **Έγκριση/Απόρριψη** (κουμπιά →
   `POST /api/applications/{id}/approve|reject` → `FinalizeApprovalDecision`, με **συνυπογραφή
   Υπουργείου** να συλλέγεται αυτόματα). Εδώ εμφανίζεται όποιος πολίτης έχει αίτηση **> threshold** (escalation).
2. **ΑΑΔΕ** (8176) — Φορολογική επαλήθευση αγρότη/ΕΑΕ (αυτόματο μέσω event). (Για **μη-compliant** πολίτη → rejection, η ροή σταματά εδώ.)
3. **Περιφέρεια** (8177) — Επαλήθευση αγροτεμαχίων & εκταρίων (αυτόματο). (Αν declared > validated → penalty.)
4. **Υπουργείο** (8178) — Εθνικό αποθεματικό + **συνυπογραφή escalations** (αιτήσεις > 100k€, peer-level).
5. **Τράπεζα** (8179) — **Εντολές Πληρωμής**. Κάθε εγκεκριμένη αίτηση εκδίδει εντολή που περιμένει σε
   `PAYMENT_ORDERED`· ο υπάλληλος πατά **«Εκτέλεση»** (κουμπί → `POST /api/payment-orders/{id}/execute`
   → `RecordPaymentExecution` ως BankMSP).
6. **EU Observer** (8180) — **Read-only** audit + εξαγωγή δεδομένων.

> 💡 Άνοιξε πολλά portals σε καρτέλες του **ίδιου** browser — τα sessions αποθηκεύονται με ξεχωριστό
> κλειδί ανά portal, δεν συγκρούονται.

> ⚙️ **Auto vs Manual (default = manual στα 2 σημεία απόφασης).** Εξ ορισμού οι escalations **και** οι
> πληρωμές περιμένουν ανθρώπινη ενέργεια, ώστε τα κουμπιά των portals να είναι **λειτουργικά**. Για
> **πλήρως αυτόματη** ροή end-to-end (ό,τι έκλεινε μόνο του πριν), τρέξε τα backends με:
> `OPEKEPE_AUTO_APPROVE_ESCALATED=1 OPEKEPE_BANK_MODE=auto ./deploy/ctl up connectors`
> (ή θέσε τα ίδια env στα `deploy/env/dev/{opekepe,bank}.env`). Οι υπόλοιπες επαληθεύσεις (ΑΑΔΕ/Περιφέρεια)
> είναι πάντα αυτόματες μέσω events.

---

## Φάση 6 — UI: Αγρότης (εγγραφή + self-custody)  ·  **🌐 Browser + Chrome Extension**

Πλήρης οδηγός: [docs/09 Farmer Registration](docs/09.%20FARMER%20REGISTRATION.md). Θεωρία wallet: [docs/9](docs/08.%20FARMER%20SELF-CUSTODY.md).

### 6.1 Νέος αγρότης (Taxisnet → OTP → enroll)

1. **Φόρτωσε το wallet:** Chrome → `chrome://extensions` → Developer mode → **Load unpacked** →
   `frontends/wallet-extension/`.
2. **Εγγραφή:** `http://localhost:8181` → **Εγγραφή** → Taxisnet login (`:8182`, **ΑΦΜ + προσωπικός κωδικός**
   από `deploy/.taxisnet-citizens`· νέος πολίτης → «Ενεργοποίηση λογαριασμού»)
   → αίτηση εγγραφής → (auto ή staff approve) → email στο **Mailpit** (`:8025`) με link + plaintext secret.
3. **Enroll:** άνοιξε `http://localhost:8181/enroll?afm=<ΑΦΜ>` → εισάγαγε **ΑΦΜ + secret από email** →
   wallet CSR → `POST /api/farmer/enroll` → PIN setup.

> **🎓 Νέος γεωργός (πάντα — μόνιμος κανόνας):** στη φόρμα, κατηγορία **«Νέος γεωργός»** → εμφανίζεται
> υποχρεωτικό πεδίο **«Πτυχίο / Τίτλος σπουδών»** (PDF). Μετά την υποβολή η αίτηση πάει **πάντα** σε
> `pending_review` (ακόμα κι αν είναι φορολογικά compliant) → ο υπάλληλος ΟΠΕΚΕΠΕ (`8175` → «Αιτήσεις
> Εγγραφής») βλέπει το **CID + inline PDF** («Προβολή») → **«Έγκριση»** → συνεχίζει η κανονική ροή
> (email/enroll). Τα synthetic πτυχία: `tests/e2e/fixtures/diplomas/`.
>
> ⚠️ **Κάθε ΑΦΜ έχει ΜΙΑ *ενεργή* αίτηση** (εκκρεμή ή εγκεκριμένη). Αν ξαναδοκιμάσεις ίδιο ΑΦΜ που
> είναι ήδη εκκρεμής/εγγεγραμμένος παίρνεις **409** με εξήγηση στα ελληνικά — σωστό, όχι bug.
> **Αν όμως η αίτηση είχε απορριφθεί, η επανυποβολή επιτρέπεται κανονικά** (ΛΠ-05, 27/07: οι
> απορριφθείσες γραμμές μένουν ως ιστορικό ελέγχου και δεν μπλοκάρουν). Για επανάληψη σε
> φρέσκο-χωρίς-full-teardown:
> `docker exec opekepe-db-1 psql -U opekepe -d opekepe -c "DELETE FROM registration_requests WHERE afm='<ΑΦΜ>'"`
> (αν ήταν ήδη εγκεκριμένος/on-chain, διάλεξε άλλο ΑΦΜ — ο on-chain farmer δεν ξαναγράφεται).
>
> ℹ️ **Η φορολογική/ασφαλιστική ενημερότητα ΔΕΝ ελέγχεται πια στην εγγραφή** (27/07): είναι περιοδική
> κατάσταση, όχι μόνιμο χαρακτηριστικό, οπότε ο έλεγχος μετακόμισε στην **επαλήθευση της αίτησης
> δικαιωμάτων**. Η πύλη πτυχίου νέου γεωργού είναι πλέον η **μόνη** πύλη εγγραφής.

### 6.2 Υπάρχων αγρότης (είσοδος)

`http://localhost:8181` → **Είσοδος** → PIN ή WebAuthn unlock → dashboard.

### 6.3 Υποβολή ΕΑΕ (self-custody signing)

«Νέα ΕΑΕ» → συμπλήρωσε αγροτεμάχια/καθεστώτα → «Υποβολή». Το wallet επαληθεύει το proposal
(creator = self, MSP = FarmersMSP, fn = RegisterApplication, AFM match) πριν υπογράψει 2×.

> **Δήμος και κατηγορία γης συμπληρώνονται ΜΟΝΑ ΤΟΥΣ** από το επίσημο μητρώο μόλις αναγνωριστεί ο
> ΑΤΑΚ, και κλειδώνουν. Αν μείνουν κενά/επεξεργάσιμα, ο ΑΤΑΚ δεν βρέθηκε στο ΛΠΙΣ — **έλεγξε τον
> κωδικό τεμαχίου πριν κατηγορήσεις το προϊόν** (πλαστός parcelId → σιωπηλά 0 ha → καθολικός
> αποκλεισμός).

### 6.4 Τροποποίηση υποβεβλημένης ΕΑΕ

Όσο η περίοδος είναι **ανοικτή** και η αίτηση σε `SUBMITTED`, το κουμπί στη λίστα ΕΑΕ γράφει
**«Επεξεργασία αίτησης»** (όχι «Νέα αίτηση») και οδηγεί στην ίδια φόρμα με prefill → «Υπογραφή και
αποθήκευση αλλαγών». **Μία ενεργή ΕΑΕ ανά αγρότη/έτος** — δεύτερη ξεχωριστή αίτηση δεν επιτρέπεται
(θα επέτρεπε διαμοιρασμό δήλωσης για αποφυγή υψηλότερου κλιμακίου ποινής).

### 6.5 ⚠️ ΚΛΕΙΣΕ ΤΗΝ ΚΑΜΠΑΝΙΑ — αλλιώς δεν προχωράει ΤΙΠΟΤΑ

**Από 28/07 η ΕΑΕ δεν επαληθεύεται όσο η περίοδος υποβολής είναι ανοικτή** (ίδια λογική με τη ροή
δικαιωμάτων): `ValidateCompleteness` / `RecordTaxValidation` / `RecordRegionalLandValidation` /
`RecordLPISValidation` απορρίπτονται. Ο αγρότης υποβάλλει και τροποποιεί ελεύθερα χωρίς να έχει ήδη
ξεκινήσει επαλήθευση ή εντολή πληρωμής.

Αν λοιπόν υποβάλεις ΕΑΕ και **δεν βλέπεις κανένα event**, δεν έσπασε τίποτα — λείπει το κλείσιμο:

**ΟΠΕΚΕΠΕ portal → `http://localhost:8175/admin/campaigns` → «Κλείσιμο περιόδου»** (governance
override ΟΠΕΚΕΠΕ + Υπουργείο, κλείνει άμεσα) → ο orchestrator **σκουπίζει** τις εκκρεμείς αιτήσεις
και η ροή τρέχει μέχρι `PAYMENT_COMPLETE`.

> ⚠️ Το sweep-on-close πιάνει **όλες** τις εκκρεμείς αιτήσεις του έτους, όχι μόνο τη δική σου — και
> τα E2E specs **κλείνουν την ίδια κοινή καμπάνια**. Μετά από ένα τρέξιμο των specs, αιτήσεις άσχετων
> αγροτών έχουν ήδη προχωρήσει σε `PAYMENT_ORDERED` και **δεν είναι πια επεξεργάσιμες**. Πριν από
> χειροκίνητη δοκιμή τροποποίησης, **ξαναάνοιξε καμπάνια**.

---

## Φάση 7 — Παρατήρηση events (live)  ·  **T2**

Άσε αυτό το terminal να «τρέχει» ενώ κάνεις ενέργειες στο UI — βλέπεις τα events σε πραγματικό χρόνο:
```bash
cd ~/Desktop/OPEKEPE-HLF/deploy

# ροή subsidy (εγκρίσεις/πληρωμές):
./deploy/ctl logs opekepe subsidy-cc 2>&1 | grep -E "SUBMITTED|APPROVED|REJECTED|PAYMENT"

# ή όλα τα events του OPEKEPE peer:
./deploy/ctl logs opekepe peer0 2>&1 | grep -E "APPLICATION_SUBMITTED|VALIDATED|COMPLETED"
```

---

## Φάση 8 — Επαλήθευση ledger (queries)  ·  **T3**

### 8.1 peer CLI — όρισε **μία φορά** τα env vars αυτού του terminal
```bash
cd ~/Desktop/OPEKEPE-HLF/deploy
export PATH="$HOME/Desktop/OPEKEPE-HLF/fabric-samples/bin:$PATH"
export FABRIC_CFG_PATH="$HOME/Desktop/OPEKEPE-HLF/deploy"
export CORE_PEER_TLS_ENABLED=true
export CORE_PEER_LOCALMSPID=OpekepeMSP
export CORE_PEER_TLS_ROOTCERT_FILE="$FABRIC_CFG_PATH/organizations/opekepeMSP/peers/peer0.opekepe/tls/ca.crt"
export CORE_PEER_MSPCONFIGPATH="$FABRIC_CFG_PATH/organizations/opekepeMSP/users/Admin@opekepe/msp"
export CORE_PEER_ADDRESS="localhost:7051"
```
```bash
# ενεργή policy
peer chaincode query -C subsidychannel -n policy-chaincode \
  -c '{"function":"PolicyContract:GetActivePolicy","Args":[]}' | python3 -m json.tool

# αιτήσεις αγρότη (ανά έτος) — βάλε ΑΦΜ που έχεις οδηγήσει στη ροή (δες .taxisnet-citizens)
AFM=449470347    # π.χ. ο 1ος bulk πολίτης· ή όποιον διάλεξες
peer chaincode query -C subsidychannel -n subsidy-chaincode \
  -c "{\"function\":\"AuditContract:QueryByFarmer\",\"Args\":[\"${AFM}\",\"2026\"]}" | python3 -m json.tool

# entitlements αγρότη
peer chaincode query -C subsidychannel -n entitlement-chaincode \
  -c "{\"function\":\"EntitlementQueryContract:GetFarmerEntitlements\",\"Args\":[\"${AFM}\",\"2023-2027\"]}" | python3 -m json.tool
```

### 8.2 CouchDB (World State) — curl ή Fauxton UI
```bash
# λίστα documents στο subsidy chaincode
curl -s "http://admin:adminpw@localhost:5984/subsidychannel_subsidy-chaincode/_all_docs?include_docs=true&limit=20" | python3 -m json.tool
```
Fauxton στον browser: `http://localhost:5984/_utils` (login `admin` / `adminpw`).
Ανά org: OPEKEPE 5984 · AADE 5985 · Regional 5986 · Ministry 5987 · Bank 5988 · Observer 5989.

### 8.3 Απόδειξη farmer self-custody (creator = FarmersMSP στο block)
```bash
# η αίτηση του αγρότη στο CouchDB — βάλε ΑΦΜ που έχεις οδηγήσει στη ροή (δες .taxisnet-citizens)
curl -s -X POST "http://admin:adminpw@localhost:5984/subsidychannel_subsidy-chaincode/_find" \
  -H "Content-Type: application/json" \
  -d "{\"selector\":{\"docType\":\"subsidy_application\",\"farmerId\":\"${AFM}\"}}" | python3 -m json.tool
```

---

## Teardown  ·  **T1**

```bash
./deploy/ctl down     # containers, αντίστροφα· τα volumes ΜΕΝΟΥΝ
./deploy/ctl reset    # + volumes, crypto, genesis, bundles — καθαρό rebootstrap
./deploy/ctl nuke     # + ΟΛΟ το docker περιβάλλον — για εναλλαγή dev ↔ prod
```
> ⚠️ **ΜΗΝ** σβήσεις χειροκίνητα το `deploy/organizations/`: το γράφουν τα containers των CA ως
> **root**, οπότε δεν μπορείς να το αφαιρέσεις και το επόμενο `up` σκάει με «permission denied».
> Το `reset` το ανακτά μέσω προσωρινού container — γι' αυτό δεν είναι απλό `rm -rf`.

---

## Γρήγορη σύνοψη (cheat-sheet)

```bash
# ── T1 (control) — από ~/Desktop/OPEKEPE-HLF/deploy ──
./deploy/ctl up            # ΟΛΑ: μητρώα → Fabric → connectors → πύλες → πολιτική ΚΑΠ
./deploy/ctl status        # πίνακας πυλών
# (το «127.0.0.1 keycloak» στο /etc/hosts το προσθέτει μόνο του το βήμα platform)

# ── 🌐 Browser ──
# υπάλληλοι: http://localhost:8175..8180   (admin / <org>2026)
# αγρότης:   http://localhost:8181         (wallet-extension + ΑΦΜ/SECRET)
# monitoring (προαιρετικό, Φάση 1.5): Grafana :3000 (admin/admin) · Prometheus :9090

# ── T2 (logs) ──  ./deploy/ctl logs opekepe subsidy-cc
# ── T3 (queries) ── export env (§8.1) → peer chaincode query ... | python3 -m json.tool
```

## Troubleshooting (τα πιο συχνά)

| Σύμπτωμα | Λύση |
|---|---|
| Login υπαλλήλου αποτυγχάνει στον browser | Λείπει το `127.0.0.1 keycloak` από `/etc/hosts` (Φάση 0) |
| `up` → «permission denied» στο organizations | Σβήστηκε όλο το `organizations/` → docker το έφτιαξε ως root· δες Teardown |
| enroll 401 (αγρότης) | Λάθος/χρησιμοποιημένο SECRET — ελέγξτε το email στο Mailpit (:8025) |
| wallet «refusing to sign» | Το proposal δεν ταιριάζει με τον αγρότη (creator/fn/AFM) — trustless guard (σωστό) |
| `peer` → «failed to get default signer» | Δεν έτρεξες τα `export` env vars του §8.1 σε αυτό το terminal |
| Backend log «farmer gateway disabled» | Λείπει το farmers CA cert → `./deploy/ctl up identity` |
| Οι πληρωμές **δεν** ολοκληρώνονται μόνες τους | **By design** (default `OPEKEPE_BANK_MODE=manual`): πάτα «Εκτέλεση» στην Τράπεζα (8179), ή τρέξε με `OPEKEPE_BANK_MODE=auto` |
| Αίτηση υψηλής αξίας «κόλλησε» σε `ELIGIBILITY_ASSESSED` | **By design** (escalation): έγκρινέ την από «Εκκρεμότητες» ΟΠΕΚΕΠΕ (8175), ή τρέξε με `OPEKEPE_AUTO_APPROVE_ESCALATED=1` |
| Κουμπί έγκρισης → 409 «must be ELIGIBILITY_ASSESSED, got …» | Η αίτηση προχώρησε ήδη (π.χ. auto-approved) — σωστός state-guard, όχι σφάλμα |
| Κουμπί → 403 «insufficient role» | Ο χρήστης έχει μόνο ρόλο AUDITOR (read-only)· κάνε login ως `admin`/SUPERVISOR/OFFICER |
| Prometheus targets `DOWN` (:9090/targets) | Λείπει το `fabric-public` network — τρέξε πρώτα `./deploy/ctl up platform` |
| Εγγραφή αγρότη → **409 «already exists»** | Το ΑΦΜ έχει ήδη αίτηση/εγγραφή (π.χ. seeded farmer). **Δεν είναι bug** — σβήσε το row (Φάση 6.1) ή διάλεξε άλλο ΑΦΜ |
| Νέος γεωργός: δεν εμφανίζεται πεδίο πτυχίου | Το πεδίο είναι **μόνιμο** για `YOUNG` — αν λείπει, το portal είναι από παλιό image· ξαναχτίσε με `./deploy/ctl up portals` |
| Upload πτυχίου → **503** «not available» | Δεν σηκώθηκαν οι Kubo κόμβοι ή λείπει το `swarm.key` (`./deploy/ctl gen-env`) — έλεγξε με `docker ps \| grep ipfs` (πρέπει 2, healthy) |
| Taxisnet `:8182` δίνει **404** στο «/» | **Φυσιολογικό** — είναι OAuth proxy, όχι SPA· ο IdP ζει κάτω από `/oauth/*`. Ήταν 401· ο πίνακας πολιτικής διαδρομών απαντά πλέον 404 για ό,τι δεν είναι ταξινομημένο, που είναι ειλικρινέστερο |
| Σύνδεση αγρότη → **invalid redirect_uri** | Η allowlist του IdP δεν περιέχει το origin σου. Παράγεται από το `./deploy/ctl gen-env`· για δοκιμή από κινητό: `OAUTH_REDIRECT_URIS=http://<ip>:8181/register/callback ./deploy/gen/env.sh` (**προστίθεται**, δεν αντικαθιστά) |
| Έγκριση εγγραφής → «register-ca: connection refused» | Το `ca.farmers` δεν τρέχει. Είναι υπηρεσία **runtime**, όχι εργαλείο bootstrap: `./deploy/ctl up identity` |
| Backend logs στο boot: `subscribe … connection refused` | Φυσιολογικό race εκκίνησης — το backend σηκώνεται πριν προλάβει ο peer· λύνεται μόνο του σε ~3s με retry |
| `docker exec … ipfs swarm peers` κενό | Peering είναι on-demand (γίνεται στο 1ο upload)· τσέκαρε ίδιο swarm-key fingerprint στα logs των 2 κόμβων |
