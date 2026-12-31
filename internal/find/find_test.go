package find

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/CeeSmag/dashygotui/text"
	"github.com/CeeSmag/dashygotui/theme"
)

func TestWhatIsFound(t *testing.T) {
	for _, tt := range []struct {
		typed string
		texts []string // the name, and others
		want  bool
	}{
		{"", []string{"Anything"}, true},
		{"  ", []string{"Anything"}, true},
		{"log", []string{"Login"}, true},
		{"LOG", []string{"login"}, true},
		{"log", []string{"Diagnostics", "What the server LOGS"}, true},
		{"log", []string{"Diagnostics", "of the disk"}, false},
		{"disk usb", []string{"USB Disk"}, true},          // in any order
		{"disk copy", []string{"Disk", "a copy"}, true},   // over several texts
		{"disk copy", []string{"Disk", "a cable"}, false}, // all of them
		{"disk disk", []string{"Disk"}, true},
		{"ka", []string{"Disk", "a cable"}, false}, // not from one text into the next
		{"kc", []string{"Disk", "a", "cable"}, false},
		{"ac", []string{"Disk", "a", "cable"}, false},

		// Accents, on either side.
		{"cafe", []string{"Café"}, true},
		{"CAFÉ", []string{"cafe"}, true},
		{"cafe", []string{"Cafe\u0301"}, true}, // the accent as a character of its own
		{"cafe\u0301", []string{"Café"}, true},
		{"strasse", []string{"Straße"}, true},
		{"straße", []string{"STRASSE"}, true},
		{"lodz", []string{"Łódź"}, true},
		{"cesky", []string{"Český"}, true},
		{"istanbul", []string{"İstanbul"}, true},
		{"viet nam", []string{"Việt Nam"}, true},
		{"αθηνα", []string{"Αθήνα"}, true},
		{"елка", []string{"Ёлка"}, true},
		{"東京", []string{"東京タワー"}, true},
		{"resume", []string{"CV", "Résumé"}, true},

		// Over the spaces of a name.
		{"backup", []string{"Back Up Now"}, true},
		{"upnow", []string{"Back Up Now"}, true},
		{"wifi", []string{"Wi-Fi"}, true},
		{"wi-fi", []string{"Wi-Fi"}, true},
		{"wi-fi", []string{"WiFi"}, false},
		{"ckup", []string{"Back Up Now"}, false}, // but from the beginning of a word
		{"backup", []string{"Now", "Back Up"}, false},
		{"backupnowx", []string{"Back Up Now"}, false},
	} {
		q := For(tt.typed)
		if _, got := q.Rank(tt.texts[0], tt.texts[1:]...); got != tt.want {
			t.Errorf("%q in %q: %v, want %v", tt.typed, tt.texts, got, tt.want)
		}
	}
}

// A thing with the words in its name comes before every thing that has one of them elsewhere.
func TestWhatIsFoundFirst(t *testing.T) {
	things := [][]string{
		{"Password", "to log in"},
		{"Catalog"},
		{"View the Logs"},
		{"Login"},
		{"Log"},
		{"Unrelated"},
		{"The Log Level"},
		{"Lo Gin"},
	}
	want := map[string][]string{
		"log":       {"Log", "Login", "View the Logs", "The Log Level", "Catalog", "Lo Gin", "Password"},
		"log level": {"The Log Level"},
		"in":        {"Login", "Lo Gin", "Password"},
		"":          {"Password", "Catalog", "View the Logs", "Login", "Log", "Unrelated", "The Log Level", "Lo Gin"},
	}
	for typed, want := range want {
		type hit struct {
			name string
			rank int
		}
		var hits []hit
		q := For(typed)
		for _, thing := range things {
			if rank, ok := q.Rank(thing[0], thing[1:]...); ok {
				hits = append(hits, hit{thing[0], rank})
			}
		}
		slices.SortStableFunc(hits, func(a, b hit) int { return cmp.Compare(a.rank, b.rank) })
		var got []string
		for _, h := range hits {
			got = append(got, h.name)
		}
		if !slices.Equal(got, want) {
			t.Errorf("%q finds %q, want %q", typed, got, want)
		}
	}
	// However many words are in the name of the other.
	q := For("aa bb cc dd")
	inside, _ := q.Rank("xaa xbb xcc xdd")
	elsewhere, _ := q.Rank("aa bb cc", "dd")
	if inside >= elsewhere {
		t.Errorf("all words in the name: %d, one of them elsewhere: %d", inside, elsewhere)
	}
}

func press(name string) tea.KeyPressMsg {
	switch name {
	case "backspace":
		return tea.KeyPressMsg{Code: tea.KeyBackspace}
	case "enter":
		return tea.KeyPressMsg{Code: tea.KeyEnter}
	case "up":
		return tea.KeyPressMsg{Code: tea.KeyUp}
	case "ctrl+u":
		return tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl}
	case "ctrl+a":
		return tea.KeyPressMsg{Code: 'a', Mod: tea.ModCtrl}
	}
	return tea.KeyPressMsg{Code: []rune(name)[0], Text: name}
}

