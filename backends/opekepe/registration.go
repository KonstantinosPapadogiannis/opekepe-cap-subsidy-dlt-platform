package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"opekepe/backends/internal/config"
	"opekepe/backends/internal/fabric"
	"opekepe/backends/internal/httpapi"
	"opekepe/backends/internal/mail"
	"opekepe/backends/internal/oauth"
	"opekepe/backends/internal/store"
	"opekepe/backends/internal/svc"
	"opekepe/backends/regapproval"
)

type registrationService struct {
	s      *svc.Service
	st     *store.Store
	oauth  *oauth.Server
	mail   mail.Config
	portal string
	aade   string
	client *http.Client
}

func newRegistrationService(s *svc.Service, st *store.Store) *registrationService {
	aadeURL := os.Getenv("AADE_BACKEND_URL")
	if aadeURL == "" {
		aadeURL = "http://backend.aade:8090"
	}
	portal := os.Getenv("FARMER_PORTAL_URL")
	if portal == "" {
		portal = "http://localhost:8181"
	}
	return &registrationService{
		s:      s,
		st:     st,
		oauth:  oauth.NewServer(nil), // validator only
		mail:   mail.LoadConfig(),
		portal: strings.TrimRight(portal, "/"),
		aade:   strings.TrimRight(aadeURL, "/"),
		client: &http.Client{Timeout: 10 * time.Second},
	}
}

func (rs *registrationService) register(mux *http.ServeMux) {
	mux.HandleFunc("/api/farmer/registration-request", rs.submitRequest)
	mux.HandleFunc("/api/farmer/registration-status", rs.registrationStatus)
	mux.HandleFunc("/api/farmer/recovery-request", rs.recoveryRequest)
}

func (rs *registrationService) registerAdmin(mux *http.ServeMux) {
	mux.HandleFunc("/api/admin/registration-requests", rs.listRequests)
	mux.HandleFunc("/api/admin/registration-requests/", rs.handleAdminAction)
	mux.HandleFunc("/api/admin/seed/registration", rs.seedRegistration)
}

type regRequestBody struct {
	AFM       string `json:"afm"`
	FullName  string `json:"fullName"`
	Email     string `json:"email"`
	Phone     string `json:"phone"`
	Category  string `json:"category"`
	BirthYear int    `json:"birthYear"`
}

func (rs *registrationService) submitRequest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		httpapi.WriteErr(w, http.StatusMethodNotAllowed, "POST only")
		return
	}
	user, err := rs.bearerUser(r)
	if err != nil {
		httpapi.WriteErr(w, http.StatusUnauthorized, err.Error())
		return
	}
	if rs.st == nil {
		httpapi.WriteErr(w, http.StatusServiceUnavailable, "registration database not configured")
		return
	}
	var body regRequestBody
	if !decodeJSON(w, r, &body) {
		return
	}
	body.AFM = strings.TrimSpace(body.AFM)
	if body.AFM != user.AFM {
		httpapi.WriteErr(w, http.StatusForbidden, "ΑΦΜ must match Taxisnet identity")
		return
	}
	if body.FullName == "" {
		body.FullName = user.Name
	}
	if body.Email == "" {
		body.Email = user.Email
	}
	if body.Category == "" {
		body.Category = "PROFESSIONAL"
	}

	reg, err := rs.st.CreateRegistration(r.Context(), store.CreateRegistrationInput{
		AFM: body.AFM, FullName: body.FullName, Email: body.Email, Phone: body.Phone,
		Category: body.Category, BirthYear: body.BirthYear, TaxisnetSub: user.Sub,
	})
	if err != nil {
		if strings.Contains(err.Error(), "already exists") {
			httpapi.WriteErr(w, http.StatusConflict, err.Error())
			return
		}
		httpapi.WriteErr(w, http.StatusInternalServerError, err.Error())
		return
	}

	screen, err := rs.taxScreen(r.Context(), body.AFM)
	if err != nil {
		httpapi.WriteErr(w, http.StatusBadGateway, "tax screening unavailable")
		return
	}
	if screen.Compliant {
		if err := rs.approveAndNotify(r.Context(), reg, "auto", screen.Category); err != nil {
			httpapi.WriteErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		reg, _ = rs.st.GetRegistrationByID(r.Context(), reg.ID)
	}
	httpapi.WriteJSON(w, http.StatusOK, map[string]any{
		"registration": reg,
		"autoApproved": screen.Compliant,
	})
}

