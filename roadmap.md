# OPEKEPE-HLF — Roadmap Υλοποίησης

> Status ανά Plan. Λεπτομέρειες: [memory.md](.notes/memory.md) + [docs/](docs/). Ενημ. 2026-07-28.

## ναι Ολοκληρωμένα

| Plan | Τι | Status |
|---|---|---|
| 1 | Data Models (Go structs: farmer, entitlement, subsidy, policy) | ναι DONE |
| 2 | Chaincode Skeleton (3 chaincodes, contract-api-go v2) | ναι DONE |
| 3 | Fabric Network Config (SmartBFT, CAs, MSPs, PDC, genesis) | ναι DONE |
| 4 | Entitlement Chaincode (6-step verification flow) | ναι DONE |
| 4.5 | Policy Chaincode (ΚΑΠ κανόνες, KAP penalty) | ναι DONE |
| 5 | Subsidy Chaincode (ΕΑΕ lifecycle → πληρωμή) | ναι DONE |
| 6 | Backend Services (6 event-driven Go orgs) | ναι DONE |
| 7 | Portals (6 org + farmer) + wallet-extension | ναι DONE |
| 10 | Production Infra — per-VM compose | ναι DONE |
| — | Unified `deploy/` tree (dev+prod ως modes) | ναι DONE — LIVE single-host |
| — | Keycloak SSO (dev, seeded staff, JWT verify) | ναι DONE |
| — | E2E flow proven (PAYMENT_COMPLETE στο ledger) | ναι DONE |
| — | **Farmer authentication — FarmersMSP self-custody** | ναι **DONE & live-verified** |
| — | **Farmer Registration & Auth** (Taxisnet OAuth, Mailpit, hybrid approval, PIN/WebAuthn) | ναι **DONE** |
| — | **Wallet — real CSR + offline Fabric signing** | ναι **DONE & live-verified** |
| — | **Εξωτερικά μητρώα → per-org Postgres** (5 βάσεις: AADE tax, Regional κτηματολόγιο, ΟΠΕΚΕΠΕ ΛΠΙΣ, Bank core-banking, Ministry εθνικό απόθεμα), `store` package + provisioning, data sovereignty, **IBAN βγήκε από το `IssuePaymentOrder`** (η Τράπεζα το βρίσκει με ΑΦΜ) | ναι **DONE & live-verified (και τα 5)** |
| — | **Prometheus + Grafana monitoring** (dev, Fabric layer μόνο: 6 peers + 4 orderers, δικό του compose project, hooked στο `run-stack.sh`) — βλ. memory.md κδ', RUNBOOK.md Φάση 1.5 | ναι **DONE & live-verified** |
| — | **Gov Portal Reskin «Χαρτί & Μελάνι»** — και τα 6 org-portals (opekepe/aade/regional/ministry/bank/observer) + Taxisnet: deep institutional masthead (header+footer+sidebar caps), paper σώμα, per-org θεσμικό χρώμα ως accent, κεντρικό security-gateway login, **πραγματικά brand seals** ανά org + **vector σημαία ΕΕ**, **functionality byte-for-byte άθικτη**, observer de-slop + **πραγματικά exports** (CSV/JSON/XML/PDF με σφραγίδα ΕΕ ως letterhead/stamp). Φόρμουλα: βλ. memory.md **κε'** | ναι **DONE & live-verified (E2E ανά org)** |
| — | **Real-time cross-portal sync — Server-Sent Events** (6 staff portals): νέο `/api/events` push stream ανά backend (in-memory `sse.Hub`, ίδιο OIDC auth), silent `queryClient.invalidateQueries()` στο frontend, **καμία νέα notification UI** (μόνο email προς αγρότη, όπως πριν), κλείνει `tests/BUGS.md` item #19, farmer-portal άθικτο — βλ. memory.md **κστ'** | ναι **DONE & live-verified** |
| — | **IPFS/Kubo diploma-gate** (ιδιωτικό Kubo, 2 κόμβοι OPEKEPE+Ministry, CID → `Farmer.DegreeIPFS`), το feature flag **αφαιρέθηκε** — κάθε YOUNG υποχρεωτικά ανεβάζει πτυχίο, **μόνιμος κανόνας** και η **μόνη** πύλη εγγραφής, `docs/10` — commits `a1763f3`/`fe13f44`/`faaa5ef` | ναι **DONE & live-verified (dev)** |
| — | **Έλεγχοι επιλεξιμότητας & δυναμικά «γιατί»** — πύλη ηλικίας YOUNG ≤40, ενεργή ασφάλιση (ΕΦΚΑ/ΟΓΑ), αυστηρός έλεγχος συμβατότητας προγράμματος–αγροτεμαχίου (ασύμβατο καθεστώς **αφαιρείται** = μερική έγκριση), per-status αιτιολογία απόρριψης σε ΟΛΕΣ τις ροές (`rejection.ts` + read-only chaincode enrichment) — βλ. memory.md σύνοψη **26/07** | ναι **DONE & live-verified** |
| — | **Πληρωμές & καμπάνιες** — πλήρη στοιχεία στην εντολή πληρωμής (ποσό/δικαιούχος/IBAN) + ακαριαία ανανέωση στο κλείσιμο καμπάνιας, **deadline-gating ΕΑΕ** (καμία επαλήθευση/έγκριση/πληρωμή όσο η περίοδος είναι ανοικτή, sweep-on-close), **μία ενεργή ΕΑΕ ανά αγρότη/έτος** (κλείνει τον διαμοιρασμό δήλωσης για αποφυγή κλιμακίου ποινής) — commits `b8d8a3f`/`3df2742`/`d6b5473` | ναι **DONE & live-verified** |
| — | **Εγγραφή αγρότη — άρση μόνιμων αποκλεισμών** (ΛΠ-05): η απόρριψη έπαψε να είναι ισόβια (μερικό ευρετήριο αντί `UNIQUE(afm)`), ο έλεγχος φορολογικής/ασφαλιστικής ενημερότητας **μετακόμισε στην επαλήθευση δικαιωμάτων** (περιοδική κατάσταση, όχι μόνιμο χαρακτηριστικό) — commits `02216a3`/`937a498`/`82002c4` | ναι **DONE & user-verified** |
| — | **Επεξεργασία ΕΑΕ — ήταν σπασμένη εξαρχής**: το πορτοφόλι αρνιόταν να υπογράψει πρόταση χωρίς `farmerId` στο φορτίο, + δήμος/κατηγορία γης on-chain και αυτόματα από το μητρώο, + ο ψεύτικος wallet των E2E σταμάτησε να υπογράφει τυφλά και τα subsidy specs έπαψαν να είναι σιωπηλά idempotent — commit `be8cd73`, βλ. memory.md **κζ'** | ναι **DONE & user-verified** |
| — | **Δοκιμές: clean-seed + seed-robust** — `seed-all` κάνει TRUNCATE (μηδέν υπολείμματα), τα specs επιλέγουν πολίτες ανά use-case αντί για hardcoded ΑΦΜ, per-scenario browser verification, οδηγός χειροκίνητου ελέγχου `docs/11` | ναι **DONE** |

