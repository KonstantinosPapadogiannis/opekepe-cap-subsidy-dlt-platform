package models

// PaymentOrder εντολή πληρωμής που εκδίδει ο ΟΠΕΚΕΠΕ.
// State key: PAYMENT_ORDER::{applicationId}
//
// Το IBAN και τα τραπεζικά στοιχεία πάνε αποκλειστικά στο PDC (PaymentPrivate).
// Εδώ αποθηκεύεται μόνο το ποσό και η κατάσταση.
type PaymentOrder struct {
	DocType       string        `json:"docType"` // "payment_order"
	OrderID       string        `json:"orderId"` // = applicationId
	ApplicationID string        `json:"applicationId"`
	FarmerID      string        `json:"farmerId"`
	Amount        float64       `json:"amount"`   // από ApprovalDecision.ApprovedAmount
	Currency      string        `json:"currency"` // "EUR"
	Status        PaymentStatus `json:"status"`

	// Copy από EligibilityAssessment.SchemeAmounts για audit
	SchemeBreakdown map[string]float64 `json:"schemeBreakdown"`

	IssuedBy string `json:"issuedBy"` // "OpekepeMSP"
	IssuedAt string `json:"issuedAt"`
	// IBAN, τράπεζα, λογαριασμός → PDC CollectionBank
}

// PaymentRecord αποτέλεσμα εκτέλεσης πληρωμής από Τράπεζα.
// State key: PAYMENT_RECORD::{applicationId}
type PaymentRecord struct {
	DocType       string        `json:"docType"` // "payment_record"
	RecordID      string        `json:"recordId"` // = applicationId
	OrderID       string        `json:"orderId"`
	ApplicationID string        `json:"applicationId"`
	FarmerID      string        `json:"farmerId"`
	Status        PaymentStatus `json:"status"`

	// Συμπληρώνεται αν Status == EXECUTED
	ExecutedAmount float64 `json:"executedAmount,omitempty"`
	TransactionRef string  `json:"transactionRef,omitempty"` // bank reference number

	// Συμπληρώνεται αν Status == FAILED
	FailureCode   string `json:"failureCode,omitempty"`
	FailureReason string `json:"failureReason,omitempty"`

	ExecutedBy string `json:"executedBy"` // "BankMSP"
	ExecutedAt string `json:"executedAt"`
}

// PaymentPrivate αποθηκεύεται ΜΟΝΟ στο opekepe-bank-collection.
// PDC key: PAYMENT_PRIVATE::{applicationId}
type PaymentPrivate struct {
	OrderID       string `json:"orderId"`
	IBAN          string `json:"iban"`
	BankName      string `json:"bankName"`
	AccountHolder string `json:"accountHolder"`
}
