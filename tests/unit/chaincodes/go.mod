module opekepe-tests/unit/chaincodes

go 1.25.0

toolchain go1.25.12

require (
	OPEKEPE-HLF/chaincode v0.0.0-00010101000000-000000000000
	github.com/hyperledger/fabric-chaincode-go/v2 v2.0.0-20240618210511-f7903324a8af
	github.com/hyperledger/fabric-contract-api-go/v2 v2.0.0
	github.com/hyperledger/fabric-protos-go-apiv2 v0.3.3
	google.golang.org/protobuf v1.36.10
)

require (
	github.com/go-openapi/jsonpointer v0.21.0 // indirect
	github.com/go-openapi/jsonreference v0.21.0 // indirect
	github.com/go-openapi/spec v0.21.0 // indirect
	github.com/go-openapi/swag v0.23.0 // indirect
	github.com/gobuffalo/envy v1.10.2 // indirect
	github.com/gobuffalo/packd v1.0.2 // indirect
	github.com/gobuffalo/packr v1.30.1 // indirect
	github.com/joho/godotenv v1.5.1 // indirect
	github.com/josharian/intern v1.0.0 // indirect
	github.com/mailru/easyjson v0.7.7 // indirect
	github.com/rogpeppe/go-internal v1.12.0 // indirect
	github.com/xeipuuv/gojsonpointer v0.0.0-20190905194746-02993c407bfb // indirect
	github.com/xeipuuv/gojsonreference v0.0.0-20180127040603-bd5ef7bd5415 // indirect
	github.com/xeipuuv/gojsonschema v1.2.0 // indirect
	golang.org/x/mod v0.35.0 // indirect
	golang.org/x/net v0.55.0 // indirect
	golang.org/x/sys v0.45.0 // indirect
	golang.org/x/text v0.37.0 // indirect
	google.golang.org/genproto/googleapis/rpc v0.0.0-20251202230838-ff82c1b0f217 // indirect
	google.golang.org/grpc v1.79.3 // indirect
	gopkg.in/yaml.v3 v3.0.1 // indirect
)

// Πάντα εδώ, ΠΟΤΕ διανεμημένο ως πραγματικό module dependency — δείχνει στο
// τοπικό ../../../chaincodes για να μην χρειάζεται να δημοσιευτεί/tagged.
replace OPEKEPE-HLF/chaincode => ../../../chaincodes
