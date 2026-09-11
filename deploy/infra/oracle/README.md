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

**1, Crypto-routing (WireGuard).** Ο Oracle αποκτά κλειδιά **μόνο** για opekepe και aade. Τα άλλα
τέσσερα μηχανήματα δεν βάζουν καν τον Oracle στο `wg0.conf` τους — δεν υπάρχει διαδρομή να κλείσει.
Κάθε peer έχει `AllowedIPs` /32, και ο πυρήνας ρίχνει πακέτο με source εκτός αυτού **πριν** από κάθε
firewall. Δεν spoof-άρεται.

**2, Firewall ανά host** (`../wg/satellite-guard.sh`, τρέχει σε opekepe και aade). Το στρώμα 1 λέει
*ποιος* μιλάει, όχι *σε τι*: μέσα από το tunnel ο Oracle θα έφτανε κάθε θύρα, και το
`ufw allow in on wg0` του `join-mesh` ακριβώς αυτό επιτρέπει. Ο guard δέχεται από `10.10.0.80` **μόνο**
τη μία θύρα και ρίχνει τα υπόλοιπα.

**3, Άγνοια.** Ο Oracle δεν παίρνει το `/etc/hosts` fragment των Fabric FQDN. Ένα δημόσια
εκτεθειμένο μηχάνημα δεν πρέπει να κρατάει χάρτη του consortium — και δεν το χρειάζεται, αφού κάνει
proxy σε ρητές `διεύθυνση:θύρα`.

## Εγκατάσταση

### Το domain δηλώνεται — δεν υπάρχει default

Κανένα script δεν έχει προεπιλεγμένο domain. Πρέπει να είναι **ζώνη DNS που ελέγχεις**: το Let's
Encrypt επαληθεύει τον έλεγχο πριν εκδώσει, οπότε χωρίς αυτόν η έκδοση απλώς αποτυγχάνει. Το
`setup-nginx-ssl.sh` ελέγχει πρώτα ότι η `A` εγγραφή δείχνει **σε αυτή τη VM** — αλλιώς το certbot θα
έσκαγε αργότερα με μήνυμα για ACME challenge που δεν λέει πουθενά «το DNS σου δείχνει αλλού».

Το `farmers.opekepe.gr` ήταν παλαιότερα default. Το `opekepe.gr` είναι το πραγματικό domain του
φορέα και δεν το ελέγχουμε — αφαιρέθηκε.

Σε DuckDNS (τρέχουσα επιλογή του έργου) η ζώνη είναι δική σου εξ ορισμού. Το `duckdns.org` είναι στην
Public Suffix List, οπότε κάθε subdomain έχει **δικό του** όριο εκδόσεων στο Let's Encrypt — δεν
μοιράζεσαι rate limit με τους υπόλοιπους χρήστες της υπηρεσίας.

### Ο Oracle παίρνει ΜΟΝΟ τον κώδικά του (sparse checkout)

Το `docs/20` εξηγεί γιατί κάθε φορέας κρατάει μόνο ό,τι του ανήκει. Για τον satellite το επιχείρημα
είναι **αυστηρότερο**: είναι το μόνο μηχάνημα με δημόσια IP, άρα το μόνο που μπορεί να παραβιαστεί
από το διαδίκτυο — και ό,τι βρίσκεται στον δίσκο του τη στιγμή εκείνη έχει διαρρεύσει.

Ένα πλήρες `git clone` θα του έδινε τον πηγαίο κώδικα και των έξι backend, το chaincode, τις συνταγές
ανάπτυξης και τα tests: **913 αρχεία**, δηλαδή πλήρη χάρτη του συστήματος, για ένα μηχάνημα που
χρειάζεται **95**.

Και προσοχή στη διαφορά από τους φορείς: εκεί το `chaincodes/` μοιράζεται **κατ' ανάγκη**, επειδή το
package ID είναι content hash και η έγκριση κώδικα που δεν διαβάζεις είναι υπογραφή στα τυφλά. Ο
satellite **δεν εγκρίνει τίποτα** — δεν είναι φορέας, δεν έχει MSP, δεν υπογράφει. Το επιχείρημα
εμπιστοσύνης δεν τον αφορά καθόλου.

