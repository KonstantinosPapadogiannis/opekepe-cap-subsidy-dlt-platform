// Command euobserver is the EU Observer backend service.
//
// Role: committer-only audit node. The EU Observer endorses nothing and submits
// nothing — its peer merely commits and validates every block for independent
// oversight. This backend therefore runs ONLY the shared read-only REST API
// (internal/httpapi), answering observer-portal queries against EU Observer's own
// peer (EUObserverMSP). It never writes to the ledger and holds no write path.
package main

import (
	"context"

	"github.com/hyperledger/fabric-gateway/pkg/client"

	"opekepe/backends/internal/config"
	"opekepe/backends/internal/httpapi"
	"opekepe/backends/internal/svc"
)

func main() {
	// `<binary> --healthcheck` probes this process's own /ready and exits.
	// Must be first: it does no Fabric work and returns at once when absent.
	svc.HealthcheckMain()

	s, err := svc.Bootstrap("euobserver",
		"EU Observer — Audit & Oversight Service",
		"read-only committer · queries as EUObserverMSP")
	if err != nil {
		panic(err)
	}
	defer s.Close()

	ctx, cancel := svc.SignalContext()
	defer cancel()

	// EUObserver is audit-only and never acts on chain events, but Listen() must
	// still run so svc.Service broadcasts them to any connected observer-portal
	// SSE clients (see internal/sse.Hub). The handler is intentionally a no-op.
	s.Listen(ctx, config.EntitlementCC, func(context.Context, *client.ChaincodeEvent) {})
	s.Listen(ctx, config.SubsidyCC, func(context.Context, *client.ChaincodeEvent) {})

	// Read-only REST API for observer-portal — queries EU Observer's own peer.
	// No Submit: the observer neither endorses nor writes to the ledger.
	go httpapi.New(s.Conn, s.Events, s.Log, s.Key).Serve(ctx, nil)

	s.Log.Info("audit node ready · read-only · no endorsement, no writes")

	<-ctx.Done()
	s.Log.Info("shutdown signal received")
	s.Wait()
}
