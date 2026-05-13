package models

// FarmerCategory χρησιμοποιείται για την κατηγοριοποίηση αγρότη.
// Οι τιμές πρέπει να συμπίπτουν με τις σταθερές του policy-chaincode
// (string ισότητα — δεν χρειάζεται type identity μεταξύ chaincodes).
type FarmerCategory string

const (
	FarmerProfessional FarmerCategory = "PROFESSIONAL"
	FarmerYoung        FarmerCategory = "YOUNG"
)
