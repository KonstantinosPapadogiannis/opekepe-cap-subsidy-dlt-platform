package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"strings"

	"opekepe/backends/internal/regclient"
	"opekepe/backends/internal/svc"
)

// This file is the ΑΑΔΕ connector's view of the ΑΑΔΕ's own systems.
//
// The types mirror external/aade-taxis/store's JSON shapes field for field and
// are deliberately not shared. The tax registry is the oldest system in this
// architecture and the one most likely to be replaced by a real integration one
// day; the connector should not have to be recompiled when it is.

// TaxRecord is the private detail behind a screening — ΑΦΜ, ΑΜΚΑ, income, debt.
// The connector puts it in a Fabric transient field bound for the ΟΠΕΚΕΠΕ↔ΑΑΔΕ
// Private Data Collection; it never touches public world state.
type TaxRecord struct {
	AFM               string  `json:"afm"`
	TaxCompliant      bool    `json:"taxCompliant"`
	ConfirmedCategory string  `json:"confirmedCategory"`
	InsuranceActive   bool    `json:"insuranceActive"`
	RejectionCode     string  `json:"rejectionCode"`
	TaxID             string  `json:"taxId"`
	AMKA              string  `json:"amka"`
	AnnualIncome      float64 `json:"annualIncome"`
	DebtAmount        float64 `json:"debtAmount"`
	ClearanceDate     string  `json:"clearanceDate"`
	FarmerSinceYear   int     `json:"farmerSinceYear"`
	InsuranceClass    string  `json:"insuranceClass"`
	TaxOffice         string  `json:"taxOffice"`
}

// TaxResult is the ΑΑΔΕ's screening outcome for one ΑΦΜ.
type TaxResult struct {
	Found             bool      `json:"found"`
	Status            string    `json:"status"` // APPROVED | REJECTED
	TaxCompliant      bool      `json:"taxCompliant"`
	ConfirmedCategory string    `json:"confirmedCategory"`
	InsuranceActive   bool      `json:"insuranceActive"`
	RejectionCode     string    `json:"rejectionCode"`
	Private           TaxRecord `json:"private"`
}

// taxis is the connector's gateway to the ΑΑΔΕ's tax registry and Taxisnet store.
type taxis struct {
	reg *regclient.Client
}

// screen runs the tax screening for an ΑΦΜ, applying the ACTIVE CAP POLICY's debt
// threshold.
//
// maxDebtEuros comes from the policy chaincode (aade/policy.go) — a consortium
// fact. The registry is told which threshold to apply and is never told where it
// came from. That single parameter is the dependency direction of the entire
// architecture: the connector injects ledger-derived values into external
// queries, and the external system never reaches back the other way.
func (t taxis) screen(ctx context.Context, afm string, maxDebtEuros float64) (TaxResult, error) {
	var out TaxResult
	path := fmt.Sprintf("/v1/tax/screen?afm=%s&maxDebtEuros=%g", url.QueryEscape(afm), maxDebtEuros)
	if err := t.reg.Get(ctx, path, &out); err != nil {
		return TaxResult{}, err
	}
	return out, nil
}

// upsertTax provisions or updates a taxpayer on behalf of ΑΑΔΕ staff.
func (t taxis) upsertTax(ctx context.Context, rec TaxRecord) (map[string]any, error) {
	var out map[string]any
	if err := t.reg.Post(ctx, "/v1/tax/records", "", rec, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// provisionTaxisnet creates a citizen's Taxisnet account.
func (t taxis) provisionTaxisnet(ctx context.Context, afm, fullName, email, password string) (map[string]any, error) {
	var out map[string]any
	body := map[string]any{"afm": afm, "fullName": fullName, "email": email, "password": password}
	if err := t.reg.Post(ctx, "/v1/taxisnet/accounts", "", body, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// notInRegistry is the outcome the ΑΑΔΕ endorses when the registry answers that
// this ΑΦΜ is not a taxpayer. It is a verified fact, reached only on a definite
// answer — never on a failure to ask.
func notInRegistry() TaxResult {
	return TaxResult{
		Found:         false,
		Status:        "REJECTED",
		RejectionCode: "NOT_IN_TAX_REGISTRY",
	}
}

// taxisnetProxy forwards /oauth/* to the ΑΑΔΕ's Taxisnet identity provider,
// which now runs inside the registry service because its entire state is the
// taxisnet_accounts table.
//
// A verbatim reverse proxy, not a reimplementation: the citizen's browser must
// keep seeing the SAME origin, the SAME redirect_uri allowlist and the SAME
// cookies as before, or every existing farmer-portal login breaks and the
// OAuth redirect_uri registration (which is matched exactly) becomes wrong.
// The farmer portal cannot tell that the IdP moved process.
//
// These routes are already exempt from Keycloak in httpapi's authz — a citizen
// logging in has no staff token by definition.
func taxisnetProxy(s *svc.Service) func(*http.ServeMux) {
	base := strings.TrimRight(os.Getenv("REGISTRY_URL"), "/")
	target, err := url.Parse(base)
	if err != nil || base == "" {
		s.Log.Error("cannot build the Taxisnet proxy: REGISTRY_URL is %q (%v)", base, err)
		return nil
	}
	// #nosec G704 -- ο στόχος είναι το REGISTRY_URL από το rendered env αυτού του
	// φορέα (ένα όνομα container στο ιδιωτικό του δίκτυο), όχι τιμή που ελέγχει ο
	// καλών. Κανένα δεδομένο αιτήματος δεν φτάνει σε αυτό το URL — ο proxy απλώς
	// προωθεί το /oauth/* στο μητρώο που ήδη εμπιστευόμαστε.
	proxy := httputil.NewSingleHostReverseProxy(target)
	proxy.ErrorHandler = func(w http.ResponseWriter, _ *http.Request, e error) {
		// A citizen sees a plain 503 rather than a stack trace; the operator sees
		// the cause. Silently returning a login page would be worse: the citizen
		// would keep entering credentials into something that cannot verify them.
		s.Log.Error("Taxisnet IdP unreachable: %v", e)
		http.Error(w, "Η υπηρεσία Taxisnet δεν είναι προσωρινά διαθέσιμη.", http.StatusServiceUnavailable)
	}
	return func(mux *http.ServeMux) {
		mux.Handle("/oauth/", proxy)
		s.Log.Info("Taxisnet IdP proxied → %s/oauth/*", base)
	}
}
