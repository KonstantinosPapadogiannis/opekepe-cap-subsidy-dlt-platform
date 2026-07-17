# Unit tests

Δύο υποφάκελοι, δύο τελείως διαφορετικά toolchains — κοινό είναι μόνο ότι ΚΑΝΕΝΑΣ
δεν χρειάζεται το stack πάνω (`tests/harness/stack.sh`). Καθαρή, γρήγορη λογική.

- `chaincodes/` — Go, mocked `shim.ChaincodeStubInterface`/`cid.ClientIdentity`
  (`mocks/`), δικό του module με `replace` προς `../../../chaincodes`.
- `frontend/` — Vitest, testάρει καθαρές (side-effect-free) συναρτήσεις από
  `frontends/*/src/**` με σχετικό import path.

## Η εξαίρεση: `backends/internal/*_test.go`

Έξι test αρχεία **παραμένουν colocated** μέσα στο `backends/`, ΔΕΝ μετακινήθηκαν
στο `tests/`:

```
backends/internal/httpapi/httpapi_test.go
backends/internal/store/bank_test.go
backends/internal/store/land_test.go
backends/internal/store/lpis_test.go
backends/internal/store/reserve_test.go
backends/internal/store/store_test.go
```

**Γιατί:** ο κανόνας ορατότητας πακέτων `internal/` της Go είναι
compiler-enforced — κώδικας κάτω από `backends/internal/` μπορεί να γίνει import
ΜΟΝΟ από κώδικα κάτω από `backends/`. Ένα sibling module σαν το `tests/` δεν
μπορεί ποτέ να τα κάνει import, ό,τι path/replace directive κι αν χρησιμοποιηθεί
— δεν είναι θέμα tooling, είναι όριο της γλώσσας. Η μόνη εναλλακτική θα ήταν να
μετονομαστεί το πακέτο (να πάψει να είναι `internal/`), κάτι εκτός scope εδώ.

**Τι σημαίνει στην πράξη:** αυτά τα 6 αρχεία είναι η ΜΟΝΗ τεκμηριωμένη εξαίρεση
στον κανόνα "όλος ο νέος test code μέσα στο `tests/`". Δεν γράφεται νέος test
κώδικας εκεί — τρέχουν όπως είναι, εξ αποστάσεως, μέσω:

```
make test-unit    # καλεί, μεταξύ άλλων: go test ./backends/internal/...
```

δηλαδή το `tests/Makefile` τα ΚΑΛΕΙ, δεν τα ΠΕΡΙΕΧΕΙ.
