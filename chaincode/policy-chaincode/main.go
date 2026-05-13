package main

import (
	"log"

	"github.com/hyperledger/fabric-contract-api-go/v2/contractapi"

	"OPEKEPE-HLF/chaincode/policy-chaincode/contracts"
)

func main() {
	cc, err := contractapi.NewChaincode(&contracts.PolicyContract{})
	if err != nil {
		log.Panicf("failed to create policy-chaincode: %v", err)
	}
	if err := cc.Start(); err != nil {
		log.Panicf("failed to start policy-chaincode: %v", err)
	}
}
