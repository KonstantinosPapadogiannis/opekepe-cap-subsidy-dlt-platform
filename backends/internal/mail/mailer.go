// Package mail sends transactional emails via SMTP (Mailpit in dev).
package mail

import (
	"bytes"
	"fmt"
	"net/smtp"
	"os"
	"strconv"
)

// Config holds SMTP connection settings from environment.
type Config struct {
	Host string
	Port int
	From string
}

// LoadConfig reads SMTP_HOST, SMTP_PORT, MAIL_FROM (defaults for Mailpit dev).
func LoadConfig() Config {
	host := os.Getenv("SMTP_HOST")
	if host == "" {
		host = "mailpit"
	}
	port := 1025
	if p := os.Getenv("SMTP_PORT"); p != "" {
		if v, err := strconv.Atoi(p); err == nil {
			port = v
		}
	}
	from := os.Getenv("MAIL_FROM")
	if from == "" {
		from = "noreply@opekepe.gov.gr"
	}
	return Config{Host: host, Port: port, From: from}
}

// SendRegistrationApproved emails the farmer their one-time enrollment secret.
func SendRegistrationApproved(cfg Config, to, afm, secret, portalURL string) error {
	subject := "ΟΠΕΚΕΠΕ — Εγκρίθηκε η αίτηση εγγραφής σας"
	enrollURL := portalURL + "/enroll?afm=" + afm
	body := fmt.Sprintf(`Η αίτησή σας για εγγραφή στην ψηφιακή πύλη ΟΠΕΚΕΠΕ εγκρίθηκε.

Στοιχεία εγγραφής:
  ΑΦΜ:                    %s
  Κωδικός (μία χρήση):    %s

Συνεχίστε στην πύλη για να δημιουργήσετε το ψηφιακό σας πιστοποιητικό:
  %s

Ο κωδικός ισχύει μία φορά. Μην τον κοινοποιήσετε σε τρίτους.

— Οργανισμός Πληρωμών & Ελέγχου Κοινοτικών Ενισχύσεων (ΟΠΕΚΕΠΕ)
`, afm, secret, enrollURL)

	return send(cfg, to, subject, body)
}

// SendRegistrationRejected notifies the farmer that their onboarding application was
// rejected, with the reason the OPEKEPE officer recorded — most often a diploma that
// does not belong to the applicant or is not a degree at all. Without this the farmer
// is left on the "under review" screen indefinitely with no way to learn the outcome.
func SendRegistrationRejected(cfg Config, to, afm, reason string) error {
	subject := "ΟΠΕΚΕΠΕ — Απόρριψη αίτησης εγγραφής"
	if reason == "" {
		reason = "Δεν πληρούνται οι προϋποθέσεις εγγραφής."
	}
	body := fmt.Sprintf(`Η αίτησή σας για εγγραφή στην ψηφιακή πύλη ΟΠΕΚΕΠΕ ΔΕΝ εγκρίθηκε.

Στοιχεία:
  ΑΦΜ:            %s
  Αιτιολογία:      %s

Εφόσον διορθώσετε τα στοιχεία ή τα δικαιολογητικά σας, μπορείτε να υποβάλετε νέα
αίτηση εγγραφής. Για διευκρινίσεις απευθυνθείτε στην αρμόδια υπηρεσία του ΟΠΕΚΕΠΕ.

— Οργανισμός Πληρωμών & Ελέγχου Κοινοτικών Ενισχύσεων (ΟΠΕΚΕΠΕ)
`, afm, reason)

	return send(cfg, to, subject, body)
}

// SendRecoveryApproved emails a farmer a fresh one-time enrollment secret after a
// wallet-recovery request (lost device, no local backup). The OLD identity was
// already deactivated on-chain before this is sent — the secret re-enrolls the
// SAME ΑΦΜ/FabricID with a brand new keypair.
func SendRecoveryApproved(cfg Config, to, afm, secret, portalURL string) error {
	subject := "ΟΠΕΚΕΠΕ — Εγκρίθηκε το αίτημα ανάκτησης πρόσβασης"
	recoverURL := portalURL + "/recover?afm=" + afm
	body := fmt.Sprintf(`Το αίτημά σας για ανάκτηση πρόσβασης στην ψηφιακή πύλη ΟΠΕΚΕΠΕ εγκρίθηκε.

Η προηγούμενη ψηφιακή ταυτότητα απενεργοποιήθηκε — δεν μπορεί πλέον να χρησιμοποιηθεί
για υποβολές. Θα δημιουργήσετε ΝΕΟ ψηφιακό πιστοποιητικό με τα παρακάτω στοιχεία:

Στοιχεία ανάκτησης:
  ΑΦΜ:                    %s
  Κωδικός (μία χρήση):    %s

Συνεχίστε στην πύλη για να δημιουργήσετε το νέο ψηφιακό σας πιστοποιητικό:
  %s

Το ιστορικό, τα δικαιώματα και οι αιτήσεις σας (ΕΑΕ) παραμένουν αμετάβλητα — είναι
συνδεδεμένα με το ΑΦΜ σας, όχι με τη συσκευή ή το πιστοποιητικό.

Ο κωδικός ισχύει μία φορά. Μην τον κοινοποιήσετε σε τρίτους.

— Οργανισμός Πληρωμών & Ελέγχου Κοινοτικών Ενισχύσεων (ΟΠΕΚΕΠΕ)
`, afm, secret, recoverURL)

	return send(cfg, to, subject, body)
}

