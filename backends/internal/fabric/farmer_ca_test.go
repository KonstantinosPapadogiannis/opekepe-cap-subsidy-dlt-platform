package fabric

import (
	"encoding/hex"
	"strings"
	"testing"
)

func TestIsDigits(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want bool
	}{
		{"plain AFM", "900000005", true},
		{"single digit", "0", true},
		{"empty string", "", false},
		{"leading plus", "+900000005", false},
		{"decimal point", "9000000.5", false},
		{"letters", "900000abc", false},
		{"whitespace", "900000005 ", false},
		{"leading whitespace", " 900000005", false},
		// The exact injection shape the allow-list in FarmerCARegister exists to stop.
		{"CA attribute injection attempt", "900000005,hf.Revoker=true", false},
		{"unicode digit lookalike", "９０００００００５", false}, // fullwidth digits, not ASCII
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := isDigits(tc.in); got != tc.want {
				t.Errorf("isDigits(%q) = %v, want %v", tc.in, got, tc.want)
			}
		})
	}
}

func TestNewEnrollmentSecret(t *testing.T) {
	secret, err := newEnrollmentSecret()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.HasPrefix(secret, "tmp-") {
		t.Fatalf("expected \"tmp-\" prefix, got %q", secret)
	}
	hexPart := strings.TrimPrefix(secret, "tmp-")
	raw, err := hex.DecodeString(hexPart)
	if err != nil {
		t.Fatalf("suffix is not valid hex: %v", err)
	}
	if len(raw) != 8 {
		t.Fatalf("expected 8 random bytes (16 hex chars), got %d bytes", len(raw))
	}
}

func TestNewEnrollmentSecret_Unique(t *testing.T) {
	a, err := newEnrollmentSecret()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	b, err := newEnrollmentSecret()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if a == b {
		t.Fatalf("expected two independent calls to produce different secrets, got %q twice", a)
	}
}

// FarmerCARegister validates afm/category BEFORE touching config, the CA client
// binary, or the network — these cases exercise that early-return validation
// path only and must never reach a live CA call.
func TestFarmerCARegister_RejectsInvalidAFM(t *testing.T) {
	cases := []string{
		"",
		"abc",
		"900000005x",
		"900000005,hf.Revoker=true", // the documented attribute-injection attempt
		"900000005 --id.attrs foo",
	}
	for _, afm := range cases {
		t.Run(afm, func(t *testing.T) {
			_, _, err := FarmerCARegister(afm, "PROFESSIONAL")
			if err == nil {
				t.Fatalf("expected FarmerCARegister to reject AFM %q", afm)
			}
		})
	}
}

func TestFarmerCARegister_RejectsInvalidCategory(t *testing.T) {
	cases := []string{
		"OTHER",
		"PROFESSIONAL,hf.Revoker=true", // injection attempt via category instead of afm
		"professional",                 // wrong case is not accepted
	}
	for _, category := range cases {
		t.Run(category, func(t *testing.T) {
			_, _, err := FarmerCARegister("900000005", category)
			if err == nil {
				t.Fatalf("expected FarmerCARegister to reject category %q", category)
			}
		})
	}
}

// The AFM check runs before the category check, so an invalid AFM must fail
// regardless of what category (even an otherwise-valid one) is supplied.
func TestFarmerCARegister_InvalidAFMFailsFastRegardlessOfCategory(t *testing.T) {
	_, _, err := FarmerCARegister("not-an-afm", "PROFESSIONAL")
	if err == nil {
		t.Fatal("expected an error before any CA/network interaction")
	}
}
