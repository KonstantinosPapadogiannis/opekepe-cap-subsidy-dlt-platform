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
node docs/benchmarks/m7-signing-time/run-browser.mjs --label oldpc
```

Επιλογές: `--iterations 1000` `--warmup 100` `--batches 50` `--batch-size 200`

### Εκτέλεση σε μηχανή χωρίς εργαλεία (και χωρίς sudo)

Έτσι έγινε η μέτρηση `oldpc` (Linux Mint 22.3 με μόνο Firefox εγκατεστημένο). Τίποτα
δεν εγκαταστάθηκε σε καθολικό επίπεδο και δεν χρησιμοποιήθηκε ποτέ `sudo`:

```bash
# 1) Node 22 από tarball — χωρίς δικαιώματα διαχειριστή
mkdir -p ~/m7-bench/tools && cd ~/m7-bench/tools
curl -fsSL https://nodejs.org/dist/v22.22.2/node-v22.22.2-linux-x64.tar.xz | tar xJ
mv node-v22.22.2-linux-x64 node
export PATH=$HOME/m7-bench/tools/node/bin:$PATH   # σε ΚΑΘΕ επόμενη εντολή

# 2) μεταφορά αρχείων — διατηρώντας τη σχετική δομή των δύο φακέλων
#    (το harness κάνει import ../../../frontends/wallet-extension/src)
tar czf - docs/benchmarks/m7-signing-time frontends/wallet-extension/src \
  | ssh <host> 'mkdir -p ~/m7-bench/repo && tar xz -C ~/m7-bench/repo'

# 3) Playwright + Chromium headless, τοπικά
cd ~/m7-bench/repo && npm i @playwright/test && npx playwright install chromium

# 4) εκτέλεση και επιστροφή των αποδεικτικών
node docs/benchmarks/m7-signing-time/run-node.mjs    --label oldpc
node docs/benchmarks/m7-signing-time/run-browser.mjs --label oldpc
ssh <host> 'tar czf - -C ~/m7-bench/repo/docs/benchmarks/m7-signing-time \
  data logs screenshots' | tar xz -C docs/benchmarks/m7-signing-time
```

Το `rsync` **δεν** είναι απαραίτητο (έλειπε από τη μηχανή)· το `tar` πάνω από `ssh`
κάνει την ίδια δουλειά και προς τις δύο κατευθύνσεις.

**Καθαρισμός μετά τη μέτρηση** — τρεις διαδρομές, όλες μέσα στον προσωπικό φάκελο:

```bash
rm -rf ~/m7-bench ~/.cache/ms-playwright ~/.npm    # ~925 MB
```

Δεν μένει τίποτε άλλο πίσω: κανένα πακέτο συστήματος, καμία εγγραφή στο `.bashrc`
(το `PATH` δινόταν ανά εντολή), κανένα `node`/`npx` στο καθολικό `PATH`.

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
