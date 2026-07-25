# OPEKEPE-HLF — Roadmap Υλοποίησης

> Status ανά Plan. Λεπτομέρειες: [memory.md](memory.md) + [docs/](docs/). Ενημ. 2026-07-25.

## ✅ Ολοκληρωμένα

| Plan | Τι | Status |
|---|---|---|
| 1 | Data Models (Go structs: farmer, entitlement, subsidy, policy) | ✅ DONE |
| 2 | Chaincode Skeleton (3 chaincodes, contract-api-go v2) | ✅ DONE |
| 3 | Fabric Network Config (SmartBFT, CAs, MSPs, PDC, genesis) | ✅ DONE |
| 4 | Entitlement Chaincode (6-step verification flow) | ✅ DONE |
| 4.5 | Policy Chaincode (ΚΑΠ κανόνες, KAP penalty) | ✅ DONE |
| 5 | Subsidy Chaincode (ΕΑΕ lifecycle → πληρωμή) | ✅ DONE |
| 6 | Backend Services (6 event-driven Go orgs) | ✅ DONE |
| 7 | Portals (6 org + farmer) + wallet-extension | ✅ DONE |
| 10 | Production Infra — per-VM compose | ✅ DONE |
| — | Unified `deploy/` tree (dev+prod ως modes) | ✅ DONE — LIVE single-host |
| — | Keycloak SSO (dev, seeded staff, JWT verify) | ✅ DONE |
| — | E2E flow proven (PAYMENT_COMPLETE στο ledger) | ✅ DONE |
| — | **Farmer authentication — FarmersMSP self-custody** | ✅ **DONE & live-verified** |
| — | **Farmer Registration & Auth** (Taxisnet OAuth, Mailpit, hybrid approval, PIN/WebAuthn) | ✅ **DONE** |
| — | **Wallet — real CSR + offline Fabric signing** | ✅ **DONE & live-verified** |
| — | **Εξωτερικά μητρώα → per-org Postgres** (5 βάσεις: AADE tax, Regional κτηματολόγιο, ΟΠΕΚΕΠΕ ΛΠΙΣ, Bank core-banking, Ministry εθνικό απόθεμα)· `store` package + provisioning· data sovereignty· **IBAN βγήκε από το `IssuePaymentOrder`** (η Τράπεζα το βρίσκει με ΑΦΜ) | ✅ **DONE & live-verified (και τα 5)** |
| — | **Prometheus + Grafana monitoring** (dev, Fabric layer μόνο: 6 peers + 4 orderers, δικό του compose project, hooked στο `run-stack.sh`) — βλ. memory.md κδ', RUNBOOK.md Φάση 1.5 | ✅ **DONE & live-verified** |
| — | **Gov Portal Reskin «Χαρτί & Μελάνι»** — και τα 6 org-portals (opekepe/aade/regional/ministry/bank/observer) + Taxisnet: deep institutional masthead (header+footer+sidebar caps), paper σώμα, per-org θεσμικό χρώμα ως accent, κεντρικό security-gateway login, **πραγματικά brand seals** ανά org + **vector σημαία ΕΕ**, **functionality byte-for-byte άθικτη**· observer de-slop + **πραγματικά exports** (CSV/JSON/XML/PDF με σφραγίδα ΕΕ ως letterhead/stamp). Φόρμουλα: `docs/11. GOV PORTAL RESKIN FORMULA.md` — βλ. memory.md **κε'** | ✅ **DONE & live-verified (E2E ανά org)** |
| — | **Real-time cross-portal sync — Server-Sent Events** (6 staff portals): νέο `/api/events` push stream ανά backend (in-memory `sse.Hub`, ίδιο OIDC auth), silent `queryClient.invalidateQueries()` στο frontend, **καμία νέα notification UI** (μόνο email προς αγρότη, όπως πριν)· κλείνει `tests/BUGS.md` item #19· farmer-portal άθικτο — βλ. memory.md **κστ'** | ✅ **DONE & live-verified** |

## 💭 Υπό συζήτηση (dev, ΟΧΙ κλειδωμένο)

