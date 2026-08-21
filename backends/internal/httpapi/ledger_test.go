package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	"opekepe/backends/internal/config"
)

// fakeLedger is a Ledger that answers from a table instead of a peer.
//
// This file is the point of the Ledger interface: before it, every read handler
// below reached through *svc.Service into the gateway, so exercising one meant
// standing up a Fabric network — and none of them was ever tested. Six lines of
// fake now cover the routing, the argument passing, the aggregation and the
// error paths, in microseconds and with no network.
type fakeLedger struct {
	// answers is keyed "chaincode|function|arg1,arg2,…".
	answers map[string]string
	// fail, if set for a key, makes Evaluate return that error instead.
	fail map[string]error
	// calls records every Evaluate key, in order, so a test can assert WHICH
	// query a route actually ran — not merely that it answered something.
	calls []string
	msp   string
}

func (f *fakeLedger) key(cc, fn string, args ...string) string {
	return cc + "|" + fn + "|" + strings.Join(args, ",")
}

func (f *fakeLedger) Evaluate(cc, fn string, args ...string) ([]byte, error) {
	k := f.key(cc, fn, args...)
	f.calls = append(f.calls, k)
	if err, ok := f.fail[k]; ok {
		return nil, err
	}
	return []byte(f.answers[k]), nil
}

func (f *fakeLedger) MSPID() string { return f.msp }

func (f *fakeLedger) Ping(context.Context) error { return nil }

func newFake() *fakeLedger {
	return &fakeLedger{answers: map[string]string{}, fail: map[string]error{}, msp: "AADEMSP"}
}

func (f *fakeLedger) on(cc, fn, arg, body string) *fakeLedger {
	f.answers[f.key(cc, fn, arg)] = body
	return f
}

// serverWith builds a Server backed by the fake and nothing else, mirroring how
// New wires a real one (nil hub/logger are unused by the read paths).
func serverWith(l Ledger) *Server { return New(l, nil, nil, "") }

// ── ΔΡΟΜΟΛΟΓΗΣΗ: το σωστό route τρέχει το σωστό ερώτημα ─────────────────────

func TestGetFarmerQueriesEntitlementChaincode(t *testing.T) {
	f := newFake().on(config.EntitlementCC, "FarmerContract:GetFarmer", "449470347", `{"afm":"449470347"}`)

	rr := do(muxWith(serverWith(f)), http.MethodGet, "/api/farmers/449470347", "")

	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, θέλαμε 200", rr.Code)
	}
	if got := rr.Body.String(); got != `{"afm":"449470347"}` {
		t.Errorf("body = %s", got)
	}
	want := config.EntitlementCC + "|FarmerContract:GetFarmer|449470347"
	if len(f.calls) != 1 || f.calls[0] != want {
		t.Errorf("calls = %v, θέλαμε [%s]", f.calls, want)
	}
}

// The /{afm}/applications suffix must reach a DIFFERENT chaincode and function
// than the bare /{afm}. Both live on the same subtree handler, so a mistake here
// silently answers the wrong question with a 200.
func TestFarmerApplicationsSuffixQueriesSubsidyChaincode(t *testing.T) {
	f := newFake().on(config.SubsidyCC, "AuditContract:QueryByFarmer", "449470347", `[{"applicationId":"APP-1"}]`)

	rr := do(muxWith(serverWith(f)), http.MethodGet, "/api/farmers/449470347/applications", "")

	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, θέλαμε 200", rr.Code)
	}
	want := config.SubsidyCC + "|AuditContract:QueryByFarmer|449470347"
	if len(f.calls) != 1 || f.calls[0] != want {
		t.Fatalf("calls = %v, θέλαμε [%s]", f.calls, want)
	}
}

func TestQueryApplicationsSelectsByParameter(t *testing.T) {
	for _, tc := range []struct {
		name, url, wantCall string
	}{
		{"farmer", "/api/applications?farmer=449470347",
			config.SubsidyCC + "|AuditContract:QueryByFarmer|449470347"},
		{"status", "/api/applications?status=SUBMITTED",
			config.SubsidyCC + "|AuditContract:QueryApplicationsByStatus|SUBMITTED"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFake()
			f.answers[tc.wantCall] = `[]`
			rr := do(muxWith(serverWith(f)), http.MethodGet, tc.url, "")
			if rr.Code != http.StatusOK {
				t.Fatalf("status = %d", rr.Code)
			}
			if len(f.calls) != 1 || f.calls[0] != tc.wantCall {
				t.Errorf("calls = %v, θέλαμε [%s]", f.calls, tc.wantCall)
			}
		})
	}
}

// ── ΣΥΝΑΘΡΟΙΣΗ: /api/farmers σαρώνει ΚΑΘΕ status και ξεδιπλώνει τα ΑΦΜ ──────

