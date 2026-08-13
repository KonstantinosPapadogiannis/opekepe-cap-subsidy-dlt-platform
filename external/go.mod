// Το EXTERNAL επίπεδο: τα κυρίαρχα μητρώα των φορέων (φορολογικό της ΑΑΔΕ,
// core banking της Τράπεζας, κτηματολόγιο της Περιφέρειας, Εθνικό Απόθεμα του
// Υπουργείου, ΛΠΙΣ + μητρώο εγγραφών του ΟΠΕΚΕΠΕ).
//
// Αυτά τα συστήματα ΠΡΟΫΠΑΡΧΟΥΝ του consortium — η ΑΑΔΕ είχε φορολογική βάση
// δεκαετίες πριν υπάρξει blockchain. Γι' αυτό το module ΔΕΝ δηλώνει
// fabric-gateway: ένα λάθος import δεν μεταγλωττίζεται καν.
//
// Δεν υπάρχει κοινό module με το backends/: το κόστος είναι ~180 γραμμές logx +
// JSON helpers διπλασιασμένες, και το κέρδος είναι ότι το docker build context
// μένει external/ (αντί για τη ρίζα του repo), άρα τα deploy/organizations/**/*_sk
// και το deploy/org/secrets/ ΔΕΝ μπορούν να μπουν σε image layer. Είναι και
// αρχιτεκτονικά σωστό: το φορολογικό σύστημα της ΑΑΔΕ δεν θα μοιραζόταν
// βιβλιοθήκη καταγραφής με έναν blockchain connector.
module opekepe/external

go 1.25.0

toolchain go1.25.12

require (
	github.com/golang-jwt/jwt/v5 v5.3.1
	github.com/jackc/pgx/v5 v5.9.2
	golang.org/x/crypto v0.55.0
)

require (
	github.com/jackc/pgpassfile v1.0.0 // indirect
	github.com/jackc/pgservicefile v0.0.0-20240606120523-5a60cdf6a761 // indirect
	github.com/jackc/puddle/v2 v2.2.2 // indirect
	golang.org/x/sync v0.22.0 // indirect
	golang.org/x/text v0.41.0 // indirect
)
