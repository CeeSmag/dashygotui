// Package tones says what a dashygotui.Tone looks like, for the packages of this module
// that draw keys.
package tones

import (
	"charm.land/lipgloss/v2"

	"github.com/CeeSmag/dashygotui/theme"
)

// Style is the theme's style for the tone with that number: the order is that of the
// constants of dashygotui.Tone.
func Style(th *theme.Theme, tone int) lipgloss.Style {
	styles := []lipgloss.Style{th.Key, th.Red, th.Orange.Bold(true), th.Border.Bold(true), th.Green, th.Muted}
	if tone < 0 || tone >= len(styles) {
		return th.Key
	}
	return styles[tone]
}
