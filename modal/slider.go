package modal

import (
	"fmt"

	tea "charm.land/bubbletea/v2"

	"github.com/CeeSmag/dashygotui"
	"github.com/CeeSmag/dashygotui/chart"
	"github.com/CeeSmag/dashygotui/internal/keylabel"
	"github.com/CeeSmag/dashygotui/internal/link"
)

// Slider lets the user pick an integer between Min and Max. Left and down
// decrease, right and up increase, Home and End jump to the ends, Enter keeps
// the value and Esc restores the original. So do the dashboard's own bindings
// for moving and for Back ([dashygotui.KeyMap]), and + and - always adjust. A Help that does
// not fit above the slider scrolls with the page keys, and the border says which of its lines
// are on screen.
type Slider[S any] struct {
	// Title is shown in the pop-up's top border.
	Title string
	// Help is explanatory text shown above the slider.
	Help string
	// Unit is appended to the value, e.g. "cells".
	Unit string
	// Min, Max and Value are the range and the starting value.
	Min, Max, Value int
	// OnChange is called on every change, so the effect shows live. On Esc it
	// is called once more with the original value. Optional.
	OnChange func(ctx *dashygotui.Context[S], value int)
	// OnDone is called, with the modal already closed, when Enter keeps the
	// value. Optional.
	OnDone func(ctx *dashygotui.Context[S], value int) tea.Cmd
	// OnCancel is called, with the modal already closed, after Esc restored the
	// original value. Optional.
	OnCancel func(ctx *dashygotui.Context[S]) tea.Cmd

	original int
	ready    bool
}

func (s *Slider[S]) ensure() {
	if s.ready {
		return
	}
	s.ready = true
	if s.Max < s.Min {
		s.Max = s.Min
	}
	s.Value = min(max(s.Value, s.Min), s.Max)
	s.original = s.Value
}

func (s *Slider[S]) set(ctx *dashygotui.Context[S], v int) {
	v = min(max(v, s.Min), s.Max)
	if v == s.Value {
		return
	}
	s.Value = v
	if s.OnChange != nil {
		s.OnChange(ctx, v)
	}
}

// HandleKey implements dashygotui.Modal.
func (s *Slider[S]) HandleKey(ctx *dashygotui.Context[S], msg tea.KeyPressMsg) tea.Cmd {
	s.ensure()
	switch does := sliderRules(ctx.Keys()).action(msg.String()); does {
	case actDown:
		s.set(ctx, s.Value-1)
	case actUp:
		s.set(ctx, s.Value+1)
	case actFirst:
		s.set(ctx, s.Min)
	case actLast:
		s.set(ctx, s.Max)
	case actPageUp, actPageDown:
		scrollText(ctx, s.box(ctx, ctx.Size()), does)
	case actAccept:
		if s.OnDone == nil {
			return accept(ctx)
		}
		ctx.CloseModal()
		return s.OnDone(ctx, s.Value)
	case actCancel:
		s.set(ctx, s.original)
		ctx.PopModal()
		if s.OnCancel != nil {
			return s.OnCancel(ctx)
		}
	}
	return nil
}

// Render implements dashygotui.Modal.
func (s *Slider[S]) Render(ctx *dashygotui.Context[S], size dashygotui.Size) []string {
	s.ensure()
	return s.box(ctx, size).draw(ctx.Theme(), size.Rows, ctx.ModalScroll())
}

func (s *Slider[S]) box(ctx *dashygotui.Context[S], size dashygotui.Size) tall {
	th := ctx.Theme()
	w := width(size.Cols, 66)
	inner := w - 4

	var help, body []string
	if s.Help != "" {
		help, body = link.Wrap(th, s.Help, inner), []string{""}
	}
	value := fmt.Sprintf("%d", s.Value)
	if s.Unit != "" {
		value += " " + s.Unit
	}
	k := ctx.Keys()
	rs := sliderRules(k)
	body = append(body,
		chart.Slider(th, s.Value, s.Min, s.Max, inner),
		"",
		th.White.Render(th.Trunc(value, inner)),
		"",
	)
	body = append(body, keyRows(th, inner,
		keylabel.Pair(th.G, rs.first(k.Left, actDown, "left"), rs.first(k.Right, actUp, "right")), "Adjust",
		"Enter", "Keep", rs.back(k), "Restore")...)
	return tall{title: s.Title, w: w, text: help, rest: body,
		by: keylabel.Pair(th.G, rs.first(k.PageUp, actPageUp, "pgup"), rs.first(k.PageDown, actPageDown, "pgdown"))}
}
