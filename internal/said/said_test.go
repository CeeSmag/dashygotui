package said

import (
	"net/url"
	"strings"
	"testing"
)

func TestWithout(t *testing.T) {
	for _, tt := range []struct {
		s, want string
		secrets []string
	}{
		{"login -phunter2: refused", "login -p***: refused", []string{"hunter2"}},
		{"nothing in it", "nothing in it", []string{"hunter2", ""}},
		{`"a\"b\\cd" is wrong`, `"***" is wrong`, []string{`a"b\cd`}},
		{`{"pin":"a\u0026b\u003c"}`, `{"pin":"***"}`, []string{"a&b<"}},
		{"a long  one, a long one", "***, ***", []string{"a long  one"}},
		{"get https://x/?t=p%40s%2Fs+word", "get https://x/?t=***", []string{"p@s/s word"}},
		{"postgres://me:" + url.PathEscape("p@s/s word") + "@db", "postgres://me:***@db", []string{"p@s/s word"}},
		{"xhunter2", "***", []string{"hunter2", "xhunt", "hunt"}}, // whichever is found first
		{"aaaaaaa", "***", []string{"aaaa"}},
		{"read\nBEGIN\r\nline2\n}\nEND, and {", "read\n***, and {", []string{"BEGIN\r\nline2\n}\nEND"}},
		{"line2 of } it", "*** of } it", []string{"BEGIN\r\n  line2\n}\nEND"}},

		// A short one takes the word along.
		{"Backup failed: -pa refused", "*** *** *** refused", []string{"a"}},
		{"login -pabc: refused", "login *** refused", []string{"abc"}},
		{"abc", "***", []string{"abc"}},
		{"été\u00a0x7 à", "***\u00a0x7 à", nil},
		{"ét x7é à", "ét *** à", []string{"x7"}},
	} {
		want := tt.want
		if tt.secrets == nil {
			want = tt.s
		}
		if got := Without(tt.s, tt.secrets...); got != want {
			t.Errorf("%q without %q is %q, want %q", tt.s, tt.secrets, got, want)
		}
	}
	if s := strings.Repeat("a", 1<<20); Without(s, "a") != "***" || Without(s, "aaaa") != "***" {
		t.Error("a megabyte of it is not taken out")
	}
}

func TestWhatIsHidden(t *testing.T) {
	var f Footer
	f.Hide("", "abc", "abc", "hunter2")
	f.Refused("abc")
	f.Refused("hunter2")
	if len(f.Secrets) != 1 || f.Secrets[0] != "hunter2" {
		t.Errorf("hidden are %q, want what may still be in a message", f.Secrets)
	}
}
