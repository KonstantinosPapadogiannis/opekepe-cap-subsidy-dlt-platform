# Oracle satellite — δημόσια πύλη αγρότη

Ο Oracle **δεν είναι φορέας**. Δεν μπαίνει στο `topology.conf`, δεν τρέχει `org.sh`, δεν κρατάει
MSP, δεν έχει peer. Είναι reverse proxy με tunnel — και τίποτε άλλο.

## Γιατί υπάρχει

Οι αγρότες είναι **πολίτες**: δεν είναι στο WireGuard overlay και δεν πρόκειται να μπουν. Μια πύλη
δεμένη σε `10.10.0.x` είναι απρόσιτη για το σύνολο των χρηστών της.

Και δεν αρκεί να τη βάλουμε «κάπου δημόσια». Ο orchestrator κρατάει τα ιδιωτικά κλειδιά του
OpekepeMSP, το FarmersMSP CA, το exchange hub και έναν consenter. Δημόσια επιφάνεια επίθεσης πάνω σε
**αυτό** το μηχάνημα είναι ακριβώς ό,τι αποτρέπει ο διαχωρισμός.

## Τι φτάνει ο Oracle — και τίποτα άλλο

| διαδρομή | upstream | γιατί |
|---|---|---|
| `/api/farmer/` | `10.10.0.10:8090` — backend ΟΠΕΚΕΠΕ | όλα τα δεδομένα και το enroll |
| `/taxisnet/` | `10.10.0.20:8182` — IdP ΑΑΔΕ | OAuth **redirect του browser** |
| `/api/` (οτιδήποτε άλλο) | — | **404 στον Oracle** |

Το `/api/farmer/` είναι allowlist, όχι σκέτο `/api/`. Το backend εξαιρεί ρητά από το Keycloak τα
`/api/farmer/`, `/oauth/` **και** `/api/internal/` ([`authn.go`](../../../backends/internal/httpapi/authn.go)).
Οι δύο πρώτες είναι σχεδίαση — ο αγρότης δεν έχει staff SSO, η εξουσιοδότησή του είναι η
κρυπτογραφική υπογραφή self-custody. Η τρίτη είναι κλήσεις backend-προς-backend μέσα στο mesh και
δεν προοριζόταν ποτέ για το δημόσιο διαδίκτυο. Ένα σκέτο `location /api/` θα τις έβγαζε όλες έξω,
μαζί με τα `/api/admin/*` — που θα απαντούσαν 401 όσο το `AUTH_ENABLED` είναι true, δηλαδή η ασφάλεια
θα κρεμόταν από μία μεταβλητή περιβάλλοντος σε άλλο μηχάνημα. Το farmer-portal καλεί μόνο
`/api/farmer/*` (18 σημεία κλήσης), οπότε αυτό επιτρέπεται και τίποτε άλλο.

Το `/taxisnet` δεν είναι προαιρετικό. Το login του αγρότη είναι ανακατεύθυνση του browser στον
Taxisnet για να δώσει ΑΦΜ+κωδικό. Χωρίς proxy, ο browser θα έπρεπε να φτάσει διεύθυνση `10.10.0.x` —
που ο πολίτης δεν έχει και δεν επιτρέπεται να μάθει. Με το proxy, ο browser μιλάει **μόνο** στον
Oracle.

Ένα σημείο αλήθειας: η γραμμή `SAT` στο [`../wg/nodes.conf`](../wg/nodes.conf). Η ίδια στήλη
`<links>` παράγει τα κλειδιά του tunnel (`join-mesh.sh`), τους κανόνες firewall
(`satellite-guard.sh`) και τα upstream του nginx (`setup-nginx-ssl.sh`). Δεν μπορούν να αποκλίνουν,
γιατί δεν γράφονται δύο φορές.

## Τα τρία στρώματα του segmentation

**1 · Crypto-routing (WireGuard).** Ο Oracle αποκτά κλειδιά **μόνο** για opekepe και aade. Τα άλλα
τέσσερα μηχανήματα δεν βάζουν καν τον Oracle στο `wg0.conf` τους — δεν υπάρχει διαδρομή να κλείσει.
Κάθε peer έχει `AllowedIPs` /32, και ο πυρήνας ρίχνει πακέτο με source εκτός αυτού **πριν** από κάθε
firewall. Δεν spoof-άρεται.

**2 · Firewall ανά host** (`../wg/satellite-guard.sh`, τρέχει σε opekepe και aade). Το στρώμα 1 λέει
*ποιος* μιλάει, όχι *σε τι*: μέσα από το tunnel ο Oracle θα έφτανε κάθε θύρα, και το
`ufw allow in on wg0` του `join-mesh` ακριβώς αυτό επιτρέπει. Ο guard δέχεται από `10.10.0.80` **μόνο**
τη μία θύρα και ρίχνει τα υπόλοιπα.

