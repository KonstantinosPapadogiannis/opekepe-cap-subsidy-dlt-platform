// Package logx provides a small, dependency-free structured logger used by the
// external-registry services. Each line is prefixed with a timestamp, the
// registry tag (e.g. "AADE-TAXIS"), and a severity level. Output is colourised
// when stdout is a TTY so that demo runs are easy to follow.
//
// Deliberately a SEPARATE copy from backends/internal/logx and not a shared
// module. See external/go.mod: the two planes are independent programs, the
// duplication is ~140 lines, and keeping them apart is what lets each Docker
// build context stay inside its own module directory.
package logx

import (
	"fmt"
	"os"
	"strings"
	"sync"
	"time"
)

// Level is the severity of a log record.
type Level int

const (
	LevelInfo Level = iota
	LevelStep       // a business step in the registry's own workflow (highlighted)
	LevelWarn
	LevelError
	LevelDebug
)

// Logger writes registry-tagged records to stdout/stderr.
type Logger struct {
	org   string
	color bool
	mu    *sync.Mutex
}

var globalMu sync.Mutex

// New returns a Logger tagged with the given registry name.
func New(org string) *Logger {
	return &Logger{
		org:   strings.ToUpper(org),
		color: isTTY(),
		mu:    &globalMu,
	}
}

func isTTY() bool {
	if os.Getenv("NO_COLOR") != "" {
		return false
	}
	fi, err := os.Stdout.Stat()
	if err != nil {
		return false
	}
	return (fi.Mode() & os.ModeCharDevice) != 0
}

const (
	cReset  = "\033[0m"
	cGray   = "\033[90m"
	cBlue   = "\033[34m"
	cGreen  = "\033[32m"
	cYellow = "\033[33m"
	cRed    = "\033[31m"
	cCyan   = "\033[36m"
	cBold   = "\033[1m"
)

func (l *Logger) paint(c, s string) string {
	if !l.color {
		return s
	}
	return c + s + cReset
}

func (l *Logger) write(level Level, format string, args ...any) {
	var tag, col string
	switch level {
	case LevelInfo:
		tag, col = "INFO ", cBlue
	case LevelStep:
		tag, col = "STEP ", cGreen
	case LevelWarn:
		tag, col = "WARN ", cYellow
	case LevelError:
		tag, col = "ERROR", cRed
	case LevelDebug:
		tag, col = "DEBUG", cGray
	}

	ts := time.Now().Format("15:04:05.000")
	msg := fmt.Sprintf(format, args...)
	orgField := fmt.Sprintf("%-12s", l.org)

	line := fmt.Sprintf("%s  %s  %s  %s",
		l.paint(cGray, ts),
		l.paint(cBold+cCyan, orgField),
		l.paint(col, tag),
		msg,
	)

	l.mu.Lock()
	defer l.mu.Unlock()
	if level == LevelError {
		fmt.Fprintln(os.Stderr, line)
		return
	}
	fmt.Fprintln(os.Stdout, line)
}

// Info logs an informational message.
func (l *Logger) Info(format string, args ...any) { l.write(LevelInfo, format, args...) }

// Step logs a highlighted workflow step.
func (l *Logger) Step(format string, args ...any) { l.write(LevelStep, format, args...) }

// Warn logs a recoverable problem.
func (l *Logger) Warn(format string, args ...any) { l.write(LevelWarn, format, args...) }

// Error logs a failure.
func (l *Logger) Error(format string, args ...any) { l.write(LevelError, format, args...) }

// Debug logs verbose detail (only when OPEKEPE_DEBUG is set).
func (l *Logger) Debug(format string, args ...any) {
	if os.Getenv("OPEKEPE_DEBUG") == "" {
		return
	}
	l.write(LevelDebug, format, args...)
}

// Banner prints a visually distinct section header used on service start-up.
func (l *Logger) Banner(title, subtitle string) {
	bar := strings.Repeat("─", 64)
	l.mu.Lock()
	defer l.mu.Unlock()
	fmt.Fprintln(os.Stdout)
	fmt.Fprintln(os.Stdout, l.paint(cBold+cCyan, "╭"+bar+"╮"))
	fmt.Fprintf(os.Stdout, "%s  %-62s%s\n", l.paint(cBold+cCyan, "│"), l.paint(cBold, title), l.paint(cBold+cCyan, "│"))
	if subtitle != "" {
		fmt.Fprintf(os.Stdout, "%s  %-62s%s\n", l.paint(cBold+cCyan, "│"), l.paint(cGray, subtitle), l.paint(cBold+cCyan, "│"))
	}
	fmt.Fprintln(os.Stdout, l.paint(cBold+cCyan, "╰"+bar+"╯"))
}
