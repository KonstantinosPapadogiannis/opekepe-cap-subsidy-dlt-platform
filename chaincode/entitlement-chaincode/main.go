package main

import (
	"log"

	"github.com/hyperledger/fabric-contract-api-go/v2/contractapi"

	"OPEKEPE-HLF/chaincode/entitlement-chaincode/contracts"
)

func main() {
	cc, err := contractapi.NewChaincode(
		&contracts.EntitlementRequestContract{},
		&contracts.EntitlementVerificationContract{},
		&contracts.EntitlementAllocationContract{},
		&contracts.EntitlementIssuanceContract{},
		&contracts.EntitlementTransferContract{},
		&contracts.EntitlementQueryContract{},
	)
	if err != nil {
		log.Panicf("failed to create entitlement-chaincode: %v", err)
	}
	if err := cc.Start(); err != nil {
		log.Panicf("failed to start entitlement-chaincode: %v", err)
	}
}
