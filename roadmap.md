# OPEKEPE-HLF — Roadmap Υλοποίησης

> Status ανά Plan. Λεπτομέρειες: [memory.md](memory.md) + [docs/](docs/). Ενημ. 2026-07-12.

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
| 10 | Production Infra (Tailscale/Headscale, per-VM compose) | ✅ DONE |
| — | Unified `deploy/` tree (dev+prod ως modes) | ✅ DONE — LIVE single-host |
| — | Keycloak SSO (dev, seeded staff, JWT verify) | ✅ DONE |
| — | E2E flow proven (PAYMENT_COMPLETE στο ledger) | ✅ DONE |
| — | **Farmer authentication — FarmersMSP self-custody** | ✅ **DONE & live-verified** |
| — | **Wallet — real CSR + offline Fabric signing** | ✅ **DONE & live-verified** |

## 🔄 Σε εξέλιξη

| Βήμα | Περιγραφή | Status |
|---|---|---|
| **Εξωτερικά μητρώα → per-org Postgres** | Αντικατάσταση του compiled-in `mock.Dataset` με πραγματικές per-org βάσεις (`store` package + provisioning· data sovereignty). Λύνει το αδιέξοδο νέων αγροτών (`FARMER_NOT_IN_TAX_REGISTRY`). | 🔄 **AADE + Regional + ΛΠΙΣ + Bank DONE & live-verified**· μένει **μόνο το Ministry** (national reserve) |

## 🔜 Εκκρεμή (locked σειρά)

| # | Βήμα | Περιγραφή |
|---|---|---|
| 1 | **UI/UX + λειτουργικά κουμπιά** | «Τέρμα επαγγελματικά, αληθινά»: real logos/σημάνσεις, ΟΛΑ live (`VITE_MOCK_MODE=false`) |
| 2 | Keycloak σε prod | TLS/HTTPS + πραγματικά domains |
| 3 | Oracle VM: Nginx SSL + δημόσιο farmer-portal | `farmers.opekepe.gr`, Certbot, proxy → OPEKEPE backend |
| 4 | Plan 8 — Integration & Testing (formal) | 7 E2E σενάρια, τεκμηρίωση |
| 5 | Plan 9 — Demo Preparation | thesis prep, παρουσίαση |

## Σύνοψη

Το core σύστημα (chaincodes + backends + portals + wallet + self-custody) είναι **λειτουργικό και
αποδεδειγμένο live**. Απομένει κυρίως **polish (UI/UX)** και **production hardening** (Keycloak/Nginx/SSL,
δημόσιο portal), μαζί με την τυπική τεκμηρίωση της πτυχιακής.