func (rs *registrationService) registrationStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		httpapi.WriteErr(w, http.StatusMethodNotAllowed, "GET only")
		return
	}
	user, err := rs.bearerUser(r)
	if err != nil {
		httpapi.WriteErr(w, http.StatusUnauthorized, err.Error())
		return
	}
	if rs.st == nil {
		httpapi.WriteErr(w, http.StatusServiceUnavailable, "registration database not configured")
		return
	}
	afm := strings.TrimSpace(r.URL.Query().Get("afm"))
	if afm == "" {
		afm = user.AFM
	}
	if afm != user.AFM {
		httpapi.WriteErr(w, http.StatusForbidden, "forbidden")
		return
	}
	reg, err := rs.st.GetRegistrationByAFM(r.Context(), afm)
	if err != nil {
		httpapi.WriteErr(w, http.StatusNotFound, err.Error())
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, reg)
}

func (rs *registrationService) listRequests(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		httpapi.WriteErr(w, http.StatusMethodNotAllowed, "GET only")
		return
	}
	if !httpapi.RequireActor(w, r) {
		return
	}
	if rs.st == nil {
		httpapi.WriteJSON(w, http.StatusOK, []any{})
		return
	}
	status := r.URL.Query().Get("status")
	if status == "" {
		status = store.RegPendingReview
	}
	list, err := rs.st.ListRegistrationsByStatus(r.Context(), status)
	if err != nil {
		httpapi.WriteErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, list)
}

