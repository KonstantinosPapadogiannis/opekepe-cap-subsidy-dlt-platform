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
	"github.com/opekepe/backends/internal/config"
	"github.com/opekepe/backends/internal/svc"
)

func main() {
	s, err := svc.Bootstrap("opekepe",
		"ΟΠΕΚΕΠΕ — Orchestration & ΛΠΙΣ Service",
		"Mock ΛΠΙΣ · orchestrator · endorses as OpekepeMSP")
	if err != nil {
		panic(err)
	}
	defer s.Close()

	ctx, cancel := svc.SignalContext()
	defer cancel()

	orch := NewOrchestrator(s)
	api := NewAPI(s)

	go api.Serve(ctx)

	s.Listen(ctx, config.EntitlementCC, orch.EntitlementHandler())
	s.Listen(ctx, config.SubsidyCC, orch.SubsidyHandler())

	s.Log.Info("orchestrator ready · entitlement wait budget %s · dual-endorse=%v", orch.entWait, orch.dualEndorse != nil)

	<-ctx.Done()
	s.Log.Info("shutdown signal received")
	s.Wait()
}
