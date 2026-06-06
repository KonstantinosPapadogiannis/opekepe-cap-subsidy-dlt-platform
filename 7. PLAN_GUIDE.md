# Plan 7 — Οδηγός dApp & Wallet Extension

> **ΟΠΕΚΕΠΕ ΚΑΠ Blockchain System** — Σύστημα Διαχείρισης Αγροτικών Επιδοτήσεων  
> React 19 · TypeScript · Vite 8 · Tailwind CSS v4 · Chrome Extension MV3

---

## Πίνακας Περιεχομένων

1. [Δομή Αρχείων](#1-δομή-αρχείων)
2. [Πρώτη Εκκίνηση dApp](#2-πρώτη-εκκίνηση-dapp)
3. [Portals — Διευθύνσεις & Χρήση](#3-portals--διευθύνσεις--χρήση)
4. [Mock Mode vs Real Backend](#4-mock-mode-vs-real-backend)
5. [Πώς Λειτουργεί το Wallet](#5-πώς-λειτουργεί-το-wallet)
6. [Εγκατάσταση Chrome Extension](#6-εγκατάσταση-chrome-extension)
7. [Testing — Βήμα προς Βήμα](#7-testing--βήμα-προς-βήμα)
8. [Μεταβλητές Περιβάλλοντος](#8-μεταβλητές-περιβάλλοντος)
9. [Συχνά Προβλήματα](#9-συχνά-προβλήματα)

---

## 1. Δομή Αρχείων

```
OPEKEPE-HLF/
├── dapp/                          ← React application (Plan 7)
│   ├── package.json               ← dependencies (React, Vite, Tailwind, lucide-react)
│   ├── vite.config.ts             ← Vite + Tailwind plugin config
│   ├── index.html                 ← entry HTML (lang=el, Inter font)
│   ├── .env.local                 ← ΔΗΜΙΟΥΡΓΗΣΕ ΤΟ (δες §8)
│   └── src/
│       ├── main.tsx               ← ReactDOM root, QueryClient, BrowserRouter
│       ├── App.tsx                ← Route definitions (8 routes)
│       ├── index.css              ← Tailwind v4 + CSS variables per org
│       ├── types/
│       │   └── index.ts           ← TypeScript interfaces (Farmer, Application, Payment…)
│       ├── theme/
│       │   └── orgs.ts            ← ORG_CONFIGS: χρώματα, ονόματα, nav items, API base
│       ├── api/
│       │   ├── client.ts          ← Axios instance (base URL, interceptors)
│       │   ├── farmer.ts          ← React Query hooks για farmer portal
│       │   ├── admin.ts           ← React Query hooks για admin portal
│       │   └── mockData.ts        ← Mock δεδομένα για 7 test farmers (MOCK_MODE)
│       ├── store/
│       │   └── auth.ts            ← Zustand store (farmerId, cert, isEnrolled)
│       ├── hooks/
│       │   ├── useWallet.ts       ← Wallet hook (extension + software fallback)
│       │   └── useOrg.ts          ← Current org context hook
│       ├── components/
│       │   ├── logos/
│       │   │   └── OrgLogo.tsx    ← SVG logos για τους 7 οργανισμούς
│       │   ├── ui/                ← Button, Card, Badge, Table, Input, Modal, Spinner, Alert, Stat
│       │   ├── layout/
│       │   │   └── OrgLayout.tsx  ← Sidebar + Navbar layout με org branding
│       │   └── shared/
│       │       ├── StatusBadge.tsx ← Greek status labels με χρωματική κωδικοποίηση
│       │       └── Timeline.tsx   ← Blockchain event timeline (tx hashes, events)
│       └── pages/
│           ├── Landing.tsx        ← Κεντρική σελίδα επιλογής portal
│           ├── farmer/            ← Farmer Portal (4 σελίδες)
│           ├── admin/             ← OPEKEPE Admin Portal (2 σελίδες)
│           ├── aade/              ← ΑΑΔΕ Portal
│           ├── regional/          ← Περιφέρεια Portal
│           ├── ministry/          ← Υπουργείο Portal
│           ├── bank/              ← Τράπεζα Portal
│           └── observer/          ← EU Observer Portal
│
└── wallet-extension/              ← Chrome Extension MV3 (Plan 7 — Wallet)
    ├── manifest.json              ← MV3 manifest
    ├── background.js              ← Service Worker (κρυπτογραφικές λειτουργίες)
    ├── content.js                 ← Bridge: dApp window ↔ extension background
    ├── popup.html                 ← Extension popup UI
    ├── popup.css                  ← OPEKEPE green styling
    └── src/
        ├── crypto.js              ← Web Crypto API (ECDSA P-256, sign, exportKey)
        └── storage.js             ← IndexedDB (αποθήκευση non-extractable CryptoKey)
```

---

## 2. Πρώτη Εκκίνηση dApp

### Βήμα 1 — Εγκατάσταση Dependencies

```bash
cd dapp
npm install
```

Εγκαθιστά:
- `react`, `react-dom`, `react-router-dom` v7
- `@tanstack/react-query` v5
- `zustand` v5
- `axios`
- `lucide-react` (icons)
- `clsx` + `tailwind-merge` (class utilities)
- `tailwindcss` v4 + `@tailwindcss/vite` (build-time)

### Βήμα 2 — Δημιουργία .env.local

```bash
# Για demo χωρίς backend (mock data):
echo "VITE_MOCK_MODE=true" > .env.local

# Για σύνδεση με real backends:
# VITE_MOCK_MODE=false
# VITE_OPEKEPE_API=http://localhost:8080
# VITE_AADE_API=http://localhost:8081
# VITE_REGIONAL_API=http://localhost:8082
# VITE_MINISTRY_API=http://localhost:8083
# VITE_BANK_API=http://localhost:8084
```

### Βήμα 3 — Εκκίνηση Dev Server

```bash
npm run dev
```

Το dApp τρέχει στο: **http://localhost:5173**

### Βήμα 4 — Production Build

```bash
npm run build       # δημιουργεί dapp/dist/
npm run preview     # preview του production build στο localhost:4173
```

---

## 3. Portals — Διευθύνσεις & Χρήση

Αφού ανοίξεις το `http://localhost:5173`, βλέπεις την **Landing Page** με 7 κάρτες — μία για κάθε org.

| URL | Portal | Org | Κύρια Χρώμα | Τι Δείχνει |
|---|---|---|---|---|
| `http://localhost:5173/` | Landing | — | Σκούρο πράσινο | Επιλογή portal |
| `http://localhost:5173/farmer` | Farmer Portal | Αγρότης | `#33691E` | Dashboard αγρότη |
| `http://localhost:5173/farmer/enroll` | Enrollment | Αγρότης | `#33691E` | Wizard εγγραφής wallet |
| `http://localhost:5173/farmer/apply` | ΕΑΕ Αίτηση | Αγρότης | `#33691E` | Φόρμα υποβολής επιδότησης |
| `http://localhost:5173/farmer/applications/:id` | Status | Αγρότης | `#33691E` | Λεπτομέρειες αίτησης |
| `http://localhost:5173/admin` | OPEKEPE Admin | ΟΠΕΚΕΠΕ | `#2E7D32` | Overview, escalations |
| `http://localhost:5173/admin/farmers/:id` | Farmer Detail | ΟΠΕΚΕΠΕ | `#2E7D32` | Προφίλ αγρότη on-chain |
| `http://localhost:5173/aade` | ΑΑΔΕ Portal | ΑΑΔΕ | `#1565C0` | Φορολογικές επαληθεύσεις |
| `http://localhost:5173/regional` | Περιφέρεια | Περιφέρεια | `#00695C` | Land validations |
| `http://localhost:5173/ministry` | Υπουργείο | ΥΠ.Α.Α.Τ. | `#4A148C` | Εθνική κατανομή, escalations |
| `http://localhost:5173/bank` | Τράπεζα | ΕΤΕ | `#0D47A1` | Εντολές πληρωμής |
| `http://localhost:5173/observer` | EU Observer | Ε.Ε. | `#003399` | Read-only audit |

### Sidebar Navigation (κάθε portal)

Κάθε portal έχει αριστερά sidebar με nav items ανάλογα με τον ρόλο:

**Farmer Portal** sidebar:
- Αρχική (dashboard)
- Αιτήσεις ΕΑΕ
- Δικαιώματα ΚΑΠ
- Εγγραφή Wallet

**OPEKEPE Admin** sidebar:
- Επισκόπηση
- Αγρότες
- Αιτήσεις
- Escalations

**ΑΑΔΕ Portal** sidebar:
- Dashboard
- Επαλήθευση Δικαιωμάτων
- Επαλήθευση ΕΑΕ
- Ιστορικό

---

## 4. Mock Mode vs Real Backend

### Mock Mode (`VITE_MOCK_MODE=true`)

Όλα τα React Query hooks επιστρέφουν **hardcoded δεδομένα** από το `src/api/mockData.ts` — **δεν χρειάζεται κανένα backend να τρέχει**.

**7 Mock Farmers:**

| ID | Όνομα | ΑΦΜ | Κατηγορία | Σενάριο |
|---|---|---|---|---|
| FARMER-001 | Γεώργιος Παπαδόπουλος | 123456789 | PROFESSIONAL | Happy path — εγκεκριμένος |
| FARMER-002 | Μαρία Κωνσταντίνου | 987654321 | YOUNG | Bonus +25% νέος αγρότης |
| FARMER-003 | Νίκος Αλεξίου | 456123789 | PROFESSIONAL | Penalty 15% διαφορά εκταρίων |
| FARMER-004 | Σοφία Χαλκιά | 321654987 | YOUNG | Βιολογική καλλιέργεια |
| FARMER-005 | Αντώνης Μαυρίδης | 789456123 | PROFESSIONAL | Αποτυχία φορολογικής επαλήθευσης |
| FARMER-006 | Ελένη Βλαχάκη | 654789321 | PROFESSIONAL | Escalation → Υπουργείο |
| FARMER-007 | Κώστας Παναγιώτου | 147258369 | PROFESSIONAL | Αποτυχία πληρωμής → retry |

### Real Backend Mode (`VITE_MOCK_MODE=false`)

Τα hooks κάνουν **πραγματικά HTTP calls** στα Go backends:
- OPEKEPE backend → `http://localhost:8080`
- AADE backend → `http://localhost:8081`
- Regional backend → `http://localhost:8082`
- Ministry backend → `http://localhost:8083`
- Bank backend → `http://localhost:8084`

Πρέπει να τρέχουν οι backends και το Fabric network:
```bash
# Από το project root:
cd network && ./scripts/network.sh up
cd backends && ./run-backends.sh
```

---

## 5. Πώς Λειτουργεί το Wallet

Το wallet σύστημα έχει **δύο λειτουργίες**:

### Λειτουργία A — Chrome Extension (Παραγωγή)

```
┌─────────────┐   window.postMessage   ┌─────────────────┐   chrome.runtime   ┌──────────────┐
│  dApp       │ ──────────────────────▶│ content.js      │ ─────────────────▶│ background.js│
│ (React)     │                        │ (Bridge script) │                    │ (Service SW) │
│             │ ◀──────────────────────│                 │ ◀─────────────────│              │
└─────────────┘   OPEKEPE_*_RESPONSE   └─────────────────┘                   └──────────────┘
                                                                                     │
                                                                                     ▼
                                                                              ┌──────────────┐
                                                                              │  IndexedDB   │
                                                                              │ (CryptoKey — │
                                                                              │ non-extract.)│
                                                                              └──────────────┘
```

**Ροή Enrollment (Extension mode):**
1. Αγρότης ανοίγει `/farmer/enroll` → εισάγει `enrollmentSecret`
2. dApp κάνει `window.postMessage({ type: 'OPEKEPE_ENROLL', payload: { farmerId, enrollmentSecret } })`
3. `content.js` παραλαμβάνει → προωθεί στο `background.js` ως `GENERATE_KEYPAIR`
4. `background.js` εκτελεί `crypto.subtle.generateKey(ECDSA-P256, non-extractable)`
5. Αποθηκεύει το `CryptoKey` pair στο **IndexedDB** (private key **δεν φεύγει ποτέ**)
6. Επιστρέφει το `publicKeyPEM` στο dApp
7. dApp στέλνει `publicKeyPEM + enrollmentSecret` στο OPEKEPE backend (`POST /api/enroll`)
8. Backend κάνει `ca.enroll(enrollmentSecret, publicKeyPEM)` → OPEKEPE Fabric CA → X.509 cert
9. dApp στέλνει cert πίσω στο extension: `OPEKEPE_STORE_CERT`
10. Extension αποθηκεύει cert στο `chrome.storage.local`

**Ροή Signing (Extension mode):**
1. Αγρότης πατά "Υποβολή Αίτησης"
2. dApp δημιουργεί proposal payload
3. `window.postMessage({ type: 'OPEKEPE_SIGN', payload: { data: proposalJSON } })`
4. Extension παίρνει private key από IndexedDB
5. `crypto.subtle.sign(ECDSA-SHA-256, privateKey, payload)` → signature
6. Επιστρέφει **μόνο** την υπογραφή — το private key **δεν φεύγει ποτέ** από την extension

### Λειτουργία B — Software Wallet (Demo Mode)

Όταν το Chrome Extension **δεν είναι εγκατεστημένο**, το `useWallet` hook αυτόματα χρησιμοποιεί **software wallet**:

1. Δημιουργεί key pair στο **browser** με `crypto.subtle.generateKey`
2. Αποθηκεύει το private key ως **JWK στο localStorage** (για demo — ΟΧΙ για παραγωγή)
3. Αποθηκεύει mock cert στο `localStorage`
4. Signing γίνεται απευθείας στο browser

> ⚠️ **Software wallet** = demo only. Το private key αποθηκεύεται ως extractable JWK. Σε παραγωγή ΠΑΝΤΑ extension.

### Detection Extension vs Software

```typescript
// src/hooks/useWallet.ts
function detectExtension(): boolean {
  return typeof window.opekepeWallet !== 'undefined'
  // content.js sets: window.opekepeWallet = { version: '1.0.0' }
}
```

Το `content.js` γράφει `window.opekepeWallet` αμέσως μετά το load — αν υπάρχει → extension mode.

---

## 6. Εγκατάσταση Chrome Extension

### Βήμα 1 — Άνοιξε τον Chrome Extension Manager

```
chrome://extensions/
```

ή στο Chrome menu → Extensions → Manage Extensions.

### Βήμα 2 — Ενεργοποίησε Developer Mode

Toggle **"Developer mode"** πάνω δεξιά.

### Βήμα 3 — Load Unpacked

Κάνε κλικ **"Load unpacked"** → επέλεξε τον φάκελο:

```
/home/papadooo/Desktop/OPEKEPE-HLF/wallet-extension/
```

### Βήμα 4 — Επαλήθευση

Θα εμφανιστεί η extension: **"ΟΠΕΚΕΠΕ Wallet — ΚΑΠ Επιδοτήσεις"**

Κάνε κλικ στο icon → βλέπεις το popup:
- Αν δεν έχεις κάνει enrollment: "Wallet δεν έχει ρυθμιστεί"
- Μετά το enrollment: όνομα αγρότη, MSP identity, cert expiry

### Βήμα 5 — Επαλήθευση Detection στο dApp

Άνοιξε `http://localhost:5173/farmer` → η σελίδα θα πρέπει να δείχνει **"Extension: Εγκατεστημένο"** badge (πράσινο) στη φόρμα enrollment.

> **Σημείωση για εικονίδια extension:** Τα `icon48.png` και `icon128.png` δεν υπάρχουν ακόμα. Η extension λειτουργεί κανονικά — ο Chrome απλά δείχνει default εικονίδιο. Για demo: χρησιμοποίησε οποιαδήποτε PNG εικόνα και μετονόμασέ τη.

---

## 7. Testing — Βήμα προς Βήμα

### Σενάριο 1: Demo χωρίς backend (Mock Mode)

```bash
cd dapp
echo "VITE_MOCK_MODE=true" > .env.local
npm run dev
```

Άνοιξε `http://localhost:5173`:

**1. Landing Page**
- Βλέπεις 7 org cards με logos, ελληνικά ονόματα, χρώματα
- Πάτα "Είσοδος" σε οποιοδήποτε portal

**2. Farmer Portal** (`/farmer`)
- Dashboard με mock stats (7 αγρότες, entitlements, applications)
- Χωρίς enrollment: εμφανίζεται prompt "Ρύθμιση Wallet"

**3. Farmer Enrollment** (`/farmer/enroll`)
- Step 1: Πληροφορίες extension install
- Step 2: Εισάγεις οποιοδήποτε string ως "Enrollment Secret" (π.χ. `demo-secret-123`)
- Step 3: Εισάγεις Farmer ID (π.χ. `FARMER-001`)
- Πατάς "Εγγραφή" → αν δεν έχεις extension: software wallet demo
- Βλέπεις "Wallet Ρυθμίστηκε Επιτυχώς" με cert details

**4. ΕΑΕ Φόρμα** (`/farmer/apply`)
- Φόρμα με αγροτεμάχια, schemes ΚΑΠ
- Submit → mock mode επιτρέπει τη ροή χωρίς backend

**5. Application Status** (`/farmer/applications/APP-001`)
- Λεπτομερής view με validation steps, eligibility, approval, payment
- Blockchain timeline με mock tx hashes

**6. OPEKEPE Admin** (`/admin`)
- Stats: 7 farmers, 7 applications, 2 escalations
- Table με όλες τις αιτήσεις + status badges

**7. ΑΑΔΕ Portal** (`/aade`)
- Pending tax validations (mock: 3 εκκρεμείς)
- Table με farmers + φορολογική κατάσταση

**8. Περιφέρεια Portal** (`/regional`)
- Land validation queue
- Parcel details (mock εκτάρια, κατηγορίες)

**9. Υπουργείο Portal** (`/ministry`)
- National reserve stats
- Escalation queue (mock: 1 αίτηση >€200k)

**10. Τράπεζα Portal** (`/bank`)
- Payment orders queue
- IBAN masked (GR46****...695)
- Totals: completed/pending/failed

**11. EU Observer** (`/observer`)
- Full audit table (read-only)
- Blockchain transactions log
- EU blue/gold branding
- Warning banner "Πρόσβαση μόνο ανάγνωσης"

---

### Σενάριο 2: Real Backend (Full Integration)

**Προαπαιτούμενα:**
```bash
# Terminal 1 — Fabric Network
cd network && ./scripts/network.sh up
./scripts/network.sh createChannel
./scripts/network.sh deployCC

# Terminal 2 — Seed Data
./scripts/seed-backends.sh policy
./scripts/seed-backends.sh farmers
./scripts/seed-backends.sh entitlements

# Terminal 3 — Backends
cd backends && ./run-backends.sh

# Terminal 4 — dApp
cd dapp
echo "VITE_MOCK_MODE=false" > .env.local
npm run dev
```

**Εγκατάσταση Extension:**
1. `chrome://extensions/` → Load unpacked → `wallet-extension/`
2. Άνοιξε `http://localhost:5173/farmer/enroll`

**Full Flow Test:**
1. Admin (`/admin`) → "Φόρτωση Demo" → seed farmers
2. Farmer enrollment: secret από seed output → `/farmer/enroll`
3. Extension: Generate keypair → OPEKEPE CA → X.509 cert
4. Farmer: Υποβολή ΕΑΕ αίτησης (`/farmer/apply`)
5. Watch backends: AADE validates, Regional validates, OPEKEPE LPIS check
6. Eligibility assessment → Approval → Payment order
7. Bank portal: Execute payment
8. Observer portal: Δες όλα τα events on-chain

---

### Σενάριο 3: Test Wallet Extension Μόνο (χωρίς dApp)

Μετά το "Load unpacked" στον Chrome:

**Test GET_STATUS:**
1. Άνοιξε extension popup
2. Πρέπει να δείχνει "Wallet δεν έχει ρυθμιστεί"

**Test GENERATE_KEYPAIR μέσω DevTools:**
1. Άνοιξε extension Service Worker:
   `chrome://extensions/` → OPEKEPE Wallet → "Service Worker" link
2. Στο Console:
   ```javascript
   chrome.runtime.sendMessage({
     type: 'GENERATE_KEYPAIR',
     payload: { farmerId: 'FARMER-001' }
   }, console.log)
   // Πρέπει να επιστρέψει: { success: true, publicKeyPEM: "-----BEGIN PUBLIC KEY-----..." }
   ```

**Test SIGN_PAYLOAD:**
   ```javascript
   chrome.runtime.sendMessage({
     type: 'SIGN_PAYLOAD',
     payload: { data: 'hello-world-test' }
   }, console.log)
   // Επιστρέφει: { success: true, signature: "base64string..." }
   ```

**Test GET_STATUS μετά GENERATE_KEYPAIR:**
   ```javascript
   chrome.runtime.sendMessage({ type: 'GET_STATUS' }, console.log)
   // { success: true, isEnrolled: false } — δεν έχει cert ακόμα
   ```

**Test STORE_CERT:**
   ```javascript
   chrome.runtime.sendMessage({
     type: 'STORE_CERT',
     payload: {
       cert: '-----BEGIN CERTIFICATE-----\nMOCK...\n-----END CERTIFICATE-----',
       farmerId: 'FARMER-001',
       mspId: 'opekepeMSP'
     }
   }, console.log)
   ```

**Test EXPORT_KEYSTORE:**
   ```javascript
   chrome.runtime.sendMessage({ type: 'EXPORT_KEYSTORE' }, console.log)
   // Επιστρέφει keystore object με publicKey + cert (ΟΧΙ private key)
   ```

**Test CLEAR_WALLET:**
   ```javascript
   chrome.runtime.sendMessage({ type: 'CLEAR_WALLET' }, console.log)
   // { success: true } — διαγράφει όλα από IndexedDB + chrome.storage
   ```

---

### Σενάριο 4: Test Software Wallet (Demo Mode χωρίς Extension)

1. ΜΗΝ εγκαταστήσεις την extension (ή απενεργοποίησέ τη)
2. Άνοιξε `http://localhost:5173/farmer/enroll`
3. Εισάγεις `enrollmentSecret` = οτιδήποτε, `farmerId` = `FARMER-001`
4. Πατάς "Εγγραφή"
5. Το hook ανιχνεύει: `window.opekepeWallet === undefined` → software mode
6. Στο browser Console βλέπεις key generation progress
7. Μετά: `localStorage.getItem('opekepe-demo-cert')` → mock PEM cert
8. Μετά: `localStorage.getItem('opekepe-demo-key')` → JWK private key (extractable — demo only!)

---

## 8. Μεταβλητές Περιβάλλοντος

Δημιούργησε το αρχείο `dapp/.env.local`:

```bash
# ── Mode ─────────────────────────────────────────────────────
VITE_MOCK_MODE=true         # true = χωρίς backend | false = real API calls

# ── Backend URLs (χρησιμοποιούνται μόνο αν VITE_MOCK_MODE=false) ──
VITE_OPEKEPE_API=http://localhost:8080
VITE_AADE_API=http://localhost:8081
VITE_REGIONAL_API=http://localhost:8082
VITE_MINISTRY_API=http://localhost:8083
VITE_BANK_API=http://localhost:8084
```

> **Σημείωση:** Το `.env.local` είναι στο `.gitignore` — δεν ανεβαίνει στο Git.

---

## 9. Συχνά Προβλήματα

### ❌ "Cannot find module 'tailwindcss'"

```bash
cd dapp && npm install
```

### ❌ Extension δεν ανιχνεύεται στο dApp

**Αιτία:** Το `content.js` φορτώνεται μόνο σε `http://localhost/*` και `https://*.opekepe.gr/*`.

**Λύση:** Βεβαιώσου ότι το dApp τρέχει στο `http://localhost:5173` (ΟΧΙ `127.0.0.1:5173`).

Επαλήθευσε στο browser Console:
```javascript
window.opekepeWallet
// Πρέπει να δείχνει: { version: '1.0.0', provider: 'OPEKEPE-Wallet-Extension' }
```

### ❌ "Service Worker registration failed"

**Αιτία:** Το `background.js` κάνει `import` ES modules (`./src/crypto.js`) — απαιτεί `"type": "module"` στο manifest.

**Επαλήθευση:** Το `manifest.json` πρέπει να έχει:
```json
"background": {
  "service_worker": "background.js",
  "type": "module"
}
```

Αν αλλάξεις αρχεία extension: πήγαινε στο `chrome://extensions/` → κάνε κλικ **↺ (refresh)** στην extension.

### ❌ CORS errors στα API calls (real backend mode)

Τα backends πρέπει να επιτρέπουν `http://localhost:5173`. Στον OPEKEPE backend υπάρχει CORS middleware — επαλήθευσε ότι `OPEKEPE_ALLOWED_ORIGINS` περιέχει το URL.

### ❌ "IndexedDB not available" στο Service Worker

**Αιτία:** Σε Chrome, το Service Worker έχει πρόσβαση σε IndexedDB. Αν βλέπεις αυτό, ίσως ο browser είναι παλιός.

**Ελέγξτε:** Chrome 88+ (Manifest V3 minimum requirement).

### ❌ Blank page στο dApp

```bash
# Έλεγξε το browser console (F12) για errors
# Συνήθεις αιτίες:
# - .env.local δεν υπάρχει
# - npm install δεν έτρεξε

cd dapp && npm install && npm run dev
```

### ❌ TypeScript build errors

```bash
cd dapp && npx tsc --noEmit
```

Οι γνωστοί τύποι είναι πλήρεις — αν εμφανιστεί error, ελέγξε αν υπάρχει `node_modules/`.

---

## Αρχιτεκτονική Ασφάλειας Wallet

```
┌────────────────────────────────────────────────────────────────┐
│                    ΑΣΦΑΛΕΙΑ PRIVATE KEY                        │
│                                                                │
│  Private Key                                                   │
│  ┌─────────────┐                                               │
│  │  IndexedDB  │ ← generateKey(non-extractable=true)          │
│  │  (Extension)│   Δεν μπορεί να εξαχθεί ποτέ                │
│  └──────┬──────┘                                               │
│         │ crypto.subtle.sign() — μόνο sign operation          │
│         ▼                                                      │
│  ┌─────────────┐                                               │
│  │  Signature  │ → αυτό μόνο φεύγει στο dApp                  │
│  └─────────────┘                                               │
│                                                                │
│  Public Key → X.509 Cert ← OPEKEPE CA                        │
│  Certificate → chrome.storage.local (δεν είναι μυστικό)      │
│                                                                │
│  ΕΞΑΓΩΓΗ KEYSTORE: Περιέχει μόνο publicKey + cert             │
│  Private key = ΔΕΝ ΕΞΑΓΕΤΑΙ ΠΟΤΕ (non-extractable)           │
└────────────────────────────────────────────────────────────────┘
```

**Αλλαγή Συσκευής:**  
Το private key δεν μπορεί να μεταφερθεί — **απαιτείται νέο enrollment**. Ο αγρότης χρειάζεται νέο `enrollmentSecret` από OPEKEPE admin.

---

*Τελευταία ενημέρωση: 2026-06-06 — Plan 7 ολοκληρωμένο*
