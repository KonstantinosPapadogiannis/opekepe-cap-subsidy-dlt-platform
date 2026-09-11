# WireGuard-over-IPv6 mesh (serverless, pull-model)

Underlay: IPv6 `[<prefix>::<iid>]:51820` (roaming — πιάνει αλλαγές prefix).
Overlay:  IPv4 `10.10.0.0/24`, Fabric FQDNs via `/etc/hosts`. Το Fabric δεν ξέρει IPv6.

Καμία εξάρτηση από cloud/relay/DNS. Ο καθένας τρέχει στο **δικό του** κουτί (κανένα inbound SSH).

## SSOT
- `nodes.conf` — ταυτότητα κάθε κόμβου (org, home, overlay_ip, iid, iface, ssh_user).
- `peers.conf` — κοινό μητρώο: `org  public_key  [prefix::iid]:port` (γεμίζει από βήμα 2).

## Ροή (ανά κόμβο, με τη σειρά)

```bash
# 0. PREFLIGHT — είναι καν εφικτό εδώ; (κρίσιμο σε hotspot/CGNAT)
./check-underlay.sh <org>

# 1. keys + σταθερό IID + wifi power-save off + no-sleep   (ΜΙΑ φορά, root)
sudo ./setup-node.sh <org>

# 2. βγάλε τη γραμμή σου για το μητρώο, δώσ' την out-of-band (Signal/USB/paste)
./collect-endpoint.sh <org>
```

Μάζεψε **όλες** τις γραμμές του βήματος 2 μέσα στο `peers.conf`, μοίρασε το ίδιο
`peers.conf` σε όλους, και μετά σε **κάθε** κόμβο:

```bash
# 3. φτιάξε wg0.conf από nodes.conf+peers.conf, σήκωσε το tunnel, τεστ
sudo ./join-mesh.sh <org>
```

## Το κρίσιμο gate (μην το προσπεράσεις)

Το serverless design απαιτεί **inbound UDP στην public IPv6** κάθε κόμβου. Home fiber:
συνήθως ναι. **Phone hotspot / CGNAT: συχνά ΟΧΙ.** Οριστικό two-sided test:

```bash
# σε cross-home κόμβο Α:
./check-underlay.sh listen
# σε κόμβο Β (άλλο σπίτι):
./check-underlay.sh probe [<A_prefix>::<A_iid>]:51820
```

`PONG` → inbound περνάει → cross-home mesh γίνεται.
`NO ECHO` → inbound μπλοκάρεται → **χωρίς relay δεν γίνεται** (τότε: Headscale στο Oracle).

## Το `ping6` ΔΕΝ είναι διαγνωστικό εδώ

Μεταξύ των δύο σπιτιών το ICMPv6 echo είναι μπλοκαρισμένο, ενώ το UDP 51820 περνάει κανονικά. Ο
ΟΠΕΚΕΠΕ δεν πινγκάρει ούτε την ΑΑΔΕ ούτε το regional — και όμως κάνει handshake και με τους δύο.
Άρα `100% packet loss` προς άλλο σπίτι **δεν σημαίνει τίποτα**, και το ίδιο ισχύει για δοκιμές σε
αυθαίρετη θύρα (το `check-underlay.sh probe` σε port που δεν είναι το 51820 πέφτει στο ufw του
προορισμού και βγάζει `NO ECHO` σε απόλυτα υγιή κόμβο).

Χρήσιμα: `ping6` **μόνο** μέσα στο ίδιο `/64` (on-link), `sudo wg show` για handshake+transfer ανά
peer, και το `doctor.sh` που χρησιμοποιεί TCP στις πραγματικές θύρες του Fabric.

## Το IID είναι δεμένο στο NM connection profile

Το `setup-node.sh` καρφώνει το `::<iid>` ως `ipv6.token` του **ενεργού** NetworkManager profile.
Σύνδεση σε άλλο wlan = άλλο profile, χωρίς token και με privacy IIDs ανοιχτά → ο κόμβος
επιστρέφει με τυχαία διεύθυνση, και κανείς δεν μπορεί πια να τον καλέσει στο
`<prefix>::<iid>` που λέει το `peers.conf`. Το πιάνει το `doctor.sh` στο στρώμα **1b**.
Θεραπεία: `sudo ./setup-node.sh <org>` **όσο είσαι συνδεδεμένος στο σωστό δίκτυο** (τα κλειδιά
διατηρούνται — δεν χρειάζεται αναδιανομή), μετά `sudo ./join-mesh.sh <org>`.

## Satellites (`SAT` στο `nodes.conf`)

Ένας satellite μπαίνει στο overlay **χωρίς** να είναι φορέας: δεν έχει MSP, δεν τρέχει `org.sh`, δεν
παίρνει το `/etc/hosts` fragment. Σήμερα ένας: ο **Oracle**, που σερβίρει τη δημόσια πύλη αγρότη —
οι αγρότες είναι πολίτες, δεν είναι στο mesh, και το μηχάνημα που τους εξυπηρετεί δεν επιτρέπεται να
είναι αυτό που κρατάει τα κλειδιά ενός φορέα.

Η στήλη `<links>` γράφεται `<org>:<port>` και **είναι** το segmentation:

```
SAT  oracle    10.10.0.80    89.168.23.220:51820   opekepe:8090,aade:8182
```

- Ο satellite αποκτά peers **μόνο** αυτούς. Οι υπόλοιποι δεν βάζουν καν το κλειδί του — δεν υπάρχει
  διαδρομή να κλείσει.
- `AllowedIPs` /32 παντού: crypto-routing, ο πυρήνας ρίχνει spoofed source πριν από κάθε firewall.
- Το ίδιο πεδίο τροφοδοτεί `join-mesh.sh` (κλειδιά), `satellite-guard.sh` (nftables) και
  `oracle/setup-nginx-ssl.sh` (upstreams). Ένα σημείο αλήθειας, καμία απόκλιση.

Ο endpoint του satellite γράφεται στο `nodes.conf`, όχι στο `peers.conf`: είναι cloud VM με σταθερή
public IP, ενώ τα σπίτια roam-άρουν. Τα σπίτια τον καλούν.

**Μετά από κάθε `join-mesh` σε κόμβο με link:** `sudo ./satellite-guard.sh` — αλλιώς ο satellite
φτάνει κάθε θύρα εκείνου του μηχανήματος. Πλήρης οδηγός: [`../oracle/README.md`](../oracle/README.md).

## Renumber (ο πάροχος άλλαξε prefix)
Ξανατρέξε `./collect-endpoint.sh <org>` → νέα γραμμή → update `peers.conf` παντού →
`sudo ./join-mesh.sh <org>` στους επηρεασμένους. (Το roaming καλύπτει single-side αλλαγές
αυτόματα, χρειάζεται resync μόνο αν αλλάξουν **και τα δύο** σπίτια ταυτόχρονα.)
```