**3 · Άγνοια.** Ο Oracle δεν παίρνει το `/etc/hosts` fragment των Fabric FQDN. Ένα δημόσια
εκτεθειμένο μηχάνημα δεν πρέπει να κρατάει χάρτη του consortium — και δεν το χρειάζεται, αφού κάνει
proxy σε ρητές `διεύθυνση:θύρα`.

## Εγκατάσταση

```bash
# 0. Στο Oracle VM
git clone <repo> && cd OPEKEPE-HLF/deploy/infra

# 1. Ταυτότητα + tunnel (μόνο 2 peers — το βλέπεις στο output)
sudo ./wg/setup-node.sh oracle
./wg/collect-endpoint.sh oracle        # δώσε τη γραμμή στον orchestrator για το peers.conf
sudo ./wg/join-mesh.sh oracle

# 2. Στα ΔΥΟ μηχανήματα με link (opekepe, aade) — μία φορά το καθένα
sudo ./wg/satellite-guard.sh
sudo ./wg/satellite-guard.sh --check

# 3. Πίσω στο Oracle: nginx + πιστοποιητικό + build
sudo ./oracle/setup-nginx-ssl.sh --domain farmers.opekepe.gr --email you@example.com
sudo ./oracle/build-portal.sh --domain farmers.opekepe.gr
```

Το `peers.conf` πρέπει να αποκτήσει τη γραμμή του Oracle **και** να μοιραστεί στους opekepe/aade,
που μετά ξανατρέχουν `sudo ./wg/join-mesh.sh <org>`. Οι υπόλοιποι τέσσερις **δεν** χρειάζονται
τίποτα — και δεν πρέπει να πάρουν τίποτα.

## Επαλήθευση του segmentation

Από τον **Oracle**, μόνο τα δύο επιτρεπόμενα ζεύγη απαντούν:

```bash
for t in 10.10.0.10:8090 10.10.0.20:8182 \
         10.10.0.10:7051 10.10.0.10:7050 10.10.0.30:7051 10.10.0.40:7051 10.10.0.50:7051; do
  printf '%-18s ' "$t"
  timeout 3 bash -c "cat </dev/null >/dev/tcp/${t%:*}/${t##*:}" 2>/dev/null && echo ΑΝΟΙΧΤΟ || echo ΚΛΕΙΣΤΟ
done
```

Αναμενόμενο: **ΑΝΟΙΧΤΟ** μόνο τα δύο πρώτα. Τα `10.10.0.30/40/50` πρέπει να είναι κλειστά επειδή δεν
υπάρχει καν κλειδί· τα `7051/7050` του ΟΠΕΚΕΠΕ επειδή τα ρίχνει ο guard.

Και από **έξω**, ό,τι δεν είναι πύλη αγρότη πρέπει να είναι 404:

```bash
curl -s -o /dev/null -w '%{http_code} /api/farmer/policy\n'  https://farmers.opekepe.gr/api/farmer/policy
curl -s -o /dev/null -w '%{http_code} /api/admin/overview\n' https://farmers.opekepe.gr/api/admin/overview
curl -s -o /dev/null -w '%{http_code} /api/internal/x\n'     https://farmers.opekepe.gr/api/internal/x
```

Αναμενόμενο: `200` το πρώτο, **`404`** τα άλλα δύο — όχι `401`. Το 401 θα σήμαινε ότι το αίτημα
έφτασε στο backend και η ασφάλεια κρέμεται από το `AUTH_ENABLED`· το 404 σημαίνει ότι δεν έφυγε ποτέ
από τον Oracle.

Αυτό είναι το test «Oracle↔mesh segmentation» του roadmap #2α.

## Τι ΔΕΝ κάνει

- Δεν εκθέτει ποτέ Fabric gRPC (peer/orderer). Ούτε ένα location.
- Δεν κρατάει ιδιωτικά κλειδιά κανενός φορέα.
- Δεν αγγίζει το ιδιωτικό κλειδί του αγρότη: η ροή self-custody (`prepare` → `endorse` → `submit`)
  υπογράφει **στον browser**. Το κλειδί δεν φεύγει ποτέ από τη συσκευή του πολίτη και δεν περνάει
  ποτέ από τον Oracle.
- Το `/healthz` απαντάει από τον ίδιο τον Oracle, όχι με proxy προς τα μέσα. Ένα δημόσιο health που
  απαντούσε από το backend του ΟΠΕΚΕΠΕ θα έλεγε στον κάθε περαστικό αν το εσωτερικό δίκτυο είναι
  πάνω.
