package pasted_test

import (
	"testing"

	"github.com/CeeSmag/dashygotui/internal/pasted"
)

func TestLine(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, in      string
		plain, secret string
		changed       [2]bool // in a field that is not masked, and in one that is
	}{
		{name: "nothing", in: ""},
		{name: "only line breaks", in: "\r\n\n"},
		{name: "as it is", in: " a b ", plain: " a b ", secret: " a b "},
		{name: "line breaks", in: "a\r\nb\rc\nd\u2028e\r\n", plain: "a b c d e", secret: "a b c d e", changed: [2]bool{true, true}},
		{name: "a wide space", in: "a\u3000b", plain: "a\u3000b", secret: "a b", changed: [2]bool{false, true}},
		{name: "a joiner", in: "a\u200db", plain: "a\u200db", secret: "ab", changed: [2]bool{false, true}},
		{name: "nothing to see", in: "\u200b\u2066\u034f\x07", changed: [2]bool{true, true}},
		{name: "an accent of its own", in: "e\u0301", plain: "e\u0301", secret: "e\u0301"},
	}
	for _, tt := range tests {
		for i, want := range []string{tt.plain, tt.secret} {
			if got, changed := pasted.Line(tt.in, i == 1); got != want || changed != tt.changed[i] {
				t.Errorf("%s, secret %v: %q, %v; want %q, %v", tt.name, i == 1, got, changed, want, tt.changed[i])
			}
		}
	}
}