func TestTyping(t *testing.T) {
	var f Field
	if f.Active() || f.Typing() || f.Clear() {
		t.Fatal("a new field is not empty")
	}
	f.Open()
	if !f.Active() || !f.Typing() {
		t.Fatal("it does not take what is typed")
	}
	for _, step := range []struct{ press, want string }{
		{"q", "q"}, {" ", "q "}, {"1", "q 1"}, {"É", "q 1É"}, {"/", "q 1É/"}, {"backspace", "q 1É"}, {"backspace", "q 1"},
		{"ctrl+u", ""}, {"x", "x"}, {"backspace", ""},
	} {
		if !f.Type(press(step.press)) {
			t.Fatalf("%s is not used", step.press)
		}
		if f.Text() != step.want {
			t.Fatalf("after %s the text is %q, want %q", step.press, f.Text(), step.want)
		}
	}
	for _, name := range []string{"up", "enter", "ctrl+a"} {
		if f.Type(press(name)) {
			t.Errorf("%s is for the list", name)
		}
	}
	if !f.Type(press("backspace")) || !f.Typing() || f.Text() != "" {
		t.Error("Backspace in an empty text does something")
	}
	f.Type(press("a"))
	f.Close()
	if f.Typing() || !f.Active() || f.Text() != "a" {
		t.Error("the text does not stay when the typing is over")
	}
	f.Open()
	f.Type(press("b"))
	if f.Text() != "ab" {
		t.Errorf("opened again it has %q", f.Text())
	}
	if !f.Clear() || f.Active() || f.Text() != "" {
		t.Error("Clear leaves something")
	}
	f.Open()
	for range 1000 {
		f.Type(press("é"))
	}
	if n := len([]rune(f.Text())); n != most {
		t.Errorf("a held key types %d characters, want %d", n, most)
	}
	f = Field{text: "a"}
	f.Paste("ctrl+u\té\x1b\r\n")
	if f.Text() != "actrl+u é" {
		t.Errorf("pasted: %q", f.Text())
	}
	if f.Paste(strings.Repeat("é", 1000)); len([]rune(f.Text())) != most {
		t.Errorf("a long paste makes %d characters, want %d", len([]rune(f.Text())), most)
	}
	if f.Type(tea.KeyPressMsg{Text: "\x1b[31m"}); strings.Contains(f.Text(), "\x1b") {
		t.Error("a control character is typed")
	}
}

func TestWhatTheBorderSays(t *testing.T) {
	for _, g := range []theme.Glyphs{theme.UnicodeGlyphs(), theme.TTYGlyphs()} {
		th := theme.NewWithGlyphs(theme.Default(), g)
		f := Field{text: "oslo or bergen", typing: true}
		for _, tt := range []struct {
			w    int
			want []string
		}{
			{60, []string{"/oslo or bergen_  3 of 200", "/oslo or bergen_"}},
			{16, []string{"/oslo or bergen_  3 of 200", "/oslo or bergen_"}},
			{10, []string{"/r bergen_  3 of 200", "/r bergen_"}}, // the end is what is being typed
			{2, []string{"/_  3 of 200", "/_"}},
		} {
			got := f.Say(th, tt.w, 3, 200)
			for i := range got {
				got[i] = ansi.Strip(got[i])
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("in %d cells: %q, want %q", tt.w, got, tt.want)
			}
		}
		if got := ansi.Strip(f.Draw(th, "> ", 8)); got != "> ergen_" {
			t.Errorf("in a box: %q", got)
		}
		f.Close()
		if got := ansi.Strip(f.Say(th, 60, 3, 200)[1]); got != "/oslo or bergen" {
			t.Errorf("no longer typing: %q", got)
		}
		wide := Field{text: strings.Repeat("東", 30), typing: true}
		if got := wide.Say(th, 21, 0, 9)[1]; text.Width(got) > 21 {
			t.Errorf("%q is %d wide", got, text.Width(got))
		}
		if got := f.Nothing(); got != `Nothing here has "oslo or bergen" in it.` {
			t.Errorf("Nothing() = %q", got)
		}
	}
}

// BenchmarkRank is what a typed letter costs in a list of 5,000 things.
func BenchmarkRank(b *testing.B) {
	names, others := make([]string, 5000), make([]string, 5000)
	for i := range names {
		names[i] = fmt.Sprintf("Entry %d Back Up", i)
		others[i] = fmt.Sprintf("A place to keep the %dth copy in the café", i)
	}
	for _, typed := range []string{"e", "copy 49", "zebra", "café entry"} {
		b.Run(typed, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				q := For(typed)
				for i, name := range names {
					q.Rank(name, others[i])
				}
			}
		})
	}
}
