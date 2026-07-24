# OPEKEPE-HLF — Roadmap Υλοποίησης

> Status ανά Plan. Λεπτομέρειες: [memory.md](memory.md) + [docs/](docs/). Ενημ. 2026-07-24.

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

## 🔜 Εκκρεμή (locked σειρά)

| # | Βήμα | Περιγραφή |
|---|---|---|
| 1 | **UI/UX + λειτουργικά κουμπιά** | «Τέρμα επαγγελματικά, αληθινά»: custom θεσμικά badges/σημάνσεις (ΟΧΙ πραγματικά λογότυπα/σήματα υπαρκτών φορέων — πολιτική 2026-07-21, βλ. memory.md §12), μηδέν emoji, gov design-system ύφος, ΟΛΑ live (`VITE_MOCK_MODE=false`) |
| 2 | **Δίκτυο παραγωγής πολλαπλών hosts** — `deploy/infra/wg/` (v3, WireGuard-over-IPv6, σε εξέλιξη από τη συνεργάτιδα) | roaming IPv6 mesh, pull-model per-node setup· ΗΜΙΤΕΛΕΣ — λείπει το αντίστοιχο του `gen-mesh.sh` για IPv6 (μόνο `nodes.conf`+`setup-node.sh` υπάρχουν σήμερα) |
| 2α | **Production/mesh test-plan (9 κατηγορίες)** — ΜΟΛΙΣ ολοκληρωθεί το #2 | mesh connectivity· IPv6 roaming resilience· Fabric πάνω από πραγματικό WAN· soak test wifi-power-save/no-sleep fix· host firewall/segmentation audit (επέκταση `tests/security/pentest.sh`)· Oracle↔mesh segmentation· cross-distro validation· failure/partition self-healing· DNS/FQDN provisioning. Πλήρης λίστα: `tests/BUGS.md` item #17 |
| 3 | Keycloak σε prod | TLS/HTTPS + πραγματικά domains |
| 4 | Oracle VM: Nginx SSL + δημόσιο farmer-portal | `farmers.opekepe.gr`, Certbot, proxy → OPEKEPE backend |
| 5 | Plan 8 — Integration & Testing (formal) | 7 E2E σενάρια, τεκμηρίωση |
| 6 | Plan 9 — Demo Preparation | thesis prep, παρουσίαση |

## Σύνοψη

Το core σύστημα (chaincodes + backends + portals + wallet + self-custody) είναι **λειτουργικό και
αποδεδειγμένο live** — αλλά μόνο σε ΕΝΑ μηχάνημα (Docker bridge network). Απομένει κυρίως **polish
(UI/UX)**, το **πολλαπλών-hosts δίκτυο παραγωγής** (WireGuard-over-IPv6 mesh, βήμα 2 πάνω — ΗΜΙΤΕΛΕΣ),
το **production/mesh test-plan** που ξεκλειδώνει μόλις ολοκληρωθεί (βήμα 2α — 9 εντελώς νέες κατηγορίες
test που το σημερινό suite δεν αγγίζει καθόλου, βλ. `tests/BUGS.md` #17), και **production hardening**
(Keycloak/Nginx/SSL, δημόσιο portal), μαζί με την τυπική τεκμηρίωση της πτυχιακής.