Ό,τι του μένει είναι σχεδόν όλο ήδη δημόσιο: το `farmer-portal` σερβίρεται ούτως ή άλλως στον browser
κάθε πολίτη.

Προσοχή: **Το Oracle Cloud Shell ΔΕΝ είναι το VM.** Είναι ξεχωριστό, εφήμερο περιβάλλον του tenancy, χωρίς
δική του δημόσια IP — δεν μπορεί να φιλοξενήσει την πύλη. Χρησιμεύει μόνο ως jump host. Όλα τα
παρακάτω τρέχουν **μέσα στο compute instance**, μετά από `ssh ubuntu@<public-ip>`.

**Το κλειδί για το GitHub πρέπει να είναι read-only deploy key**, όχι προσωπικό κλειδί. Ο satellite
είναι το μόνο μηχάνημα που μπορεί να παραβιαστεί από το διαδίκτυο, ένα προσωπικό κλειδί εκεί δίνει
στον επιτιθέμενο δικαίωμα **εγγραφής** στο repo ολόκληρου του consortium — δηλαδή τη δυνατότητα να
στείλει κώδικα σε κάθε φορέα στο επόμενο `git pull` τους.

```bash
# 0. ΜΕΣΑ στο VM — κλειδί ανάπτυξης μόνο για ανάγνωση
ssh-keygen -t ed25519 -C "oracle-satellite" -f ~/.ssh/id_deploy -N ''
cat ~/.ssh/id_deploy.pub
# → GitHub: repo → Settings → Deploy keys → Add → ΜΗΝ τσεκάρεις "Allow write access"
printf 'Host github.com\n  IdentityFile ~/.ssh/id_deploy\n  IdentitiesOnly yes\n' >> ~/.ssh/config

# sparse clone, ΟΧΙ πλήρες
git clone --filter=blob:none --sparse git@github.com:<repo>.git
cd OPEKEPE-HLF
git sparse-checkout set deploy/infra/wg deploy/infra/oracle frontends/farmer-portal
git ls-files | wc -l        # ~95, όχι 913

# Node 20+ (Vite 8 / React 19). Το apt του Ubuntu 22.04 δίνει 12.x — δεν κάνει.
curl -fsSL https://deb.nodesource.com/setup_22.x | sudo -E bash -
sudo apt install -y nodejs git wireguard-tools

cd deploy/infra
D=opekepe-agro.duckdns.org        # ← δικό ΣΟΥ domain, με A εγγραφή προς αυτή τη VM

# 1. Ταυτότητα + tunnel (μόνο 2 peers — το βλέπεις στο output)
sudo ./wg/setup-node.sh oracle
./wg/collect-endpoint.sh oracle        # δώσε τη γραμμή στον orchestrator για το peers.conf
sudo ./wg/join-mesh.sh oracle

# 2. Στα ΔΥΟ μηχανήματα με link (opekepe, aade) — μία φορά το καθένα
sudo ./wg/satellite-guard.sh && sudo ./wg/satellite-guard.sh --check

# 3. Πίσω στο Oracle — DuckDNS updater ΠΡΩΤΑ (η IP της VM είναι ephemeral)
sudo ./oracle/duckdns-update.sh --domain opekepe-agro --token <duckdns-token>

sudo ./oracle/setup-nginx-ssl.sh --domain "$D" --email you@example.com --staging  # δοκιμή
sudo ./oracle/setup-nginx-ssl.sh --domain "$D" --email you@example.com            # αληθινό
sudo ./oracle/harden-oracle.sh   --domain "$D" [--ssh-from <η IP σου>]
sudo ./oracle/build-portal.sh    --domain "$D"

# 4. Στο μηχάνημα της ΑΑΔΕ — αλλιώς το login αγρότη απορρίπτεται
# (στο prod το allowlist είναι ΑΚΡΙΒΩΣ ό,τι δηλώνεται, δες παρακάτω)
OAUTH_REDIRECT_URIS=https://$D/register/callback
```

