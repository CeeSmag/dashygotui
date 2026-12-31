package harmless

import "testing"

func TestWhatIsLeftOfAText(t *testing.T) {
	for name, tt := range map[string]struct{ in, text, line string }{
		"plain":                 {"a name (1)", "a name (1)", "a name (1)"},
		"other letters":         {"漢字 é e\u0301 👩\u200d💻", "漢字 é e\u0301 👩\u200d💻", "漢字 é e\u0301 👩\u200d💻"},
		"several lines":         {" a\r\nb\n\n  c ", " a\nb\n\n  c ", "a b c"},
		"colours":               {"\x1b[1;31mred\x1b[0m", "red", "red"},
		"the cursor":            {"a\x1b[2J\x1b[Hb", "ab", "ab"},
		"a title and a link":    {"\x1b]0;title\x07a \x1b]8;;http://x.y\x1b\\b\x1b]8;;\x1b\\", "a b", "a b"},
		"a string for a device": {"\x1bPq#0\x1b\\a\x1b_G1\x1b\\b", "ab", "ab"},
		"control characters":    {"a\tb\rc\x00d\x07e\u009bf\x7f", "a b c d e f ", "a b c d e f"},
		"turned around":         {"photo\u202egpj.exe \u2066x\u2069\u200f", "photogpj.exe x", "photogpj.exe x"},
		"no characters":         {"caf\xe9 x", "caf? x", "caf? x"},
		"nothing":               {"", "", ""},
	} {
		if got := Text(tt.in); got != tt.text {
			t.Errorf("%s: Text(%q) = %q, want %q", name, tt.in, got, tt.text)
		}
		if got := Line(tt.in); got != tt.line {
			t.Errorf("%s: Line(%q) = %q, want %q", name, tt.in, got, tt.line)
		}
	}
}
