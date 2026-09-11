# frontends/ — επτά πύλες και το wallet του γεωργού

Κάθε πύλη μιλάει μόνο με τον **δικό της** connector, στο ίδιο origin (`/api`).
Δεν υπάρχει CORS ανάμεσα σε πύλη και backend.

| Εφαρμογή | Ποιος την χρησιμοποιεί | Ταυτοποίηση | Dev |
|---|---|---|---|
| `opekepe-portal` | προσωπικό ΟΠΕΚΕΠΕ | Keycloak | http://localhost:8175 |
| `aade-portal` | προσωπικό ΑΑΔΕ | Keycloak | http://localhost:8176 |
| `regional-portal` | προσωπικό Περιφέρειας | Keycloak | http://localhost:8177 |
| `ministry-portal` | προσωπικό Υπουργείου | Keycloak | http://localhost:8178 |
| `bank-portal` | προσωπικό Τράπεζας | Keycloak | http://localhost:8179 |
| `observer-portal` | EU Observer (μόνο ανάγνωση) | Keycloak | http://localhost:8180 |
| `farmer-portal` | γεωργός | wallet, FarmersMSP | http://localhost:8181 |
| `taxisnet-mock-portal` | πολίτης πριν την εγγραφή | OAuth της ΑΑΔΕ | http://localhost:8182 |
| `wallet-extension` | γεωργός | ιδιωτικό κλειδί στη συσκευή | επέκταση Chrome (Manifest V3) |

Πλήρης οδηγός πυλών: [docs/07](../docs/07.%20FRONTENDS%20%26%20PORTALS%20GUIDE.md).
Wallet και υπογραφή: [docs/08](../docs/08.%20FARMER%20SELF-CUSTODY.md).
Εγγραφή πολίτη: [docs/09](../docs/09.%20FARMER%20REGISTRATION.md).

```bash
./deploy/ctl up portals           # όλες, πάνω στο δίκτυο
./deploy/ctl dev portal farmer    # hot reload της πύλης του γεωργού
```