## Μητρώο προβλημάτων λογικής (ΛΠ)

Ξεχωριστό μητρώο για **σχεδιαστικά κενά, ΟΧΙ bugs**: ο κώδικας κάνει ακριβώς ό,τι γράφτηκε, αλλά η
προδιαγραφή είχε τρύπα. Το `tests/BUGS.md` μένει για ό,τι όντως σπάει. (Το πλήρες μητρώο ζούσε στο
`docs/14. LOGIC ISSUES REGISTER.md`, 14 εγγραφές, διαγράφηκε — έμεινε μόνο η παρακάτω σύνοψη.)

| # | Θέμα | Status |
|---|---|---|
| ΛΠ-01 | Ο τίτλος σπουδών δεν συνδέεται με τον κάτοχό του |  ανοιχτό — **απόφαση εκκρεμεί, ΜΗΝ υλοποιηθεί χωρίς έγκριση** |
| ΛΠ-02 | Το όριο των 90 ha ισχύει στα χρήματα αλλά όχι στα δικαιώματα |  ανοιχτό — αλλαγή πολιτικής, όχι κώδικα |
| ΛΠ-03 | Η ανάλυση ανά καθεστώς δεν δείχνει ποτέ CIS-YF |  ανοιχτό |
| ΛΠ-04 | Η προσαύξηση νέου γεωργού δεν λήγει ποτέ (λείπει δεδομένο) |  ανοιχτό |
| ΛΠ-05 | Η απόρριψη εγγραφής ήταν ισόβιος αποκλεισμός |  λύθηκε 27/07 |
| ΛΠ-06 | Κανένα καθεστώς πέρα από τη βασική ενίσχυση δεν προσθέτει χρήματα |  ανοιχτό — 20/20 αξιολογήσεις on-chain |
| ΛΠ-07 | Η τροποποίηση αίτησης εμφανίζεται ως δεύτερη υποβολή |  ανοιχτό |

