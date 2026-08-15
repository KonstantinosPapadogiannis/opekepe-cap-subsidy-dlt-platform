package svc

import (
	"fmt"
	"net/http"
	"os"
	"time"
)

// HealthcheckMain lets a connector probe ITSELF.
//
// Run as `<binary> --healthcheck`, it asks its own /ready and exits 0 or 1. It
// must be the first thing main() calls: it does no Fabric work, opens no
// registry connection, and returns immediately when the flag is absent.
//
// # Why the binary and not wget
//
// A docker healthcheck runs INSIDE the container, so it can only use tools the
// image ships. This project's images do not agree on what those are, and cannot:
// most connectors are Alpine, but the ΟΠΕΚΕΠΕ one is Debian because it needs the
// glibc fabric-ca-client for farmer registration. A `wget` healthcheck therefore
// worked on five images and failed on the sixth with "executable file not found"
// — while the service behind it was serving perfectly. The container was marked
// unhealthy, everything with a depends_on waited forever, and the logs of the
// accused service showed nothing wrong, because nothing was.
//
// The binary is the one thing guaranteed to exist in its own image. Probing with
// it removes the whole class of problem instead of adding the missing tool to
// each base image and hoping the next base image also gets it.
func HealthcheckMain() {
	if len(os.Args) < 2 || os.Args[1] != "--healthcheck" {
		return
	}
	port := os.Getenv("API_PORT")
	if port == "" {
		port = "8090"
	}
	// /ready, not /ready/chain: the compose healthcheck must not depend on the
	// channel answering, or a reboot leaves the container permanently unhealthy
	// while its peer replays the ledger.
	url := fmt.Sprintf("http://127.0.0.1:%s/ready", port)
	client := &http.Client{Timeout: 4 * time.Second}
	// #nosec G704 -- 127.0.0.1 και μια θύρα από το API_PORT της ΙΔΙΑΣ διεργασίας:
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
