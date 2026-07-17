package fabric

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"opekepe/backends/internal/config"
)

// FarmerCARegister registers (or resets) a farmer identity on the FarmersMSP CA.
// Returns fabricID and the one-time enrollment secret.
func FarmerCARegister(afm, category string) (fabricID, secret string, err error) {
	if category == "" {
		category = "PROFESSIONAL"
	}
	// afm/category are interpolated into a comma-separated --id.attrs string below;
	// an unsanitized value (e.g. category="PROFESSIONAL,hf.Revoker=true") could inject
	// extra CA attributes onto the issued identity. Reject anything that isn't a plain
	// AFM digit string or one of the two known farmer categories.
	if !isDigits(afm) {
		return "", "", fmt.Errorf("invalid AFM %q", afm)
	}
	if category != "PROFESSIONAL" && category != "YOUNG" {
		return "", "", fmt.Errorf("invalid farmer category %q", category)
	}
	fabricID = "farmer_" + afm
	secret, err = newEnrollmentSecret()
	if err != nil {
		return "", "", err
	}

	caURL := os.Getenv("FARMERS_CA_URL")
	if caURL == "" {
		caURL = "https://ca.farmers:7054"
	}
	caURL = strings.TrimRight(caURL, "/")

	org, err := config.Org("opekepe")
	if err != nil {
		return "", "", err
	}
	networkDir, err := config.NetworkDir(org.OrgDir)
	if err != nil {
		return "", "", err
	}

	orgRoot := filepath.Join(networkDir, "organizations")
	caCertPath := filepath.Join(orgRoot, "fabric-ca", "farmers", "ca-cert.pem")
	caAdminMSP := filepath.Join(orgRoot, "farmersMSP", "ca-admin", "msp")

	caClient := os.Getenv("FABRIC_CA_CLIENT_BIN")
	if caClient == "" {
		caClient = "fabric-ca-client"
	}

	attrs := fmt.Sprintf(
		"afm=%s:ecert,category=%s:ecert,role=farmer:ecert,hf.Revoker=false",
		afm, category,
	)

	out, runErr := runFabricCAClient(caClient, orgRoot, "register",
		"--caname", "ca.farmers",
		"--tls.certfiles", caCertPath,
		"--id.name", fabricID,
		"--id.secret", secret,
		"--id.type", "client",
		"--id.attrs", attrs,
		"--url", caURL,
		"--mspdir", caAdminMSP,
	)
	if runErr == nil {
		return fabricID, secret, nil
	}

	outStr := string(out)
	if strings.Contains(outStr, "already registered") {
		modOut, modErr := runFabricCAClient(caClient, orgRoot, "identity", "modify", fabricID,
			"--secret", secret,
			"--caname", "ca.farmers",
			"--tls.certfiles", caCertPath,
			"--url", caURL,
			"--mspdir", caAdminMSP,
		)
		if modErr != nil {
			return "", "", fmt.Errorf("CA identity modify: %w: %s", modErr, string(modOut))
		}
		return fabricID, secret, nil
	}

	if strings.Contains(strings.ToLower(outStr), "error") || strings.Contains(strings.ToLower(outStr), "failure") {
		return "", "", fmt.Errorf("CA register failed: %s", outStr)
	}
	if runErr != nil {
		return "", "", fmt.Errorf("CA register: %w: %s", runErr, outStr)
	}
	return fabricID, secret, nil
}

func runFabricCAClient(bin, clientHome string, args ...string) ([]byte, error) {
	// args is passed as an argv slice (no shell), so there is no shell-injection
	// vector here; bin comes from FABRIC_CA_CLIENT_BIN or the hardcoded default,
	// never from request input. The one real risk — afm/category breaking the
	// --id.attrs value syntax — is validated in FarmerCARegister before this runs.
	cmd := exec.Command(bin, args...) // #nosec G702 G204 -- argv exec, no shell; bin is a fixed default/env path and args are validated by the caller
	cmd.Env = append(os.Environ(), "FABRIC_CA_CLIENT_HOME="+clientHome)
	return cmd.CombinedOutput()
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func newEnrollmentSecret() (string, error) {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return "tmp-" + hex.EncodeToString(b), nil
}