## Υπό συζήτηση (dev, ΟΧΙ κλειδωμένο)

| Θέμα | Περιγραφή | Status |
|---|---|---|
| **IPFS/Kubo diploma-gate** | **ΥΛΟΠΟΙΗΘΗΚΕ 2026-07-26** (βλ. Ολοκληρωμένα). Private IPFS/Kubo **μόνο για το πτυχίο νέου γεωργού** (ο τίτλος ιδιοκτησίας απορρίφθηκε). **2 κόμβοι = OPEKEPE + Ministry** (όχι Observer, GDPR data-minimization). Gate στη φόρμα εγγραφής: `category==YOUNG` → υποχρεωτικό upload → `pending_review` ακόμα κι αν compliant → υπάλληλος ΟΠΕΚΕΠΕ βλέπει CID/PDF → Έγκριση → κλασική ροή (Mailpit). CID στο `registrations` DB, γράφεται on-chain (`Farmer.DegreeIPFS`) στην έγκριση. **Το flag `DIPLOMA_GATE_ENABLED` αφαιρέθηκε — ο κανόνας είναι μόνιμος** (`fe13f44`), άρα **κάθε YOUNG seed απαιτεί `degreeIpfs`**. PROFESSIONAL byte-identical. Πλήρεις αποφάσεις: memory.md § «ΚΛΕΙΔΩΜΕΝΕΣ ΑΠΟΦΑΣΕΙΣ» + `docs/10`. **PROD: μόνο μετά το mesh — βλ. #2β.** | ναι **DONE (dev)**, prod gated στο mesh |
| **Rollback point πριν το IPFS** | Το dev-σύστημα καταγράφηκε άρτιο/λειτουργικό στο commit `ae85c6e` πριν ξεκινήσει το IPFS work — σημείο ασφαλούς επιστροφής αν κάτι σπάσει. Λεπτομέρειες στο memory.md § «Σημείο επιστροφής». |  καταγεγραμμένο |

## Εκκρεμή (locked σειρά)

