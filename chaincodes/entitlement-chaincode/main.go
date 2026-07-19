package main

import (
	"log"
	"os"

	"github.com/hyperledger/fabric-chaincode-go/v2/shim"
	"github.com/hyperledger/fabric-contract-api-go/v2/contractapi"

	"OPEKEPE-HLF/chaincode/entitlement-chaincode/contracts"
)

func main() {
	cc, err := contractapi.NewChaincode(
		&contracts.FarmerContract{},
		&contracts.EntitlementCampaignContract{},
		&contracts.EntitlementRequestContract{},
		&contracts.EntitlementVerificationContract{},
		&contracts.EntitlementAllocationContract{},
		&contracts.EntitlementIssuanceContract{},
		&contracts.EntitlementQueryContract{},
	)
	if err != nil {
		log.Panicf("failed to create entitlement-chaincode: %v", err)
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
		log.Panicf("failed to start entitlement-chaincode server: %v", err)
	}
}
