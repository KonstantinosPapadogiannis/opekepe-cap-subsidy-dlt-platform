package main

import (
	"errors"
	"os"

	"opekepe/external/aade-taxis/oauth"
	"opekepe/external/internal/logx"
)

// gsisProvider is a scaffold for delegating citizen authentication to the real
// GSIS / TaxisNet OAuth2 service (the production "κωδικοί TaxisNet"). It is
// deliberately NOT wired to a live endpoint here: a real integration redirects
// the browser to the GSIS authorize URL and exchanges the returned code for the
// citizen profile — it never sees the password locally. Going live means:
//
//  1. set GSIS_AUTHORIZE_URL / GSIS_TOKEN_URL / GSIS_CLIENT_ID / GSIS_CLIENT_SECRET
//  2. replace the local login page with a redirect to authorizeURL
//  3. exchange the code at tokenURL and map the GSIS profile to oauth.UserInfo
//
// Until then, selecting TAXISNET_MODE=gsis returns a clear "not configured"
// error so the misconfiguration is obvious rather than silently insecure.
type gsisProvider struct {
	authorizeURL string
	tokenURL     string
	clientID     string
	clientSecret string
	log          *logx.Logger
}

func newGSISProvider(log *logx.Logger) *gsisProvider {
	return &gsisProvider{
		authorizeURL: os.Getenv("GSIS_AUTHORIZE_URL"),
		tokenURL:     os.Getenv("GSIS_TOKEN_URL"),
		clientID:     os.Getenv("GSIS_CLIENT_ID"),
		clientSecret: os.Getenv("GSIS_CLIENT_SECRET"),
		log:          log,
	}
}

var errGSISNotConfigured = errors.New("η σύνδεση με το πραγματικό GSIS/Taxisnet δεν έχει ρυθμιστεί σε αυτό το περιβάλλον")

func (p *gsisProvider) authenticate(afm, password string) (*oauth.UserInfo, error) {
	return nil, errGSISNotConfigured
}

func (p *gsisProvider) activate(afm, fullName, email, password string) error {
	return errGSISNotConfigured
}