| # | Βήμα | Περιγραφή |
|---|---|---|
| 1 | **UI/UX** | Org-portals: ναι **DONE** — reskin «Χαρτί & Μελάνι» (βλ. Ολοκληρωμένα, η πολιτική «όχι πραγματικά χρώματα/λογότυπα» 2026-07-21 ανατράπηκε ρητά από τον χρήστη). Απομένει **προαιρετικό/on-hold**: aesthetic upgrade farmer-portal (§13/§14 memory.md) + σφραγίδα σε άλλα έγγραφα/emails (auto-memory `seals_in_documents_todo`). |
| 2 | **Δίκτυο παραγωγής πολλαπλών hosts** — `deploy/infra/wg/` (v3, WireGuard-over-IPv6) | ναι **DONE** — self-deployable pull-model mesh (`setup-node`/`collect-endpoint`/`join-mesh`/`check-underlay`/`mesh-status`). **Live 6/6 κόμβοι** (2026-08-03), 2 COSMOTE WAN, IPv6 hole-punch, χωρίς relay/DNS/port-forward. Cross-distro (Arch/Debian/Mint/Ubuntu). Ο παλιός v2 `infra/wireguard/` (DuckDNS) + το κεντρικό `ship/build-and-ship.sh` **αφαιρέθηκαν** (self-deployable, όχι SSH-push). |
| 2γ | **Fabric layer self-deployable πάνω από το mesh** — `deploy/org/{org.sh,exchange.sh,doctor.sh}` | ναι **DONE & live (2026-08-08)** — κανάλι `subsidychannel` με **7 MSP, SmartBFT, 4/4 consenters, 6/6 orgs joined**, και **τα 3 chaincodes committed (seq 1)**, σε έξι φυσικά μηχανήματα / δύο σπίτια / τέσσερις διανομές. Ό,τι έκανε το διαγραμμένο `build-and-ship.sh` κεντρικά με SSH, το κάνει τώρα κάθε μηχάνημα μόνο του, τα **δημόσια** artifacts περνούν από bulletin board στον orchestrator (nginx+DAV, `10.10.0.10:8800`, mesh-only). Chaincode **χωρίς Go toolchain** (build μέσα στο Docker). Νέα εργαλεία: `./org.sh cc-status` (installed vs approved vs committed) και `sudo ./doctor.sh` (σε ποιο στρώμα έσπασε). Οδηγοί: `docs/19` (runbook), `docs/20` (per-org code isolation με sparse-checkout). |
| 2α | **Production/mesh test-plan (9 κατηγορίες)** — ΜΟΛΙΣ ολοκληρωθεί το #2γ | mesh connectivity, IPv6 roaming resilience, Fabric πάνω από πραγματικό WAN, soak test wifi-power-save/no-sleep fix, host firewall/segmentation audit (επέκταση `tests/security/pentest.sh`), Oracle↔mesh segmentation, cross-distro validation, failure/partition self-healing, DNS/FQDN provisioning. Πλήρης λίστα: `tests/BUGS.md` item #17 |
| 2β | **Προσοχή: IPFS/Kubo prod activation — ΜΟΝΟ ΜΕΤΑ το mesh (#2/#2α)** | Το diploma-gate IPFS/Kubo χτίζεται & τεστάρεται στο **dev τώρα**, gated στο dev overlay (το prod deploy δεν το αγγίζει). **Μετά** το mesh: ενεργοποίηση 2 κόμβων (OPEKEPE+Ministry, 2 μηχανήματα) που peer-άρουν πάνω από το mesh (:4001) — **config-only** (bootstrap peers + swarm.key + prod overlay), ο κώδικας είναι transport-agnostic. **ΝΑ ΜΗΝ ΞΕΧΑΣΤΕΙ.** Βλ. memory.md § PROD REMINDER + auto-memory `ipfs_prod_deferred_after_mesh`. |
| 3 | Keycloak σε prod | TLS/HTTPS + πραγματικά domains |
| 4 | Oracle VM: Nginx SSL + δημόσιο farmer-portal | **Έτοιμο προς εκτέλεση** — `deploy/infra/oracle/` ξαναγράφτηκε self-deployable (`setup-nginx-ssl.sh`, `harden-oracle.sh`, `build-portal.sh`, το SSH-push `deploy-portal.sh` αφαιρέθηκε). Ο Oracle μπαίνει ως **satellite** (`SAT` στο `wg/nodes.conf`, overlay `10.10.0.80`) με segmentation σε 3 στρώματα: crypto-routing μόνο προς opekepe+aade, `satellite-guard.sh` (nftables, μία θύρα ανά host), κανένα Fabric FQDN. Proxy `/api/farmer/` **allowlist** (όχι `/api/`) + `/taxisnet/` για το OAuth redirect. **DNS: δηλώνεται domain που ελέγχουμε — το `farmers.opekepe.gr` αφαιρέθηκε ως default** (πραγματικό domain φορέα, το Let's Encrypt απαιτεί απόδειξη ελέγχου). Απομένει: DNS + εκτέλεση. Οδηγός: `deploy/infra/oracle/README.md` |
| 5 | Plan 8 — Integration & Testing (formal) | 7 E2E σενάρια, τεκμηρίωση |
| 6 | Plan 9 — Demo Preparation | thesis prep, παρουσίαση |

## Σύνοψη

**2026-08-08: το δίκτυο παραγωγής είναι ζωντανό.** Το `subsidychannel` τρέχει σε **έξι φυσικά
ξεχωριστά μηχανήματα, σε δύο σπίτια**, πάνω από WireGuard-over-IPv6, με SmartBFT consensus (4
consenters) και τα τρία chaincodes committed. Δεν είναι πια προσομοίωση σε ένα host.

Το core σύστημα (chaincodes + backends + portals + wallet + self-custody) είναι **λειτουργικό και
αποδεδειγμένο live** — αρχικά σε ΕΝΑ μηχάνημα (Docker bridge), πλέον και distributed. Το **UI/UX reskin των 6
org-portals + Taxisnet ολοκληρώθηκε** (2026-07-24/25, «Χαρτί & Μελάνι»). Απομένει κυρίως το
**πολλαπλών-hosts δίκτυο παραγωγής** (WireGuard-over-IPv6 mesh, βήμα 2 πάνω — ΗΜΙΤΕΛΕΣ),
το **production/mesh test-plan** που ξεκλειδώνει μόλις ολοκληρωθεί (βήμα 2α — 9 εντελώς νέες κατηγορίες
test που το σημερινό suite δεν αγγίζει καθόλου, βλ. `tests/BUGS.md` #17), και **production hardening**
(Keycloak/Nginx/SSL, δημόσιο portal), μαζί με την τυπική τεκμηρίωση της πτυχιακής.
