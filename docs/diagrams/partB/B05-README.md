# Figure 5 — chaincode to contracts (InvokeChaincode)

Print-ready: `B05-chaincode-contracts.png` (also `.svg`).
Open the SVG in diagrams.net (`File → Open`) to move waypoints; style is Visual Paradigm cyan.

## What the code actually does

Fifteen registered contracts (`NewChaincode` in each `main.go`). `helpers.go` is not a contract.

| Caller chaincode | Caller contract | `InvokeChaincode` name | Argument | Callee |
|---|---|---|---|---|
| entitlement-chaincode | FarmerContract | policy-chaincode | PolicyContract:GetActivePolicy | PolicyContract |
| entitlement-chaincode | EntitlementAllocationContract | policy-chaincode | PolicyContract:GetActivePolicy | PolicyContract |
| subsidy-chaincode | EligibilityContract | policy-chaincode | PolicyContract:GetActivePolicy | PolicyContract |
| subsidy-chaincode | EligibilityContract | entitlement-chaincode | EntitlementQueryContract:GetFarmerEntitlements | EntitlementQueryContract |
| subsidy-chaincode | EligibilityContract | entitlement-chaincode | FarmerContract:GetFarmer | FarmerContract |
| subsidy-chaincode | ApplicationContract | entitlement-chaincode | FarmerContract:GetFarmer | FarmerContract |

FarmerContract treats a missing policy as best-effort (registration). Eligibility and allocation are fail-closed.

Channel: `subsidychannel`. Active policy example: `CAP-2026-v1` (`POLICY::ACTIVE`).

Thesis caption (Greek, unchanged): chaincode → contracts, fifteen contracts, InvokeChaincode.
