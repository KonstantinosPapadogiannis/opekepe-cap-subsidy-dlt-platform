package logx

import (
	"bufio"
	"io"
	"os"
	"strings"
	"testing"
)

// capture redirects the given *os.File (os.Stdout or os.Stderr) for the duration
// of fn and returns everything written to it.
func capture(t *testing.T, target **os.File, fn func()) string {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("pipe: %v", err)
	}
	orig := *target
	*target = w
	defer func() { *target = orig }()

	fn()
	_ = w.Close()

	out, _ := io.ReadAll(bufio.NewReader(r))
	return string(out)
}

func TestLoggerLevels(t *testing.T) {
	t.Setenv("NO_COLOR", "1") // deterministic, un-coloured output
	l := New("aade")

	// Info/Step/Debug go to stdout; the org tag is upper-cased.
	stdout := capture(t, &os.Stdout, func() {
		l.Info("hello %s", "world")
	})
	if !strings.Contains(stdout, "hello world") || !strings.Contains(stdout, "AADE") {
		t.Errorf("Info stdout = %q, want the message and the AADE tag", stdout)
	}

	// Warn/Error go to stderr, keeping stdout clean for machine-readable output.
	stderr := capture(t, &os.Stderr, func() {
		l.Error("boom %d", 42)
	})
	if !strings.Contains(stderr, "boom 42") {
		t.Errorf("Error stderr = %q, want the message", stderr)
	}
}

func TestDebugGatedByEnv(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	l := New("opekepe")

	// Debug is silent unless OPEKEPE_DEBUG is set.
	t.Setenv("OPEKEPE_DEBUG", "")
	if out := capture(t, &os.Stdout, func() { l.Debug("secret") }); strings.Contains(out, "secret") {
		t.Errorf("Debug emitted %q with debug disabled, want silence", out)
	}
	t.Setenv("OPEKEPE_DEBUG", "1")
	if out := capture(t, &os.Stdout, func() { l.Debug("secret") }); !strings.Contains(out, "secret") {
		t.Errorf("Debug silent with OPEKEPE_DEBUG=1, want the message; got %q", out)
	}
}
