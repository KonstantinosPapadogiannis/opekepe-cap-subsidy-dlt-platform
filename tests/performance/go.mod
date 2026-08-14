// tests/performance — το άρθρωμα μέτρησης επίδοσης (docs/19 §5: «δικό μας
// άρθρωμα Go, τοποθετημένο σε tests/performance/»).
//
// ΞΕΧΩΡΙΣΤΟ module, ΕΚΤΟΣ go.work — για τον ίδιο λόγο που είναι ξεχωριστό και το
// tests/integration: ο κώδικας μέτρησης δεν πρέπει ΠΟΤΕ να μπορεί να καταλήξει σε
// production image. Το τίμημα είναι ότι δεν μπορεί να κάνει import το
// backends/internal/{config,fabric} (Go internal rule + άλλο module), οπότε οι ~80
// γραμμές σύνδεσης στο Gateway είναι σκόπιμα διπλογραμμένες στο internal/bench.
// Η εναλλακτική —να γίνει το backends/internal/fabric δημόσιο πακέτο— θα άνοιγε
// production επιφάνεια για χάρη ενός test, και δεν την επιλέγουμε.
module opekepe-tests/performance

go 1.25.0

require (
	github.com/hyperledger/fabric-gateway v1.5.0
	github.com/hyperledger/fabric-protos-go-apiv2 v0.3.3
	google.golang.org/grpc v1.79.3
	google.golang.org/protobuf v1.36.10
)

require (
	github.com/miekg/pkcs11 v1.1.1 // indirect
	golang.org/x/crypto v0.46.0 // indirect
	golang.org/x/net v0.48.0 // indirect
	golang.org/x/sys v0.39.0 // indirect
	golang.org/x/text v0.32.0 // indirect
	google.golang.org/genproto/googleapis/rpc v0.0.0-20251202230838-ff82c1b0f217 // indirect
)
