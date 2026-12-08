package declare

import (
	"context"
	"encoding/json"
	"testing"
	"unicode"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

// TestOtherDigitsAreIsdigitLessIsdecimal compares the reader's table of the digits int()
// refuses with python's str.isdigit and str.isdecimal over every code point both editions of
// Unicode assign.
func TestOtherDigitsAreIsdigitLessIsdecimal(t *testing.T) {
	const script = `import json, sys, unicodedata
out = []
for cp in range(0x110000):
    c = chr(cp)
    if unicodedata.category(c) != "Cn":
        out.append([cp, c.isdigit() and not c.isdecimal()])
json.dump(out, sys.stdout)
`
	res, err := execx.OS{}.Run(context.Background(), execx.Cmd{Name: "python3", Args: []string{"-I", "-c", script}})
	if err != nil {
		t.Fatal(err)
	}
	var rows [][2]any
	if err := json.Unmarshal(res.Stdout, &rows); err != nil {
		t.Fatal(err)
	}
	compared, digits := 0, 0
	for _, row := range rows {
		cp, okCP := row[0].(float64)
		want, okWant := row[1].(bool)
		if !okCP || !okWant {
			t.Fatalf("row %v", row)
		}
		r := rune(cp)
		if !assigned(r) {
			continue
		}
		compared++
		if want {
			digits++
		}
		if got := isDigitChar(r) && !isDecimal(r); got != want {
			t.Errorf("%U: reader %v, python %v", r, got, want)
		}
	}
	if compared < 100000 || digits < 100 {
		t.Fatalf("compared %d code points, %d other digits: the oracle did not run", compared, digits)
	}
	t.Logf("%d assigned code points compared, %d digits int() refuses", compared, digits)
}

func assigned(r rune) bool {
	return unicode.In(r, unicode.L, unicode.M, unicode.N, unicode.P, unicode.S, unicode.Z,
		unicode.Cc, unicode.Cf, unicode.Co, unicode.Cs)
}
