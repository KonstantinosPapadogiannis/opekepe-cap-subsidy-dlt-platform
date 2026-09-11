# external/ — τα μητρώα των φορέων

Κάθε φορέας είχε σύστημα **πριν** υπάρξει blockchain. Εδώ προσομοιώνονται αυτά
τα μητρώα: Postgres + HTTP API. **Δεν** μιλούν με το Fabric. Δεν ξέρουν ότι
υπάρχει ledger. Αυτό το επιβάλλει το CI (`make test-static`).

Ο connector (`backends/`) είναι το μόνο σημείο που βλέπει και τα δύο: ρωτά το
μητρώο με HTTP και γράφει στο ledger με gRPC.

| Φάκελος | Φορέας | Τι κρατά |
|---|---|---|
| `aade-taxis/` | ΑΑΔΕ | φορολογικό μητρώο και Taxisnet |
| `opekepe-lpis/` | ΟΠΕΚΕΠΕ | εθνικό ΛΠΙΣ και εργαστήριο εγγραφής γεωργών |
| `regional-cadastre/` | Περιφέρεια | αγροτεμάχια |
| `ministry-reserve/` | Υπουργείο | Εθνικό Απόθεμα |
| `bank-core/` | Τράπεζα | IBAN και εκτέλεση πληρωμής (το IBAN δεν γράφεται στο ledger) |
| `internal/` | κοινό | Postgres, HTTP, idempotent εγγραφές |

Σήκωμα μόνο των μητρώων, χωρίς peer και χωρίς chaincode:

```bash
./deploy/ctl up external
```

Οδηγοί: [docs/05](../docs/05.%20SEED-AND-QUERY-GUIDE.md),
[docs/06](../docs/06.%20BACKENDS_GUIDE.md),
[docs/24](../docs/24.%20CONNECTOR-REGISTRY%20SPLIT%20%26%20DEPLOYMENT%20ORDER%20PLAN.md).
