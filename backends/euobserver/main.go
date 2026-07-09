// Command euobserver is the EU Observer backend service.
//
// Role: committer-only audit node. The EU Observer endorses nothing and submits
// nothing — its peer merely commits and validates every block for independent
// oversight. This backend therefore runs ONLY the shared read-only REST API
// (internal/httpapi), answering observer-portal queries against EU Observer's own
// peer (EUObserverMSP). It never writes to the ledger and holds no write path.
package main

import (
	"opekepe/backends/internal/httpapi"
	"opekepe/backends/internal/svc"
)

func main() {
	s, err := svc.Bootstrap("euobserver",
		"EU Observer — Audit & Oversight Service",
		"read-only committer · queries as EUObserverMSP")
	if err != nil {
		panic(err)
	}
	defer s.Close()

	ctx, cancel := svc.SignalContext()
	defer cancel()

	// Read-only REST API for observer-portal — queries EU Observer's own peer.
	// No s.Listen / no Submit: the observer neither endorses nor writes.
	go httpapi.New(s).Serve(ctx, nil)

	s.Log.Info("audit node ready · read-only · no endorsement, no writes")

	<-ctx.Done()
	s.Log.Info("shutdown signal received")
	s.Wait()
}
