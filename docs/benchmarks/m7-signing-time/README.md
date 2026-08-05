# Μ-7 — οδηγίες αναπαραγωγής

Μέτρηση του χρόνου υπογραφής στην πλευρά του πελάτη (wallet extension).
Αποτελέσματα και ανάλυση: **[`RESULTS.md`](RESULTS.md)**.

## Το wallet δεν τροποποιείται

Το harness κάνει μόνο `import` τις πραγματικές εξαγόμενες συναρτήσεις της επέκτασης
(`frontends/wallet-extension/src/{crypto,der,protobuf}.js`) και τις χρονομετρεί απ' έξω.
**Καμία γραμμή του extension δεν αλλάζει** για τη μέτρηση, ούτε προσωρινά.

## Εκτέλεση

```bash
# από τη ρίζα του αποθετηρίου

# 1) Chromium — η μέτρηση αναφοράς (το wallet είναι επέκταση περιηγητή)
node docs/benchmarks/m7-signing-time/run-browser.mjs --label desktop

# 2) Node.js — δεύτερο σημείο αναφοράς + επικύρωση της μεθόδου παρτίδων
node docs/benchmarks/m7-signing-time/run-node.mjs --label desktop
```

Σε δεύτερη μηχανή αλλάζει μόνο η ετικέτα:

```bash
node docs/benchmarks/m7-signing-time/run-browser.mjs --label laptop
```

Επιλογές: `--iterations 1000` `--warmup 100` `--batches 50` `--batch-size 200`

**Προϋποθέσεις:** Node 22 και το Playwright που ήδη υπάρχει στο `tests/node_modules`
(δεν εγκαθίσταται τίποτα καινούργιο). Ο runner του Chromium σηκώνει έναν εφήμερο
στατικό διακομιστή μόνο-ανάγνωσης σε τυχαία θύρα του `127.0.0.1` και τον κλείνει στο
τέλος· χρειάζεται για να φορτωθούν τα ES modules και για να σταλούν οι κεφαλίδες
COOP/COEP που επαναφέρουν την ανάλυση του ρολογιού στα 5 μs.

## Ανανέωση του fixture

Τα bytes προς υπογραφή προήλθαν από το **ζωντανό** σύστημα. Για να ξαναληφθούν
χρειάζεται το backend του ΟΠΕΚΕΠΕ στη θύρα 8090:

```bash
curl -X POST http://localhost:8090/api/farmer/applications/prepare \
     -H 'Content-Type: application/json' \
     -d '{"afm":"...","cert":"<FarmersMSP PEM>","application":{...}}'
```

Η κλήση είναι **μόνο-ανάγνωσης**: χτίζει ένα ανυπόγραφο proposal τοπικά, δεν γράφει
τίποτα στο ledger ούτε στη CA. Η απάντηση (`signBytes`, `proposalBytes`, `txId`) μαζί
με το πιστοποιητικό αποθηκεύεται στο `data/proposal-fixture.json`.

## Έξοδος

| Αρχείο | Περιεχόμενο |
|--------|-------------|
| `data/<label>-<runner>-summary.json` | σύνοψη ανά στάδιο + πλήρης καταγραφή περιβάλλοντος |
| `data/<label>-<runner>-<mode>-raw.csv` | ωμά δείγματα, ένα ανά γραμμή |
| `logs/<label>-<runner>.log` | πλήρης έξοδος εκτέλεσης |
| `screenshots/<label>-chromium-run.png` | αποδεικτικό στιγμιότυπο για την έκθεση |
