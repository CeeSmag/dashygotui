package tones_test

import (
	"testing"

	"charm.land/lipgloss/v2"

	"github.com/CeeSmag/dashygotui"
	"github.com/CeeSmag/dashygotui/internal/tones"
	"github.com/CeeSmag/dashygotui/theme"
)

// The styles are found by number, so their order must be that of the constants.
func TestStyle(t *testing.T) {
	th := theme.New(theme.Default(), false)
	for tone, want := range map[dashygotui.Tone]lipgloss.Style{
		dashygotui.ToneDefault: th.Key,
		dashygotui.ToneDanger:  th.Red,
		dashygotui.ToneWarn:    th.Orange.Bold(true),
		dashygotui.ToneInfo:    th.Border.Bold(true),
		dashygotui.ToneGood:    th.Green,
		dashygotui.ToneMuted:   th.Muted,
		-1:                     th.Key,
		99:                     th.Key,
	} {
		if got := tones.Style(th, int(tone)).Render("x"); got != want.Render("x") {
			t.Errorf("tone %d is drawn %q, want %q", tone, got, want.Render("x"))
		}
	}
}