Δοκίμασε πρώτα με `--staging`: το Let's Encrypt έχει αυστηρό rate limit (5 αποτυχίες/ώρα ανά domain)
και μια λάθος `A` εγγραφή σε καίει για ώρα.

## Το callback πρέπει να δηλωθεί

Το allowlist των redirect_uri του Taxisnet είναι πλέον **ακριβώς** ό,τι δηλώνει το
`OAUTH_REDIRECT_URIS`, όταν υπάρχει πραγματικό `OAUTH_JWT_SECRET` (δηλαδή σε κάθε prod deployment).
Παλαιότερα προσαρτούσε πάντα και τα `http://localhost:8181|5174/register/callback` — δηλαδή ένα
δεύτερο σημείο όπου μπορούσε να ζητηθεί να παραδοθεί authorization code, σε παραγωγή.

Αν το `OAUTH_REDIRECT_URIS` λείπει ενώ το secret υπάρχει, το backend **δεν ξεκινάει**. Σκόπιμα: ένα
κενό allowlist θα απέρριπτε κάθε login, και η αστοχία θα εμφανιζόταν ως «χάλασε το OAuth» πολύ μετά
το deploy, αντί για τη ρύθμιση που λείπει.

Το `peers.conf` πρέπει να αποκτήσει τη γραμμή του Oracle **και** να μοιραστεί στους opekepe/aade,
που μετά ξανατρέχουν `sudo ./wg/join-mesh.sh <org>`. Οι υπόλοιποι τέσσερις **δεν** χρειάζονται
τίποτα — και δεν πρέπει να πάρουν τίποτα.

### Και το μητρώο του mesh, κουτσουρεμένο

Το sparse checkout φέρνει ολόκληρα τα `nodes.conf` και `peers.conf` — δηλαδή τα δημόσια κλειδιά και
τους **IPv6 endpoints και των έξι σπιτιών**. Στον satellite αυτό είναι περιττό: το `join-mesh` του
χρησιμοποιεί μόνο όσους ορίζει η στήλη `<links>`. Τα κλειδιά δεν είναι μυστικά, αλλά οι διευθύνσεις
είναι αναγνώριση — δίνουν σε έναν επιτιθέμενο τον χάρτη τεσσάρων μηχανημάτων που αλλιώς δεν θα ήξερε
ότι υπάρχουν.

Δώσε του τριμμένα αντίγραφα: **τη δική του γραμμή `SAT` + τα `NODE` των opekepe/aade** στο
`nodes.conf`, και τις **τρεις** αντίστοιχες γραμμές στο `peers.conf`. Δεν χρειάζεται καμία αλλαγή
κώδικα — το `join-mesh` σε satellite δεν κοιτάζει τίποτα άλλο (δεν γράφει καν `/etc/hosts`).

```bash
# στο Oracle, μετά το sparse-checkout — κράτα μόνο ό,τι σε αφορά
cd deploy/infra/wg
grep -E '^(HOME|WG_PORT)|^NODE +(opekepe|aade) |^SAT +oracle ' nodes.conf > nodes.trim && mv nodes.trim nodes.conf
grep -E '^#|^(opekepe|aade|oracle) '                          peers.conf > peers.trim && mv peers.trim peers.conf
```

Προσοχή: Τα τριμμένα αρχεία θα ξαναγεμίσουν στο επόμενο `git pull`. Είναι αναμενόμενο: το repo κρατάει το
πλήρες μητρώο, ο δίσκος του satellite όχι. Ξανατρέξε τις δύο γραμμές μετά από κάθε pull, ή κράτα τις
σε ένα μικρό `post-merge` hook.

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
υπάρχει καν κλειδί, τα `7051/7050` του ΟΠΕΚΕΠΕ επειδή τα ρίχνει ο guard.

Και από **έξω**, ό,τι δεν είναι πύλη αγρότη πρέπει να είναι 404:

```bash
curl -s -o /dev/null -w '%{http_code} /api/farmer/policy\n'  https://farmers.opekepe.gr/api/farmer/policy
curl -s -o /dev/null -w '%{http_code} /api/admin/overview\n' https://farmers.opekepe.gr/api/admin/overview
curl -s -o /dev/null -w '%{http_code} /api/internal/x\n'     https://farmers.opekepe.gr/api/internal/x
```

