package mail

import (
	"bufio"
	"net"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeSMTP starts a minimal in-process SMTP server on an ephemeral port that speaks
// just enough of the protocol for net/smtp.SendMail to complete, capturing each
// delivered message's DATA. This exercises the REAL send() path (headers, MIME,
// smtp.SendMail) rather than mocking it — the same spirit as store_test.go using a
// real local Postgres.
func fakeSMTP(t *testing.T) (Config, func() []string) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	var mu sync.Mutex
	var msgs []string

	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go handleSMTP(conn, &mu, &msgs)
		}
	}()
	t.Cleanup(func() { _ = ln.Close() })

	addr := ln.Addr().(*net.TCPAddr)
	cfg := Config{Host: "127.0.0.1", Port: addr.Port, From: "noreply@test.opekepe.local"}
	return cfg, func() []string {
		mu.Lock()
		defer mu.Unlock()
		out := make([]string, len(msgs))
		copy(out, msgs)
		return out
	}
}

func handleSMTP(conn net.Conn, mu *sync.Mutex, msgs *[]string) {
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	br := bufio.NewReader(conn)
	w := func(s string) { _, _ = conn.Write([]byte(s + "\r\n")) }

	w("220 fake ESMTP ready")
	inData := false
	var data strings.Builder
	for {
		line, err := br.ReadString('\n')
		if err != nil {
			return
		}
		line = strings.TrimRight(line, "\r\n")
		if inData {
			if line == "." {
				inData = false
				mu.Lock()
				*msgs = append(*msgs, data.String())
				mu.Unlock()
				w("250 OK: queued")
				continue
			}
			data.WriteString(line + "\n")
			continue
		}
		switch {
		case strings.HasPrefix(line, "EHLO"), strings.HasPrefix(line, "HELO"):
			w("250 Hello") // single-line 250 → advertise no extensions (no STARTTLS/AUTH)
		case line == "DATA":
			w("354 Start mail input; end with <CRLF>.<CRLF>")
			inData = true
		case line == "QUIT":
			w("221 Bye")
			return
		default: // MAIL FROM, RCPT TO, RSET, …
			w("250 OK")
		}
	}
}

func TestSendRegistrationApproved(t *testing.T) {
	cfg, received := fakeSMTP(t)
	if err := SendRegistrationApproved(cfg, "farmer@example.gr", "800000001", "tmp-abcd1234", "http://localhost:8181"); err != nil {
		t.Fatalf("SendRegistrationApproved(): %v", err)
	}
	msgs := received()
	if len(msgs) != 1 {
		t.Fatalf("captured %d messages, want 1", len(msgs))
	}
	msg := msgs[0]
	// The one-time enrollment secret and the recipient must be in the delivered mail.
	for _, want := range []string{"tmp-abcd1234", "farmer@example.gr", "800000001"} {
		if !strings.Contains(msg, want) {
			t.Errorf("delivered mail missing %q\n---\n%s", want, msg)
		}
	}
}

func TestSendRegistrationRejected(t *testing.T) {
	// A rejected onboarding application used to be a dead end: the reason was stored but
	// never reached the farmer, who stayed on the "under review" screen forever. The
	// officer's exact wording must survive into the delivered mail — that reason is the
	// only thing telling the farmer what to fix before reapplying.
	cfg, received := fakeSMTP(t)
	reason := "Ο τίτλος σπουδών ανήκει σε άλλο πρόσωπο."
	if err := SendRegistrationRejected(cfg, "farmer@example.gr", "800000001", reason); err != nil {
		t.Fatalf("SendRegistrationRejected(): %v", err)
	}
	msgs := received()
	if len(msgs) != 1 {
		t.Fatalf("captured %d messages, want 1", len(msgs))
	}
	for _, want := range []string{reason, "farmer@example.gr", "800000001", "ΔΕΝ εγκρίθηκε"} {
		if !strings.Contains(msgs[0], want) {
			t.Errorf("delivered mail missing %q\n---\n%s", want, msgs[0])
		}
	}
}

func TestSendRegistrationRejected_EmptyReasonFallback(t *testing.T) {
	// An officer can reject without typing a reason. The mail must still say something
	// meaningful rather than leaving a blank line where the explanation should be.
	cfg, received := fakeSMTP(t)
	if err := SendRegistrationRejected(cfg, "farmer@example.gr", "800000001", ""); err != nil {
		t.Fatalf("SendRegistrationRejected(no reason): %v", err)
	}
	msgs := received()
	if len(msgs) != 1 {
		t.Fatalf("captured %d messages, want 1", len(msgs))
	}
	if !strings.Contains(msgs[0], "Δεν πληρούνται οι προϋποθέσεις εγγραφής.") {
		t.Errorf("empty-reason mail missing the fallback text\n---\n%s", msgs[0])
	}
}

func TestSendPaymentExecuted(t *testing.T) {
	cfg, received := fakeSMTP(t)
	if err := SendPaymentExecuted(cfg, "farmer@example.gr", "800000001", "APP-1", "BANK-REF-9", "http://localhost:8181"); err != nil {
		t.Fatalf("SendPaymentExecuted(): %v", err)
	}
	msgs := received()
	if len(msgs) != 1 {
		t.Fatalf("captured %d messages, want 1", len(msgs))
	}
	if !strings.Contains(msgs[0], "BANK-REF-9") {
		t.Errorf("payment mail missing the transaction ref\n---\n%s", msgs[0])
	}
}

func TestLoadConfigDefaultsAndOverrides(t *testing.T) {
	t.Setenv("SMTP_HOST", "")
	t.Setenv("SMTP_PORT", "")
	t.Setenv("MAIL_FROM", "")
	if c := LoadConfig(); c.Host != "mailpit" || c.Port != 1025 || c.From != "noreply@opekepe.gov.gr" {
		t.Errorf("LoadConfig() defaults = %+v, want mailpit:1025 / noreply@opekepe.gov.gr", c)
	}
	t.Setenv("SMTP_HOST", "smtp.example.com")
	t.Setenv("SMTP_PORT", "2525")
	t.Setenv("MAIL_FROM", "no-reply@example.com")
	if c := LoadConfig(); c.Host != "smtp.example.com" || c.Port != 2525 || c.From != "no-reply@example.com" {
		t.Errorf("LoadConfig() overrides = %+v, want the env values", c)
	}
}
