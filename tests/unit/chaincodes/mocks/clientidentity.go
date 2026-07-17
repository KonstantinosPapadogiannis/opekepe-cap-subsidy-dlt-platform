package mocks

import "github.com/hyperledger/fabric-chaincode-go/v2/pkg/cid"

// ClientIdentity implements cid.ClientIdentity for tests. Same embed-nil-and-
// override approach as Stub — only GetMSPID is needed by the contracts under test.
type ClientIdentity struct {
	cid.ClientIdentity

	MSPID string
}

func NewClientIdentity(mspID string) *ClientIdentity {
	return &ClientIdentity{MSPID: mspID}
}

func (c *ClientIdentity) GetMSPID() (string, error) {
	return c.MSPID, nil
}