| Θέμα | Περιγραφή | Status |
|---|---|---|
| **IPFS/Kubo diploma-gate** | **ΣΧΕΔΙΑΣΜΟΣ LOCKED (2026-07-25), υλοποίηση εκκρεμεί.** Private IPFS/Kubo **μόνο για το πτυχίο νέου γεωργού** (ο τίτλος ιδιοκτησίας απορρίφθηκε). **2 κόμβοι = OPEKEPE + Ministry** (όχι Observer· GDPR data-minimization). Gate στη φόρμα εγγραφής: `category==YOUNG` → υποχρεωτικό upload → `pending_review` ακόμα κι αν compliant → υπάλληλος ΟΠΕΚΕΠΕ βλέπει CID/PDF → Έγκριση → κλασική ροή (Mailpit). CID στο `registrations` DB, γράφεται on-chain (`Farmer.DegreeIPFS`) στην έγκριση. Feature flag `DIPLOMA_GATE_ENABLED`. PROFESSIONAL byte-identical. Πλήρεις αποφάσεις: memory.md § «ΚΛΕΙΔΩΜΕΝΕΣ ΑΠΟΦΑΣΕΙΣ» + auto-memories `ipfs_diploma_gate_decisions`, `ipfs_prod_deferred_after_mesh`. | ✅ design LOCKED · dev υλοποίηση εκκρεμεί |
| **Rollback point πριν το IPFS** | Το dev-σύστημα καταγράφηκε άρτιο/λειτουργικό στο commit `ae85c6e` πριν ξεκινήσει το IPFS work — σημείο ασφαλούς επιστροφής αν κάτι σπάσει. Λεπτομέρειες στο memory.md § «Σημείο επιστροφής». | 🔖 καταγεγραμμένο |

## 🔜 Εκκρεμή (locked σειρά)

| # | Βήμα | Περιγραφή |
|---|---|---|
| 1 | **UI/UX** | Org-portals: ✅ **DONE** — reskin «Χαρτί & Μελάνι» (βλ. Ολοκληρωμένα· η πολιτική «όχι πραγματικά χρώματα/λογότυπα» 2026-07-21 ανατράπηκε ρητά από τον χρήστη). Απομένει **προαιρετικό/on-hold**: aesthetic upgrade farmer-portal (§13/§14 memory.md) + σφραγίδα σε άλλα έγγραφα/emails (auto-memory `seals_in_documents_todo`). |
| 2 | **Δίκτυο παραγωγής πολλαπλών hosts** — `deploy/infra/wg/` (v3, WireGuard-over-IPv6, σε εξέλιξη από τη συνεργάτιδα) | roaming IPv6 mesh, pull-model per-node setup· ΗΜΙΤΕΛΕΣ — λείπει το αντίστοιχο του `gen-mesh.sh` για IPv6 (μόνο `nodes.conf`+`setup-node.sh` υπάρχουν σήμερα) |
| 2α | **Production/mesh test-plan (9 κατηγορίες)** — ΜΟΛΙΣ ολοκληρωθεί το #2 | mesh connectivity· IPv6 roaming resilience· Fabric πάνω από πραγματικό WAN· soak test wifi-power-save/no-sleep fix· host firewall/segmentation audit (επέκταση `tests/security/pentest.sh`)· Oracle↔mesh segmentation· cross-distro validation· failure/partition self-healing· DNS/FQDN provisioning. Πλήρης λίστα: `tests/BUGS.md` item #17 |
| 2β | **⚠️ IPFS/Kubo prod activation — ΜΟΝΟ ΜΕΤΑ το mesh (#2/#2α)** | Το diploma-gate IPFS/Kubo χτίζεται & τεστάρεται στο **dev τώρα**, gated στο dev overlay (το prod deploy δεν το αγγίζει). **Μετά** το mesh: ενεργοποίηση 2 κόμβων (OPEKEPE+Ministry, 2 μηχανήματα) που peer-άρουν πάνω από το mesh (:4001) — **config-only** (bootstrap peers + swarm.key + prod overlay), ο κώδικας είναι transport-agnostic. **ΝΑ ΜΗΝ ΞΕΧΑΣΤΕΙ.** Βλ. memory.md § PROD REMINDER + auto-memory `ipfs_prod_deferred_after_mesh`. |
| 3 | Keycloak σε prod | TLS/HTTPS + πραγματικά domains |
| 4 | Oracle VM: Nginx SSL + δημόσιο farmer-portal | `farmers.opekepe.gr`, Certbot, proxy → OPEKEPE backend |
| 5 | Plan 8 — Integration & Testing (formal) | 7 E2E σενάρια, τεκμηρίωση |
| 6 | Plan 9 — Demo Preparation | thesis prep, παρουσίαση |

## Σύνοψη

Το core σύστημα (chaincodes + backends + portals + wallet + self-custody) είναι **λειτουργικό και
αποδεδειγμένο live** — αλλά μόνο σε ΕΝΑ μηχάνημα (Docker bridge network). Το **UI/UX reskin των 6
org-portals + Taxisnet ολοκληρώθηκε** (2026-07-24/25, «Χαρτί & Μελάνι»). Απομένει κυρίως το
**πολλαπλών-hosts δίκτυο παραγωγής** (WireGuard-over-IPv6 mesh, βήμα 2 πάνω — ΗΜΙΤΕΛΕΣ),
το **production/mesh test-plan** που ξεκλειδώνει μόλις ολοκληρωθεί (βήμα 2α — 9 εντελώς νέες κατηγορίες
test που το σημερινό suite δεν αγγίζει καθόλου, βλ. `tests/BUGS.md` #17), και **production hardening**
(Keycloak/Nginx/SSL, δημόσιο portal), μαζί με την τυπική τεκμηρίωση της πτυχιακής.
