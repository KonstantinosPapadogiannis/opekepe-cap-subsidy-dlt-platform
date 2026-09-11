# Cheat-sheet — 5-node mesh πείραμα (euobserver deferred)

Hole-punch επιβεβαιώθηκε ναι (2026-08-03). Στήνουμε 5 κόμβους, η δομή στο `nodes.conf`
μένει πλήρης (6 orgs) — απλώς δεν βάζουμε γραμμή euobserver στο `peers.conf` τώρα.

## Αντιστοίχιση μηχάνημα → org (από τα ssh_user του nodes.conf)

| # | Ποιος | Δίκτυο | org | overlay | iid |
|---|-------|--------|-----|---------|-----|
| 1 | εσύ (nasty@stone) | hotspot | **opekepe**  | 10.10.0.10 | ::10 |
| 2 | εσύ (2ο μηχάνημα)  | hotspot | **ministry** | 10.10.0.40 | ::40 |
| 3 | συνάδελφος (papadooo@thirio) | WLAN | **bank**     | 10.10.0.50 | ::50 |
| 4 | συνάδελφος (konstantinospapadogiannis) | WLAN | **aade**     | 10.10.0.20 | ::20 |
| 5 | συνάδελφος (Konstantinos) | WLAN | **regional** | 10.10.0.30 | ::30 |
| — | (αργότερα) | hotspot | euobserver | 10.10.0.60 | ::60 |

> Ο iface γίνεται auto-detect — δεν πειράζει που το nodes.conf έχει άλλο όνομα κάρτας.

## Βήμα 1 — σε ΚΑΘΕ μηχάνημα (root, μία φορά)
Ο καθένας βάζει το ΔΙΚΟ του `<org>` από τον πίνακα:
```bash
cd <repo>/deploy/infra/wg
sudo ./setup-node.sh <org>        # keys + σταθερό IID + wifi power-save off + no-sleep
./collect-endpoint.sh <org>       # τυπώνει: <org>  <pubkey>  [prefix::iid]:51820
```
Στείλε τη γραμμή του `collect-endpoint` out-of-band (Signal/paste).

## Βήμα 2 — μάζεμα peers.conf (ένας το κάνει, το μοιράζει)
Βάλε ΚΑΙ ΤΙΣ 5 γραμμές μέσα στο `peers.conf` (σβήσε τα σχόλια-παραδείγματα). Π.χ.:
```
opekepe    <pub>   [2a02:1388:...::10]:51820
ministry   <pub>   [2a02:1388:...::40]:51820
bank       <pub>   [2a02:586:5251:7f00::50]:51820
aade       <pub>   [2a02:586:5251:7f00::20]:51820
regional   <pub>   [2a02:586:5251:7f00::30]:51820
```
Μοίρασε το ΙΔΙΟ `peers.conf` σε όλους (git push/paste/USB).

## Βήμα 3 — σε ΚΑΘΕ μηχάνημα (root)
```bash
sudo ./join-mesh.sh <org>         # χτίζει wg0.conf, wg-quick up, τεστ overlay ping
```
Θα δει «same-home ναι» για τους ομο-δικτυακούς και «cross-home ναι» για τους απέναντι.
(Θα βγάλει ένα WARN ότι το euobserver λείπει — φυσιολογικό, το αφήσαμε έξω.)

## Επαλήθευση (από οποιονδήποτε κόμβο)
```bash
sudo wg show wg0                  # latest handshake < 2' για κάθε peer
ping -c2 10.10.0.10               # opekepe overlay
ping -c2 10.10.0.50               # bank overlay (cross-home)
```

## Αν κάτι cross-home δεν σηκώνεται
- Σιγουρέψου ότι το `PersistentKeepalive = 25` υπάρχει σε κάθε [Peer] (το βάζει το join-mesh).
- Ξαναδοκίμασε το hole-punch: `./check-underlay.sh punch [<peer_endpoint>]` ταυτόχρονα.
- Αν άλλαξε prefix (renumber): `./collect-endpoint.sh <org>` → update peers.conf → `join-mesh.sh`.