func (rs *registrationService) handleAdminAction(w http.ResponseWriter, r *http.Request) {
	if !httpapi.RequireActor(w, r) {
		return
	}
	if rs.st == nil {
		httpapi.WriteErr(w, http.StatusServiceUnavailable, "registration database not configured")
		return
	}
	path := strings.TrimPrefix(r.URL.Path, "/api/admin/registration-requests/")
	parts := strings.Split(strings.Trim(path, "/"), "/")
	if len(parts) < 2 {
		httpapi.WriteErr(w, http.StatusNotFound, "not found")
		return
	}
	id, action := parts[0], parts[1]
	claims := httpapi.ClaimsFrom(r)
	approvedBy := "staff"
	if claims != nil {
		approvedBy = claims.Username
	}

	switch action {
	case "approve":
		if r.Method != http.MethodPost {
			httpapi.WriteErr(w, http.StatusMethodNotAllowed, "POST only")
			return
		}
		reg, err := rs.st.GetRegistrationByID(r.Context(), id)
		if err != nil {
			httpapi.WriteErr(w, http.StatusNotFound, err.Error())
			return
		}
		if err := rs.approveAndNotify(r.Context(), reg, approvedBy, reg.Category); err != nil {
			if errors.Is(err, regapproval.ErrNotPending) {
				httpapi.WriteJSON(w, http.StatusConflict, map[string]string{"result": "not pending", "status": reg.Status})
				return
			}
			httpapi.WriteErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		httpapi.WriteJSON(w, http.StatusOK, map[string]string{"result": "approved"})
	case "reject":
		if r.Method != http.MethodPost {
			httpapi.WriteErr(w, http.StatusMethodNotAllowed, "POST only")
			return
		}
		var body struct{ Reason string `json:"reason"` }
		_ = json.NewDecoder(r.Body).Decode(&body)
		if err := rs.st.RejectRegistration(r.Context(), id, body.Reason, approvedBy); err != nil {
			httpapi.WriteErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		httpapi.WriteJSON(w, http.StatusOK, map[string]string{"result": "rejected"})
	default:
		httpapi.WriteErr(w, http.StatusNotFound, "not found")
	}
}

func (rs *registrationService) approveAndNotify(ctx context.Context, reg *store.RegistrationRequest, by, category string) error {
	if err := regapproval.CheckApprovable(reg.Status); err != nil {
		return err
	}
	if category == "" {
		category = reg.Category
	}
	fabricID, secret, err := fabric.FarmerCARegister(reg.AFM, category)
	if err != nil {
		return fmt.Errorf("register-ca: %w", err)
	}
	_ = fabricID
	farmerJSON, _ := json.Marshal(map[string]any{
		"farmerId": reg.AFM, "fabricId": "farmer_" + reg.AFM,
		"fullName": reg.FullName, "category": category, "birthYear": reg.BirthYear,
	})
	if _, err := rs.s.Conn.Submit(config.EntitlementCC,
		"FarmerContract:RegisterFarmer", string(farmerJSON)); err != nil {
		if !strings.Contains(err.Error(), "already registered") {
			return fmt.Errorf("on-chain register: %w", err)
		}
	}
	if err := rs.st.ApproveRegistration(ctx, reg.ID, by, store.HashSecret(secret)); err != nil {
		return err
	}
	if reg.Email != "" {
		if err := mail.SendRegistrationApproved(rs.mail, reg.Email, reg.AFM, secret, rs.portal); err != nil {
			rs.s.Log.Warn("registration email failed for %s: %v", reg.AFM, err)
		}
	}
	rs.s.Log.Info("registration approved ΑΦΜ %s by %s", reg.AFM, by)
	return nil
}

type taxScreenResult struct {
	Compliant bool
	Category  string
}

func (rs *registrationService) taxScreen(ctx context.Context, afm string) (taxScreenResult, error) {
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, rs.aade+"/api/internal/tax-screen?afm="+afm, nil)
	resp, err := rs.client.Do(req)
	if err != nil {
		return taxScreenResult{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(resp.Body)
		return taxScreenResult{}, fmt.Errorf("tax-screen %d: %s", resp.StatusCode, string(b))
	}
	var out struct {
		Compliant bool   `json:"compliant"`
		Category  string `json:"category"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return taxScreenResult{}, err
	}
	return taxScreenResult{Compliant: out.Compliant, Category: out.Category}, nil
}

func (rs *registrationService) seedRegistration(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		httpapi.WriteErr(w, http.StatusMethodNotAllowed, "POST only")
		return
	}
	if !httpapi.RequireActor(w, r) {
		return
	}
	if rs.st == nil {
		httpapi.WriteErr(w, http.StatusServiceUnavailable, "registration database not configured")
		return
	}
	var body regRequestBody
	if !decodeJSON(w, r, &body) {
		return
	}
	body.AFM = strings.TrimSpace(body.AFM)
	if body.AFM == "" || body.FullName == "" {
		httpapi.WriteErr(w, http.StatusBadRequest, "afm and fullName required")
		return
	}
	if body.Category == "" {
		body.Category = "PROFESSIONAL"
	}
	if body.Email == "" {
		body.Email = body.AFM + "@seed.opekepe.local"
	}
	reg, err := rs.st.GetRegistrationByAFM(r.Context(), body.AFM)
	if err != nil {
		reg, err = rs.st.CreateRegistration(r.Context(), store.CreateRegistrationInput{
			AFM: body.AFM, FullName: body.FullName, Email: body.Email, Phone: body.Phone,
			Category: body.Category, BirthYear: body.BirthYear, TaxisnetSub: "seed",
		})
		if err != nil {
			httpapi.WriteErr(w, http.StatusInternalServerError, err.Error())
			return
		}
	}
	if reg.Status == store.RegEnrolled {
		httpapi.WriteJSON(w, http.StatusOK, map[string]string{"result": "already enrolled", "afm": body.AFM})
		return
	}
	if err := rs.approveAndNotify(r.Context(), reg, "seed", body.Category); err != nil {
		if errors.Is(err, regapproval.ErrNotPending) {
			httpapi.WriteJSON(w, http.StatusOK, map[string]string{"result": "not pending, status=" + reg.Status, "afm": body.AFM})
			return
		}
		if strings.Contains(err.Error(), "already registered") {
			httpapi.WriteJSON(w, http.StatusOK, map[string]string{"result": "already on-chain", "afm": body.AFM})
			return
		}
		httpapi.WriteErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, map[string]string{"result": "registration approved", "afm": body.AFM})
}

func (rs *registrationService) bearerUser(r *http.Request) (*oauth.UserInfo, error) {
	h := r.Header.Get("Authorization")
	if !strings.HasPrefix(h, "Bearer ") {
		return nil, fmt.Errorf("missing bearer token")
	}
	return rs.oauth.ValidateAccessToken(strings.TrimPrefix(h, "Bearer "))
}

func decodeJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		httpapi.WriteErr(w, http.StatusBadRequest, "invalid JSON")
		return false
	}
	return true
}
