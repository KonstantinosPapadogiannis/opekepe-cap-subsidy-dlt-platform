package main

import (
	"log"

	"github.com/hyperledger/fabric-contract-api-go/v2/contractapi"

	"OPEKEPE-HLF/chaincode/subsidy-chaincode/contracts"
)

func main() {
	cc, err := contractapi.NewChaincode(
		&contracts.ApplicationContract{},
		&contracts.ValidationContract{},
		&contracts.EligibilityContract{},
		&contracts.ApprovalContract{},
		&contracts.PaymentContract{},
		&contracts.AuditContract{},
	)
	if err != nil {
		log.Panicf("failed to create subsidy-chaincode: %v", err)
	}
	if err := cc.Start(); err != nil {
		log.Panicf("failed to start subsidy-chaincode: %v", err)
	}
}