func TestListFarmersDedupesAcrossStatuses(t *testing.T) {
	f := newFake()
	// Ο ίδιος αγρότης σε δύο διαφορετικά status, συν ένας δεύτερος. Και οι δύο
	// μορφές που δέχεται το allFarmerIDs: τυλιγμένη σε {"value":…} και επίπεδη.
	f.on(config.SubsidyCC, "AuditContract:QueryApplicationsByStatus", "SUBMITTED",
		`[{"value":{"farmerId":"111"}}]`)
	f.on(config.SubsidyCC, "AuditContract:QueryApplicationsByStatus", "APPROVED",
		`[{"farmerId":"111"},{"farmerId":"222"}]`)
	f.on(config.EntitlementCC, "FarmerContract:GetFarmer", "111", `{"afm":"111"}`)
	f.on(config.EntitlementCC, "FarmerContract:GetFarmer", "222", `{"afm":"222"}`)

	rr := do(muxWith(serverWith(f)), http.MethodGet, "/api/farmers", "")

	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d", rr.Code)
	}
	var out []json.RawMessage
	if err := json.Unmarshal(rr.Body.Bytes(), &out); err != nil {
		t.Fatalf("μη έγκυρο JSON: %v — %s", err, rr.Body.String())
	}
	if len(out) != 2 {
		t.Fatalf("επιστράφηκαν %d αγρότες, θέλαμε 2 (ο 111 μετρήθηκε δύο φορές;) — %s",
			len(out), rr.Body.String())
	}
	// Ένα Evaluate ανά status + ένα ανά ΜΟΝΑΔΙΚΟ αγρότη.
	fetches := 0
	for _, c := range f.calls {
		if strings.Contains(c, "FarmerContract:GetFarmer") {
			fetches++
		}
	}
	if fetches != 2 {
		t.Errorf("GetFarmer κλήθηκε %d φορές, θέλαμε 2", fetches)
	}
}

// ── ΔΙΑΔΡΟΜΕΣ ΣΦΑΛΜΑΤΟΣ ────────────────────────────────────────────────────

// Ένα ledger που δεν απαντά πρέπει να γίνεται 404 με το μήνυμα, ΟΧΙ 200 με άδειο
// σώμα: μια πύλη που δείχνει «κανένας αγρότης» επειδή έπεσε ο peer είναι χειρότερη
// από μια που δείχνει σφάλμα.
func TestEvaluateErrorBecomes404(t *testing.T) {
	f := newFake()
	f.fail[f.key(config.EntitlementCC, "FarmerContract:GetFarmer", "999")] = errors.New("peer unreachable")

	rr := do(muxWith(serverWith(f)), http.MethodGet, "/api/farmers/999", "")

	if rr.Code != http.StatusNotFound {
		t.Fatalf("status = %d, θέλαμε 404", rr.Code)
	}
	if !strings.Contains(rr.Body.String(), "peer unreachable") {
		t.Errorf("η αιτία χάθηκε από την απάντηση: %s", rr.Body.String())
	}
}

// Άδεια απάντηση από το ledger → έγκυρο JSON `null`, όχι άδειο σώμα που σκάει
// στον JSON parser του browser.
func TestEmptyLedgerAnswerIsValidJSON(t *testing.T) {
	f := newFake().on(config.EntitlementCC, "FarmerContract:GetFarmer", "404404404", "")

	rr := do(muxWith(serverWith(f)), http.MethodGet, "/api/farmers/404404404", "")

	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d", rr.Code)
	}
	if rr.Body.String() != "null" {
		t.Errorf("body = %q, θέλαμε \"null\"", rr.Body.String())
	}
	if ct := rr.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Errorf("Content-Type = %q", ct)
	}
}

// Ένα status που δεν απαντά δεν πρέπει να ρίχνει ΟΛΗ τη λίστα — η σάρωση
// συνεχίζει και επιστρέφει ό,τι απάντησε.
func TestAggregateSurvivesOneFailingStatus(t *testing.T) {
	f := newFake()
	f.fail[f.key(config.SubsidyCC, "AuditContract:QueryApplicationsByStatus", "SUBMITTED")] =
		errors.New("timeout")
	f.on(config.SubsidyCC, "AuditContract:QueryApplicationsByStatus", "APPROVED",
		`[{"farmerId":"777"}]`)
	f.on(config.EntitlementCC, "FarmerContract:GetFarmer", "777", `{"afm":"777"}`)

	rr := do(muxWith(serverWith(f)), http.MethodGet, "/api/farmers", "")

	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d", rr.Code)
	}
	if !strings.Contains(rr.Body.String(), "777") {
		t.Errorf("ο αγρότης του status που απάντησε χάθηκε: %s", rr.Body.String())
	}
}

// ── ΤΑΥΤΟΤΗΤΑ: το /health αναφέρει το MSP ΤΟΥ LEDGER ───────────────────────

func TestHealthReportsLedgerMSP(t *testing.T) {
	f := newFake()
	f.msp = "RegionalMSP"

	rr := do(muxWith(serverWith(f)), http.MethodGet, "/health", "")

	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d", rr.Code)
	}
	var body map[string]any
	if err := json.Unmarshal(rr.Body.Bytes(), &body); err != nil {
		t.Fatalf("μη έγκυρο JSON: %v", err)
	}
	if body["msp"] != "RegionalMSP" {
		t.Errorf("msp = %v, θέλαμε RegionalMSP", body["msp"])
	}
	if body["channel"] != config.ChannelName {
		t.Errorf("channel = %v", body["channel"])
	}
}
