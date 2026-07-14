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
