package pointcode_test

import (
	"errors"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/gomaja/go-pointcode"
)

var (
	ispcSyntax    = regexp.MustCompile(`^[0-9]-[0-9]{1,3}-[0-9]$`)
	sancSyntax    = regexp.MustCompile(`^[0-9]-[0-9]{1,3}$`)
	decimalFields = regexp.MustCompile(`^[0-9]+(-[0-9]+)*$`)
)

// Check the entire grammar before letting ParseUint enforce each field's
// bit width. A syntax error anywhere takes precedence over overflow.
func referenceValue(s string, syntax *regexp.Regexp, widths ...int) (uint64, error) {
	if !syntax.MatchString(s) {
		return 0, pointcode.ErrSyntax
	}
	fields := strings.SplitN(s, "-", len(widths)+1)
	if len(fields) != len(widths) {
		return 0, pointcode.ErrSyntax
	}
	var value uint64
	for i, width := range widths {
		part, err := strconv.ParseUint(fields[i], 10, width)
		if err != nil {
			return 0, pointcode.ErrRange
		}
		value = value*(1<<width) + part
	}
	return value, nil
}

func checkValue(t *testing.T, input string, got uint64, err error, want uint64, wantErr error) {
	t.Helper()
	if got != want || !errors.Is(err, wantErr) {
		t.Fatalf("parse %q = %d, %v; want %d, %v", input, got, err, want, wantErr)
	}
}

func FuzzParseISPC(f *testing.F) {
	for _, s := range []string{"2-068-1", "2-68-1", "0-000-0", "7-255-7", "1-000-0", "", "8-256-9", "2-256-1", "2-068-8", "8-0-x", "2-0068-1", "2-٠٦٨-1", "2--1"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		// Q.708 (03/99) §5.1, Figure 1: NML, K-D, CBA.
		want, wantErr := referenceValue(s, ispcSyntax, 3, 8, 3)
		p, err := pointcode.ParseISPC(s)
		checkValue(t, s, uint64(p), err, want, wantErr)
		if err != nil {
			return
		}
		if !p.Valid() {
			t.Fatalf("accepted invalid ISPC %d", p)
		}
		canonical := p.String()
		parsed, err := pointcode.ParseISPC(canonical)
		if err != nil || parsed != p || parsed.String() != canonical {
			t.Fatalf("unstable canonical ISPC %q: %d, %v", canonical, parsed, err)
		}
		text, err := p.MarshalText()
		if err != nil || string(text) != canonical {
			t.Fatalf("marshal differs: %q, %v", text, err)
		}
		var decoded pointcode.ISPC
		if err := decoded.UnmarshalText(text); err != nil || decoded != p {
			t.Fatalf("unmarshal differs: %d, %v", decoded, err)
		}
	})
}

func FuzzParseSANC(f *testing.F) {
	for _, s := range []string{"2-068", "2-68", "0-000", "7-255", "1-000", "", "8-256", "2-256", "8-x", "2-0068", "2-٠٦٨", "2-"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		// Q.708 (03/99) §5.1, Figure 1: NML and K-D form the SANC.
		want, wantErr := referenceValue(s, sancSyntax, 3, 8)
		code, err := pointcode.ParseSANC(s)
		checkValue(t, s, uint64(code), err, want, wantErr)
		if err != nil {
			return
		}
		if !code.Valid() {
			t.Fatalf("accepted invalid SANC %d", code)
		}
		canonical := code.String()
		parsed, err := pointcode.ParseSANC(canonical)
		if err != nil || parsed != code || parsed.String() != canonical {
			t.Fatalf("unstable canonical SANC %q: %d, %v", canonical, parsed, err)
		}
		text, err := code.MarshalText()
		if err != nil || string(text) != canonical {
			t.Fatalf("marshal differs: %q, %v", text, err)
		}
		var decoded pointcode.SANC
		if err := decoded.UnmarshalText(text); err != nil || decoded != code {
			t.Fatalf("unmarshal differs: %d, %v", decoded, err)
		}
	})
}

func referenceLayout(s string) (widths []int, bits int, err error) {
	if !decimalFields.MatchString(s) {
		return nil, 0, pointcode.ErrSyntax
	}
	for field := range strings.SplitSeq(s, "-") {
		width, err := strconv.ParseUint(field, 10, 8)
		if err != nil || width == 0 || bits+int(width) > 32 {
			return nil, 0, pointcode.ErrRange
		}
		widths = append(widths, int(width))
		bits += int(width)
	}
	return widths, bits, nil
}

