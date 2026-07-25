package httpapi

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"opekepe/backends/internal/sse"
	"opekepe/backends/internal/svc"
)

// muxWith builds a ServeMux with the shared routes and the given Server, so tests
// exercise the real routing table (Register) without starting the HTTP server or
// the OIDC auth wrapper. The write handlers use only the injected On* hooks and
// the request claims, never s.Conn, so a Server with a nil service is safe here.
func muxWith(s *Server) *http.ServeMux {
	mux := http.NewServeMux()
	s.Register(mux)
	return mux
}

func do(mux *http.ServeMux, method, path, body string) *httptest.ResponseRecorder {
	var r *http.Request
	if body == "" {
		r = httptest.NewRequest(method, path, nil)
	} else {
		r = httptest.NewRequest(method, path, strings.NewReader(body))
	}
	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, r)
	return rr
}

// TestWriteActionsDispatch verifies that the POST action routes reach the correct
// hook with the correct application id (and reason), and echo a uniform result.
func TestWriteActionsDispatch(t *testing.T) {
	var approvedID, rejectedID, rejectReason, executedID string

	s := New(nil)
	s.OnApproveApplication(func(id string) (map[string]any, error) {
		approvedID = id
		return map[string]any{"decision": "APPROVED"}, nil
	})
	s.OnRejectApplication(func(id, reason string) (map[string]any, error) {
		rejectedID, rejectReason = id, reason
		return map[string]any{"decision": "REJECTED"}, nil
	})
	s.OnExecutePayment(func(id string) (map[string]any, error) {
		executedID = id
		return map[string]any{"status": "EXECUTED", "bankReference": "ETHNGRAA1"}, nil
	})
	mux := muxWith(s)

	// approve
	if rr := do(mux, http.MethodPost, "/api/applications/APP123/approve", ""); rr.Code != http.StatusOK {
		t.Fatalf("approve: want 200, got %d (%s)", rr.Code, rr.Body.String())
	}
	if approvedID != "APP123" {
		t.Errorf("approve: hook got id %q, want APP123", approvedID)
	}

	// reject with a reason body
	rr := do(mux, http.MethodPost, "/api/applications/APP456/reject", `{"reason":"missing documents"}`)
	if rr.Code != http.StatusOK {
		t.Fatalf("reject: want 200, got %d (%s)", rr.Code, rr.Body.String())
	}
	if rejectedID != "APP456" || rejectReason != "missing documents" {
		t.Errorf("reject: hook got (%q,%q), want (APP456, missing documents)", rejectedID, rejectReason)
	}
	var rejBody map[string]any
	_ = json.Unmarshal(rr.Body.Bytes(), &rejBody)
	if rejBody["result"] != "rejected" {
		t.Errorf("reject: body result=%v, want rejected", rejBody["result"])
	}

	// execute payment
	if rr := do(mux, http.MethodPost, "/api/payment-orders/APP789/execute", ""); rr.Code != http.StatusOK {
		t.Fatalf("execute: want 200, got %d (%s)", rr.Code, rr.Body.String())
	}
	if executedID != "APP789" {
		t.Errorf("execute: hook got id %q, want APP789", executedID)
	}
}

// TestActionsAbsentWhenHookUnset verifies that a backend which did not opt into a
// write action returns 404 for it (this is how approve/reject live only on OPEKEPE
// and execute only on the Bank while sharing one routing table).
func TestActionsAbsentWhenHookUnset(t *testing.T) {
	mux := muxWith(New(nil)) // no hooks set

	for _, tc := range []struct{ method, path string }{
		{http.MethodPost, "/api/applications/APP1/approve"},
		{http.MethodPost, "/api/applications/APP1/reject"},
		{http.MethodPost, "/api/payment-orders/APP1/execute"},
	} {
		if rr := do(mux, tc.method, tc.path, ""); rr.Code != http.StatusNotFound {
			t.Errorf("%s %s: want 404 when hook unset, got %d", tc.method, tc.path, rr.Code)
		}
	}
}

// TestActionErrorsMapToStatus verifies the chaincode-error → HTTP status mapping.
func TestActionErrorsMapToStatus(t *testing.T) {
	cases := []struct {
		err  string
		want int
	}{
		{"application X must be ELIGIBILITY_ASSESSED, got APPROVED", http.StatusConflict},
		{"payment order not found for application X", http.StatusNotFound},
		{"payment failed: timeout (PAYMENT_EXECUTION_TIMEOUT)", http.StatusConflict},
		{"only OpekepeMSP can finalize approval decisions, got AadeMSP", http.StatusConflict},
		{"connection refused to peer", http.StatusBadGateway},
	}
	for _, c := range cases {
		s := New(nil)
		s.OnApproveApplication(func(string) (map[string]any, error) { return nil, errString(c.err) })
		mux := muxWith(s)
		if rr := do(mux, http.MethodPost, "/api/applications/APP/approve", ""); rr.Code != c.want {
			t.Errorf("error %q: want status %d, got %d", c.err, c.want, rr.Code)
		}
	}
}

