module opekepe-tests/unit/backends

go 1.25.0

require opekepe/backends v0.0.0-00010101000000-000000000000

// Πάντα εδώ, ΠΟΤΕ διανεμημένο ως πραγματικό module dependency — δείχνει στο
// τοπικό ../../../backends για να μην χρειάζεται να δημοσιευτεί/tagged.
// Ίδιο pattern με tests/unit/chaincodes/go.mod.
replace opekepe/backends => ../../../backends
