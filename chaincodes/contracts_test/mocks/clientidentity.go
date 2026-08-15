package mocks

import "github.com/hyperledger/fabric-chaincode-go/v2/pkg/cid"

// ClientIdentity implements cid.ClientIdentity for tests. Same embed-nil-and-
// override approach as Stub — only the methods the contracts under test call are
// overridden (GetMSPID, and GetAttributeValue for the afm-bound self-custody path).
type ClientIdentity struct {
	cid.ClientIdentity

	MSPID string
	// Attrs backs GetAttributeValue — e.g. {"afm": "800000001"} for a FarmersMSP
	// self-custody submission that reads its caller's certified ΑΦΜ attribute.
	Attrs map[string]string
}

func NewClientIdentity(mspID string) *ClientIdentity {
	return &ClientIdentity{MSPID: mspID, Attrs: map[string]string{}}
}

// WithAttr sets one certified attribute and returns the identity for chaining,
// e.g. mocks.NewClientIdentity("FarmersMSP").WithAttr("afm", "800000001").
func (c *ClientIdentity) WithAttr(name, value string) *ClientIdentity {
	if c.Attrs == nil {
		c.Attrs = map[string]string{}
	}
	c.Attrs[name] = value
	return c
}

func (c *ClientIdentity) GetMSPID() (string, error) {
	return c.MSPID, nil
}

// GetAttributeValue returns (value, found, nil), matching the real cid contract.
func (c *ClientIdentity) GetAttributeValue(name string) (string, bool, error) {
	v, ok := c.Attrs[name]
	return v, ok, nil
}