// TestRoleGuard verifies that an auditor-only token is refused while an acting
// role is allowed. When no claims are attached (auth disabled) the call passes.
func TestRoleGuard(t *testing.T) {
	s := New(nil)
	s.OnApproveApplication(func(string) (map[string]any, error) { return nil, nil })
	mux := muxWith(s)

	withClaims := func(roles ...string) *httptest.ResponseRecorder {
		c := &Claims{}
		c.RealmAccess.Roles = roles
		r := httptest.NewRequest(http.MethodPost, "/api/applications/APP/approve", nil)
		r = r.WithContext(context.WithValue(r.Context(), claimsCtxKey{}, c))
		rr := httptest.NewRecorder()
		mux.ServeHTTP(rr, r)
		return rr
	}

	if rr := withClaims("AUDITOR"); rr.Code != http.StatusForbidden {
		t.Errorf("auditor: want 403, got %d", rr.Code)
	}
	if rr := withClaims("OFFICER"); rr.Code != http.StatusOK {
		t.Errorf("officer: want 200, got %d (%s)", rr.Code, rr.Body.String())
	}
}

type errString string

func (e errString) Error() string { return string(e) }

// TestSSEEventsRequiresGet verifies /api/events rejects non-GET requests.
func TestSSEEventsRequiresGet(t *testing.T) {
	s := &Server{s: &svc.Service{Events: sse.NewHub()}}
	mux := muxWith(s)
	if rr := do(mux, http.MethodPost, "/api/events", ""); rr.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST /api/events: want 405, got %d", rr.Code)
	}
}

// TestSSEEventsStreamsBroadcastMessage verifies a connected client receives a
// message broadcast on the Server's Hub, correctly framed as text/event-stream.
// httptest.ResponseRecorder buffers synchronously and cannot observe a live
// Flush(), so this needs a real listening server and a concurrent read.
func TestSSEEventsStreamsBroadcastMessage(t *testing.T) {
	hub := sse.NewHub()
	srv := &Server{s: &svc.Service{Events: hub}}
	mux := http.NewServeMux()
	srv.Register(mux)
	ts := httptest.NewServer(mux)
	defer ts.Close()

	req, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/events", nil)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req = req.WithContext(ctx)

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("GET /api/events: %v", err)
	}
	defer resp.Body.Close()
	if resp.Header.Get("Content-Type") != "text/event-stream" {
		t.Errorf("Content-Type = %q, want text/event-stream", resp.Header.Get("Content-Type"))
	}

	// Give the handler a moment to reach Hub.Register before broadcasting, else
	// the message could be sent before this client is registered.
	time.Sleep(50 * time.Millisecond)
	hub.Broadcast("ENTITLEMENTS_ISSUED", []byte(`{"farmerId":"800123456"}`))

	reader := bufio.NewReader(resp.Body)
	var lines []string
	for i := 0; i < 2; i++ {
		line, err := reader.ReadString('\n')
		if err != nil {
			t.Fatalf("reading SSE stream: %v (got so far: %q)", err, lines)
		}
		lines = append(lines, line)
	}
	if lines[0] != "event: ENTITLEMENTS_ISSUED\n" {
		t.Errorf("first line = %q, want %q", lines[0], "event: ENTITLEMENTS_ISSUED\n")
	}
	if lines[1] != `data: {"farmerId":"800123456"}`+"\n" {
		t.Errorf("second line = %q, want data line with the broadcast payload", lines[1])
	}
}

// TestDecodeFarmerName verifies the entitlement-requests farmerName lookup
// (added to fix "farmerName shown as ΑΦΜ" — see tests/BUGS.md) resolves the
// real name when GetFarmer succeeds, and falls back to the ΑΦΜ on any
// error/not-found/malformed/empty-name case rather than panicking or leaking
// raw JSON to the portal.
func TestDecodeFarmerName(t *testing.T) {
	const afm = "207450327"
	cases := []struct {
		name string
		raw  string
		err  error
		want string
	}{
		{"found", `{"farmerId":"207450327","fullName":"Χριστίνα Παππά"}`, nil, "Χριστίνα Παππά"},
		{"chaincode error (not found)", "", errString("farmer not found"), afm},
		{"empty response", "", nil, afm},
		{"malformed JSON", "{not json", nil, afm},
		{"record with no name", `{"farmerId":"207450327","fullName":""}`, nil, afm},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := decodeFarmerName([]byte(c.raw), c.err, afm)
			if got != c.want {
				t.Errorf("decodeFarmerName(%q, err=%v) = %q, want %q", c.raw, c.err, got, c.want)
			}
		})
	}
}
