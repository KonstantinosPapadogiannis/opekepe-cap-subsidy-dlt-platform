package models

import sharedmodels "OPEKEPE-HLF/chaincode/models"

// FarmerCategory είναι type alias του shared package — ίδιος τύπος σε επίπεδο Go.
type FarmerCategory = sharedmodels.FarmerCategory

const (
	FarmerProfessional = sharedmodels.FarmerProfessional
	FarmerYoung        = sharedmodels.FarmerYoung
)
