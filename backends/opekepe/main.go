// Command opekepe is the ΟΠΕΚΕΠΕ backend: the consortium orchestrator and ΛΠΙΣ
// (national LPIS) owner.
//
// Responsibilities:
//   - Entitlement flow: ΛΠΙΣ cross-check (RecordLPISConfirmation) and dual-control
//     issuance of entitlements (IssueEntitlements, AND OpekepeMSP+MinistryMSP).
//   - Subsidy flow: completeness validation, ΛΠΙΣ cross-check, collection of
//     authority validations, eligibility assessment (BES + KAP penalty), approval
//     decision (escalating high-value cases to the Ministry), and payment-order
//     issuance (IBAN → OPEKEPE↔Bank PDC).
//   - A cross-flow coordination gate so that subsidy eligibility is only assessed
//     once the farmer's entitlements have been issued.
//   - A read-only REST API for the dApp and administrators.
//
// It signs as OpekepeMSP and connects to peer0.opekepe.
package main

import (
	"opekepe/backends/internal/config"
	"opekepe/backends/internal/store"
	"opekepe/backends/internal/svc"
)

func main() {
	s, err := svc.Bootstrap("opekepe",
		"ΟΠΕΚΕΠΕ — Orchestration & ΛΠΙΣ Service",
		"National ΛΠΙΣ (Postgres) · orchestrator · endorses as OpekepeMSP")
	if err != nil {
		panic(err)
	}
	defer s.Close()

	ctx, cancel := svc.SignalContext()
	defer cancel()

	// Open OPEKEPE's national ΛΠΙΣ registry (nil ⇒ fall back to the fixtures).
	st, err := store.Open(ctx, s.Log)
	if err != nil {
		s.Log.Warn("ΛΠΙΣ DB unavailable (%v) — falling back to fixtures", err)
		st = nil
	}
	if st != nil {
		defer st.Close()
		if err := st.Migrate(ctx, "lpis"); err != nil {
			s.Log.Error("ΛΠΙΣ schema migration failed: %v", err)
		} else if err := st.Migrate(ctx, "registration"); err != nil {
			s.Log.Error("registration schema migration failed: %v", err)
		} else if err := st.SeedLPIS(ctx); err != nil {
			s.Log.Error("ΛΠΙΣ registry seed failed: %v", err)
		}
	}

	orch := NewOrchestrator(s, st)
	api := NewAPI(s, st)

	go api.Serve(ctx)
	go orch.RunCampaignScheduler(ctx) // auto-close due submission windows (hybrid deadline)

	s.Listen(ctx, config.EntitlementCC, orch.EntitlementHandler())
	s.Listen(ctx, config.SubsidyCC, orch.SubsidyHandler())

	s.Log.Info("orchestrator ready · entitlement wait budget %s · dual-endorse=%v", orch.entWait, orch.dualEndorse != nil)

	<-ctx.Done()
	s.Log.Info("shutdown signal received")
	s.Wait()
}
