package httpsrv

import (
	"fmt"
	"net/http"
	"os"
	"time"
)

// HealthcheckMain lets a registry probe ITSELF.
//
// Run as `<binary> --healthcheck`, it asks its own /v1/ready and exits 0 or 1.
// Must be the first thing main() calls: it opens no database and returns
// immediately when the flag is absent.
//
// Same reasoning as the connector side (backends/internal/svc/healthcheck.go):
// a docker healthcheck can only use tools the image ships, the images in this
// project do not agree on which tools those are, and the binary is the one thing
// guaranteed to be present in its own image. It also keeps the door open to a
// distroless runtime later — nothing about the probe would have to change.
func HealthcheckMain() {
	if len(os.Args) < 2 || os.Args[1] != "--healthcheck" {
		return
	}
	port := os.Getenv("REGISTRY_PORT")
	if port == "" {
		port = "8100"
	}
	url := fmt.Sprintf("http://127.0.0.1:%s/v1/ready", port)
	client := &http.Client{Timeout: 4 * time.Second}
	// #nosec G704 -- 127.0.0.1 και μια θύρα από το REGISTRY_PORT της ΙΔΙΑΣ διεργασίας:
	// η υπηρεσία ρωτάει τον εαυτό της. Δεν υπάρχει είσοδος χρήστη πουθενά εδώ.
	resp, err := client.Get(url)
	if err != nil {
		fmt.Fprintf(os.Stderr, "healthcheck: %v\n", err)
		os.Exit(1)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		fmt.Fprintf(os.Stderr, "healthcheck: %s returned %d\n", url, resp.StatusCode)
		os.Exit(1)
	}
	os.Exit(0)
}
