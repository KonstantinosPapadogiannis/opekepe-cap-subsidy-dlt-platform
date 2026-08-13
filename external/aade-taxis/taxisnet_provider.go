package main

import (
	"context"
	"os"
	"strings"

	"opekepe/external/aade-taxis/oauth"
	"opekepe/external/aade-taxis/store"
	"opekepe/external/internal/logx"
)

// taxisnetProvider is the pluggable citizen-IdP backend behind the Taxisnet-mock
// OAuth server. TAXISNET_MODE selects the implementation:
//
//	local — our own account store: ΑΦΜ + bcrypt password  [default]
//	gsis  — delegate to the real GSIS/Taxisnet OAuth       (scaffold)
//
// Keeping both behind one interface means going live with GSIS is a config
// change, not a rewrite of the OPEKEPE registration flow.
type taxisnetProvider interface {
	authenticate(afm, password string) (*oauth.UserInfo, error)
	activate(afm, fullName, email, password string) error
}

func newTaxisnetProvider(log *logx.Logger, st *store.Store) taxisnetProvider {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("TAXISNET_MODE"))) {
	case "gsis":
		log.Info("Taxisnet IdP mode: gsis (external delegation scaffold)")
		return newGSISProvider(log)
	default:
		log.Info("Taxisnet IdP mode: local (bcrypt account store)")
		return &localTaxisnetProvider{st: st}
	}
}

// localTaxisnetProvider authenticates against the taxisnet_accounts table.
type localTaxisnetProvider struct{ st *store.Store }

func (p *localTaxisnetProvider) authenticate(afm, password string) (*oauth.UserInfo, error) {
	acct, err := p.st.VerifyTaxisnetLogin(context.Background(), afm, password)
	if err != nil {
		return nil, err
	}
	return userInfoFromAccount(acct), nil
}

func (p *localTaxisnetProvider) activate(afm, fullName, email, password string) error {
	return p.st.ActivateTaxisnetAccount(context.Background(), afm, fullName, email, password)
}

// userInfoFromAccount maps a stored identity to the OAuth profile, filling sane
// defaults so the token always carries a name/email even for sparse records.
func userInfoFromAccount(a *store.TaxisnetAccount) *oauth.UserInfo {
	name := a.FullName
	if name == "" {
		name = "Πολίτης " + a.AFM
	}
	email := a.Email
	if email == "" {
		email = a.AFM + "@citizen.gov.gr"
	}
	return &oauth.UserInfo{
		Sub:   "taxisnet:" + a.AFM,
		AFM:   a.AFM,
		Name:  name,
		Email: email,
	}
}
