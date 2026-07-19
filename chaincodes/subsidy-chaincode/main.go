package main

import (
	"log"
	"os"

	"github.com/hyperledger/fabric-chaincode-go/v2/shim"
	"github.com/hyperledger/fabric-contract-api-go/v2/contractapi"

	"OPEKEPE-HLF/chaincode/subsidy-chaincode/contracts"
)

func main() {
	cc, err := contractapi.NewChaincode(
		&contracts.SubsidyCampaignContract{},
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

	server := &shim.ChaincodeServer{
		CCID:    os.Getenv("CORE_CHAINCODE_ID_NAME"),
		Address: os.Getenv("CORE_CHAINCODE_ADDRESS"),
		CC:      cc,
		TLSProps: shim.TLSProperties{
			Disabled: true,
		},
	}

	if err := server.Start(); err != nil {
		log.Panicf("failed to start subsidy-chaincode server: %v", err)
	}
}