Αναμενόμενο: `200` το πρώτο, **`404`** τα άλλα δύο — όχι `401`. Το 401 θα σήμαινε ότι το αίτημα
έφτασε στο backend και η ασφάλεια κρέμεται από το `AUTH_ENABLED`, το 404 σημαίνει ότι δεν έφυγε ποτέ
από τον Oracle.

Αυτό είναι το test «Oracle↔mesh segmentation» του roadmap #2α.

## Θωράκιση — τι προστατεύει τι

Ο Oracle είναι το **μόνο** μηχάνημα του συστήματος με δημόσια IP: τα έξι των φορέων δεν έχουν καμία
εκτεθειμένη θύρα. Κάθε επίθεση από το διαδίκτυο ξεκινάει εδώ.

Και το πιο ακριβό που περνάει από αυτή τη σελίδα δεν είναι τα δεδομένα — είναι το **ιδιωτικό κλειδί
του αγρότη**, που ζει στον browser του: η ροή self-custody υπογράφει τοπικά και στέλνει μόνο
υπογραφές. Άρα η πραγματική απειλή είναι XSS που το διαβάζει, ή clickjacking που βάζει τον αγρότη να
υπογράψει κάτι που δεν βλέπει.

| έλεγχος | τι αποτρέπει |
|---|---|
| `Content-Security-Policy: default-src 'none'` | εξαγωγή του κλειδιού από XSS, κανένα εξωτερικό origin δεν επιτρέπεται (οι γραμματοσειρές είναι τοπικές) |
| `frame-ancestors 'none'` + `X-Frame-Options: DENY` | clickjacking πάνω σε UI υπογραφής |
| `Referrer-Policy: no-referrer` | ο κωδικός εξουσιοδότησης OAuth ταξιδεύει στο URL του callback — διαρροή `Referer` θα τον έδινε σε τρίτους |
| TLS 1.2/1.3, ECDHE-only, HSTS, OCSP stapling | υποκλοπή/υποβάθμιση |
| `limit_req` 1r/s στο `/taxisnet/oauth/login` | credential stuffing στο μόνο σημείο υποβολής κωδικού |
| `limit_conn`, timeouts, `client_max_body_size` | εξάντληση πόρων |
| `location /api/ { return 404; }` | έκθεση των `/api/admin/*` και `/api/internal/*` |
| `harden-oracle.sh` | firewall (μόνο 80/443/51820), SSH χωρίς κωδικούς, sysctl anti-spoof, auto security updates, fail2ban |

Τα cert βγαίνουν με `certonly --webroot`, όχι με το nginx plugin του certbot: το plugin ξαναγράφει το
vhost και θα έσβηνε αυτές τις ρυθμίσεις TLS στην πρώτη ανανέωση.

```bash
sudo ./harden-oracle.sh --check     # firewall, SSH, sysctl, fail2ban, ανοιχτές θύρες
```

Προσοχή: Το firewall του **Oracle Cloud** (Security List / NSG) είναι ξεχωριστό στρώμα και δεν το αγγίζει
κανένα script εδώ. Άνοιξε εκεί μόνο `80/tcp`, `443/tcp`, `51820/udp`.

## Τι ΔΕΝ κάνει

- Δεν εκθέτει ποτέ Fabric gRPC (peer/orderer). Ούτε ένα location.
- Δεν κρατάει ιδιωτικά κλειδιά κανενός φορέα.
- Δεν αγγίζει το ιδιωτικό κλειδί του αγρότη: η ροή self-custody (`prepare` → `endorse` → `submit`)
  υπογράφει **στον browser**. Το κλειδί δεν φεύγει ποτέ από τη συσκευή του πολίτη και δεν περνάει
  ποτέ από τον Oracle.
- Το `/healthz` απαντάει από τον ίδιο τον Oracle, όχι με proxy προς τα μέσα. Ένα δημόσιο health που
  απαντούσε από το backend του ΟΠΕΚΕΠΕ θα έλεγε στον κάθε περαστικό αν το εσωτερικό δίκτυο είναι
  πάνω.