// SendEntitlementsIssued notifies the farmer that their ΚΑΠ entitlements were
// approved and issued, with the exact count, any young-farmer bonus, and value.
func SendEntitlementsIssued(cfg Config, to, afm, kapPeriod string, total, bonus int, unitValue, totalValue float64, portalURL string) error {
	subject := "ΟΠΕΚΕΠΕ — Εγκρίθηκαν τα δικαιώματα βασικής ενίσχυσης"
	bonusLine := ""
	if bonus > 0 {
		bonusLine = fmt.Sprintf("  Εκ των οποίων bonus (Νέος Αγρότης):  %d\n", bonus)
	}
	body := fmt.Sprintf(`Η αίτηση χορήγησης δικαιωμάτων βασικής ενίσχυσης εγκρίθηκε.

Στοιχεία έκδοσης:
  ΑΦΜ:                                %s
  Περίοδος ΚΑΠ:                        %s
  Αριθμός δικαιωμάτων:                 %d
%s  Αξία ανά δικαίωμα:                   €%.2f
  Συνολική αξία δικαιωμάτων:           €%.2f

Τα δικαιώματά σας είναι πλέον ενεργά. Μπορείτε να υποβάλετε την Ενιαία Αίτηση
Ενίσχυσης (ΕΑΕ) για να τα ενεργοποιήσετε προς πληρωμή:
  %s

— Οργανισμός Πληρωμών & Ελέγχου Κοινοτικών Ενισχύσεων (ΟΠΕΚΕΠΕ)
`, afm, kapPeriod, total, bonusLine, unitValue, totalValue, portalURL)
	return send(cfg, to, subject, body)
}

// SendEntitlementsRejected notifies the farmer their entitlement request was
// rejected, with the reason so they can correct and reapply.
func SendEntitlementsRejected(cfg Config, to, afm, kapPeriod, reason string) error {
	subject := "ΟΠΕΚΕΠΕ — Απόρριψη αίτησης δικαιωμάτων βασικής ενίσχυσης"
	if reason == "" {
		reason = "Δεν πληρούνται οι προϋποθέσεις επιλεξιμότητας."
	}
	body := fmt.Sprintf(`Η αίτηση χορήγησης δικαιωμάτων βασικής ενίσχυσης ΔΕΝ εγκρίθηκε.

Στοιχεία:
  ΑΦΜ:            %s
  Περίοδος ΚΑΠ:    %s
  Αιτιολογία:      %s

Εφόσον διαφωνείτε ή διορθώσετε τα στοιχεία σας, μπορείτε να υποβάλετε νέα αίτηση
ή να απευθυνθείτε στην αρμόδια υπηρεσία του ΟΠΕΚΕΠΕ.

— Οργανισμός Πληρωμών & Ελέγχου Κοινοτικών Ενισχύσεων (ΟΠΕΚΕΠΕ)
`, afm, kapPeriod, reason)
	return send(cfg, to, subject, body)
}

// SendPaymentExecuted notifies the farmer that the bank executed the payment
// for their application. The amount is deliberately NOT included: OPEKEPE only
// issues the payment order (ΑΦΜ + amount to the bank), it never sees the bank's
// executed transfer confirmation in a form it is authorised to disclose — the
// exact amount reaches the farmer via their own bank account statement.
func SendPaymentExecuted(cfg Config, to, afm, applicationID, transactionRef, portalURL string) error {
	subject := "ΟΠΕΚΕΠΕ — Εκτελέστηκε η πληρωμή της αίτησής σας"
	statusURL := portalURL + "/applications/" + applicationID
	body := fmt.Sprintf(`Η πληρωμή της Ενιαίας Αίτησης Ενίσχυσης (ΕΑΕ) που είχατε υποβάλει εκτελέστηκε
επιτυχώς από τη συνεργαζόμενη τράπεζα.

Στοιχεία:
  ΑΦΜ:                  %s
  Αριθμός αίτησης:      %s
  Κωδικός συναλλαγής:   %s

Το ακριβές ποσό της πληρωμής εμφανίζεται στην κίνηση του τραπεζικού σας
λογαριασμού. Για την πλήρη κατάσταση της αίτησής σας, επισκεφθείτε την πύλη:
  %s

— Οργανισμός Πληρωμών & Ελέγχου Κοινοτικών Ενισχύσεων (ΟΠΕΚΕΠΕ)
`, afm, applicationID, transactionRef, statusURL)
	return send(cfg, to, subject, body)
}

// send builds a plain-text UTF-8 message and delivers it over SMTP.
func send(cfg Config, to, subject, body string) error {
	var buf bytes.Buffer
	buf.WriteString("From: " + cfg.From + "\r\n")
	buf.WriteString("To: " + to + "\r\n")
	buf.WriteString("Subject: " + subject + "\r\n")
	buf.WriteString("MIME-Version: 1.0\r\n")
	buf.WriteString("Content-Type: text/plain; charset=UTF-8\r\n")
	buf.WriteString("\r\n")
	buf.WriteString(body)

	addr := fmt.Sprintf("%s:%d", cfg.Host, cfg.Port)
	return smtp.SendMail(addr, nil, cfg.From, []string{to}, buf.Bytes())
}
