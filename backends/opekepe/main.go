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
	"opekepe/backends/internal/regclient"
	"opekepe/backends/internal/svc"
)

func main() {
	// `<binary> --healthcheck` probes this process's own /ready and exits.
	// Must be first: it does no Fabric work and returns at once when absent.
	svc.HealthcheckMain()

	s, err := svc.Bootstrap("opekepe",
		"ΟΠΕΚΕΠΕ — Orchestration & ΛΠΙΣ Service",
		"National ΛΠΙΣ (Postgres) · orchestrator · endorses as OpekepeMSP")
	if err != nil {
		panic(err)
	}
	defer s.Close()

	ctx, cancel := svc.SignalContext()
	defer cancel()

	// Reach ΟΠΕΚΕΠΕ's own back-office (national ΛΠΙΣ + registration workbench).
	// Mandatory: the orchestrator cannot cross-check land or approve a farmer
	// against records it cannot read.
	reg, err := regclient.New(s.Log)
	if err != nil {
		s.Log.Error("ΛΠΙΣ / registration registry not configured: %v", err)
		panic(err)
	}
	s.Log.Info("ΛΠΙΣ + registration registry: %s", reg.BaseURL())
	bo := backoffice{reg: reg}

	orch := NewOrchestrator(s, bo)
	api := NewAPI(s, bo)

	go api.Serve(ctx)
	go orch.RunCampaignScheduler(ctx) // auto-close due submission windows (hybrid deadline)

	s.Listen(ctx, config.EntitlementCC, orch.EntitlementHandler())
	s.Listen(ctx, config.SubsidyCC, orch.SubsidyHandler())

	s.Log.Info("orchestrator ready · entitlement wait budget %s · dual-endorse=%v", orch.entWait, orch.dualEndorse != nil)

	<-ctx.Done()
	s.Log.Info("shutdown signal received")
	s.Wait()
}
