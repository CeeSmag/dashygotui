package steps_test

import (
	"strings"
	"testing"

	"github.com/CeeSmag/dashygotui"
	"github.com/CeeSmag/dashygotui/dashtest"
	"github.com/CeeSmag/dashygotui/modal"
)

// Once the step that needed the user is done, the run goes on, wherever they are by then.
func TestTheRunGoesOnWhereverTheUserIs(t *testing.T) {
	for name, tt := range map[string]struct {
		keys   []string // from the pop-up of the question on
		footer string   // what is said when the question after that comes
	}{
		"in the window":                {keys: []string{"enter"}},
		"answered and left":            {keys: []string{"enter", "esc"}, footer: "Folder needs you. See Home > [1] Lead Me."},
		"answered from its own row":    {keys: []string{"esc", "esc", "2", "enter", "enter"}, footer: "Folder needs you. See Home > [1] Lead Me."},
		"answered, then another tab":   {keys: []string{"enter", "esc", "tab"}, footer: "Folder needs you. See Home > [1] Lead Me."},
		"left out, then the other tab": {keys: []string{"esc", "space", "esc", "tab"}, footer: "Folder needs you. See Home > [1] Lead Me."},
	} {
		t.Run(name, func(t *testing.T) {
			m := newMachine()
			d := m.start(t, m.question("Name"), m.job("Tools"), m.question("Folder"))
			d.Press("enter")
			d.RequireContains("The Name")
			d.Press(tt.keys...)
			ticks(d, 1)
			m.requireDid(t, "Tools")
			ticks(d, 1)
			if tt.footer == "" {
				d.RequireContains("The Folder")
				return
			}
			requireFooter(t, d, tt.footer)
			d.RequireAbsent("The Folder")
		})
	}
}

// A step that is a page may have more than one thing to do on it. The run waits until the
// user has left it, also while they are in a view that was opened from there.
func TestTheRunWaitsWhileTheUserIsInTheStep(t *testing.T) {
	setup := func(t *testing.T, elsewhere bool) (*machine, *dashtest.Driver) {
		m := newMachine()
		page := dashygotui.Page[state]{ID: "net", Title: "Network", Panels: []dashygotui.Panel[state]{{Title: "Doors", Items: []addon{
			row{Label: "Open the Door", Do: func(*ctx) { m.is["Network"] = good }},
			row{Label: "Name the Door", Modal: func(*ctx) dashygotui.Modal[state] { return &modal.Edit[state]{Title: "A Name"} }},
			dashygotui.View[state]{Title: "The Map of Doors", Body: func(*ctx, dashygotui.Size) []string { return []string{"here be doors"} }},
		}}}}
		status := row{Label: "Network", Status: m.status("Network")}
		var step addon
		if elsewhere { // the page has a row of its own, and the step is an option that opens it
			status.Opens = "net"
			step = status
			page.Row = row{Label: "The Network"}
		} else {
			page.Row = status
			step = page
		}
		cfg := m.config(step, m.job("Tools"))
		if elsewhere {
			cfg.Map.Pages[1].Panels[0].Items = append(cfg.Map.Pages[1].Panels[0].Items, page)
		}
		return m, dashtest.New(t, cfg, 180, 40)
	}
	for _, elsewhere := range []bool{false, true} {
		for _, own := range []bool{false, true} {
			m, d := setup(t, elsewhere)
			d.Press("enter")
			d.RequireContains("Doors")
			if own { // entered from its own row on the tab, not from the window
				d.Press("esc", "esc", "2", "enter")
				d.RequireContains("Doors")
			}
			d.Press("enter") // which is all that the step is about
			for _, k := range [][]string{nil, {"2", "enter"}, {"esc"}, {"3", "enter"}, {"esc"}} {
				d.Press(k...)
				ticks(d, 3)
				m.requireDid(t)
			}
			d.Press("esc")
			ticks(d, 1)
			m.requireDid(t, "Tools")
		}
	}
}

// Nor does it go on while a pop-up is open: what comes next could be a question.
func TestTheRunWaitsForAPopUpToClose(t *testing.T) {
	m := newMachine()
	d := m.start(t, m.question("Name"), m.job("Tools"))
	d.Press("enter", "esc", "esc", "tab", "enter")
	d.Type("a note")
	m.is["Name"] = good // done by somebody else meanwhile
	ticks(d, 3)
	m.requireDid(t)
	d.RequireContains("a note")
	d.Press("esc")
	ticks(d, 1)
	m.requireDid(t, "Tools")
}

// What is left out does not count: a list begins at none and ends at all.
func TestTheNumbers(t *testing.T) {
	m := newMachine()
	m.is["Extra"], m.is["More"] = off, off
	d := m.start(t, m.job("Extra"), m.job("Tools"), m.job("Server"), m.job("More"), m.job("Boot"))
	d.RequireContains("● 0/3 ready", "Do everything that is left (3)")
	d.Press("end", "up", "space", "home") // includes More
	d.RequireContains("● 0/4 ready", "Do everything that is left (4)")
	m.during["Server"] = func() {
		d.RequireContains("Step 2 of 4 is under way", "1/4 ready")
		d.Resize(60, 12)
		d.RequireContains("2/4 Server")
		d.Resize(180, 40)
	}
	d.Press("enter")
	ticks(d, 5)
	d.RequireContains("● 4/4 ready", "Nothing is left to do", "Left out: Extra")

	m = newMachine()
	d = m.start(t, m.job("Tools"), m.job("Server"))
	d.Press("end", "space")
	d.RequireContains("● 0/1 ready, 1 left out", "Do everything that is left (1)")
	d.Press("home", "enter")
	ticks(d, 3)
	d.RequireContains("● 1/1 ready, 1 left out", "The rest is left out (1)", "Everything else is done.")

	m = newMachine()
	m.is["Extra"] = off
	d = m.start(t, m.job("Extra"))
	d.RequireContains("Nothing is left to do", "Left out: Extra")
	d.RequireAbsent("0/0")
}

// From the answer on, the step no longer says that it needs the user.
func TestAnAnsweredStepNeedsNobody(t *testing.T) {
	m := newMachine()
	d := m.start(t, m.question("Name"), m.job("Tools"))
	d.Press("enter")
	d.RequireContains("needs you")
	d.Press("enter") // the poll has seen it, and no tick has moved the list on yet
	d.RequireContains("✓ Name")
	d.RequireAbsent("needs you", "It is your turn")
	d.Press("esc")
	if strings.Contains(footer(d), "waits for you") {
		t.Errorf("the footer is %q", footer(d))
	}
}

// The way to the window that the footer names is right wherever the user goes meanwhile.
func TestTheWayToTheWindow(t *testing.T) {
	m := newMachine()
	m.fails["Tools"] = "no luck"
	cfg := m.config(m.job("Tools"))
	home := &cfg.Map.Pages[0].Panels[0]
	home.Items = []addon{row{Label: "Something Else", Do: func(*ctx) {}},
		dashygotui.Page[state]{Row: row{Label: "Practice"}, Panels: []dashygotui.Panel[state]{{Title: "In It", Items: home.Items}}}}
	d := dashtest.New(t, cfg, 180, 40)
	d.Press("esc", "2", "enter", "1", "enter") // the window is a row of another window
	m.during["Tools"] = func() { d.Press("esc") }
	d.Press("enter")
	requireFooter(t, d, "✗ Tools did not work: no luck. See Home > [2] Practice > [1] Lead Me.")
	d.Press("esc")
	requireFooter(t, d, "See Home > [2] Practice > [1] Lead Me.")
}