func checkLayout(t *testing.T, s string) (pointcode.Layout, []int) {
	t.Helper()
	widths, bits, wantErr := referenceLayout(s)
	fields := make([]string, len(widths))
	for i, width := range widths {
		fields[i] = strconv.Itoa(width)
	}
	want := strings.Join(fields, "-")
	layout, err := pointcode.ParseLayout(s)
	if !errors.Is(err, wantErr) || layout.Bits() != bits || layout.String() != want {
		t.Fatalf("ParseLayout(%q) = %q, %d bits, %v; want %q, %d bits, %v",
			s, layout.String(), layout.Bits(), err, want, bits, wantErr)
	}
	return layout, widths
}

func FuzzParseLayout(f *testing.F) {
	for _, s := range []string{"3-8-3", "8-8-8", "7-4-5", "4-3-4-3", "14", "32", "1", "08-008-8", "", "0", "33", "33-x", "16-17", "8--8", "+8", "８"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		layout, widths := checkLayout(t, s)
		if widths == nil {
			return
		}
		canonical := layout.String()
		parsed, err := pointcode.ParseLayout(canonical)
		if err != nil || parsed.Bits() != layout.Bits() || parsed.String() != canonical {
			t.Fatalf("unstable layout %q: %q, %v", canonical, parsed.String(), err)
		}
	})
}

func FuzzLayoutParseFormat(f *testing.F) {
	for _, seed := range []struct {
		layout, text string
		value        uint32
	}{
		{"3-8-3", "2-068-1", 4641}, {"8-8-8", "1-2-3", 66051},
		{"32", "4294967295", 4294967295}, {"1", "1", 1},
		{"8-8-8", "256-0-0", 16777216}, {"14", "", 16384},
		{"8-8-8", "256-x-0", 0}, {"32", "4294967296", 0}, {"1-31", "1-2147483647", 1},
		{"0", "0", 0}, {"8-8-8", "1--3", 0}, {"8-8-8", "1-٢-3", 0},
	} {
		f.Add(seed.layout, seed.text, seed.value)
	}
	f.Fuzz(func(t *testing.T, specification, input string, value uint32) {
		layout, widths := checkLayout(t, specification)
		if widths == nil {
			return
		}
		text, err := layout.Format(value)
		fits := uint64(value) < uint64(1)<<layout.Bits()
		if !fits {
			if !errors.Is(err, pointcode.ErrRange) || text != "" {
				t.Fatalf("Format(%d) failed to reject overflow: %q, %v", value, text, err)
			}
		} else {
			if err != nil {
				t.Fatal(err)
			}
			parsed, err := layout.Parse(text)
			if err != nil || parsed != value {
				t.Fatalf("Format/Parse lost %d: %q, %d, %v", value, text, parsed, err)
			}
		}
		want, wantErr := referenceValue(input, decimalFields, widths...)
		parsed, err := layout.Parse(input)
		checkValue(t, input, uint64(parsed), err, want, wantErr)
		if err != nil {
			return
		}
		canonical, err := layout.Format(parsed)
		if err != nil {
			t.Fatal(err)
		}
		again, err := layout.Parse(canonical)
		if err != nil || again != parsed {
			t.Fatalf("Parse/Format lost %d: %q, %d, %v", parsed, canonical, again, err)
		}
		stable, err := layout.Format(again)
		if err != nil || stable != canonical {
			t.Fatalf("unstable canonical form %q -> %q, %v", canonical, stable, err)
		}
	})
}

func FuzzParseNetworkIndicator(f *testing.F) {
	// Q.704 (07/96) §14.2.2 defines the codes. The names are package policy.
	codes := map[string]uint64{
		"international": 0, "international-spare": 1,
		"national": 2, "national-reserved": 3,
	}
	for _, s := range []string{"international", "international-spare", "national", "national-reserved", "", "National", "00", "2", "national ", "international-spare\x00", "invalid NetworkIndicator(4)"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		want, ok := codes[s]
		var wantErr error
		if !ok {
			wantErr = pointcode.ErrSyntax
		}
		ni, err := pointcode.ParseNetworkIndicator(s)
		checkValue(t, s, uint64(ni), err, want, wantErr)
		if err != nil {
			return
		}
		if !ni.Valid() || ni.String() != s {
			t.Fatalf("accepted noncanonical text %q as %d (%q)", s, ni, ni.String())
		}
		text, err := ni.MarshalText()
		if err != nil || string(text) != s {
			t.Fatalf("marshal = %q, %v", text, err)
		}
		var decoded pointcode.NetworkIndicator
		if err := decoded.UnmarshalText(text); err != nil || decoded != ni {
			t.Fatalf("unmarshal = %d, %v", decoded, err)
		}
	})
}
