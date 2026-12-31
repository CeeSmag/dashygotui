package stdaddons_test

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/url"
	"os/exec"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/CeeSmag/dashygotui"
	"github.com/CeeSmag/dashygotui/dashtest"
	"github.com/CeeSmag/dashygotui/modal"
	"github.com/CeeSmag/dashygotui/panel"
	"github.com/CeeSmag/dashygotui/stdaddons"
	"github.com/CeeSmag/dashygotui/store"
)

// secrets are of 1 to 40 characters, and what an error may write in another way. Not one of
// their letters is anywhere else on the screen, so a single one that is there is a leak.
func secrets() []string {
	all := []string{`Ж"Щ\Ю`, "Ж Щ", "ЖЩ  ЮЭ Ы", "%Ж%sЩ%20Ю", "山田太郎", "山", "Ж&Щ<Ю>", "Ж/Щ?Ю=Э", "🗝Ж🗝"}
	for n := range 40 {
		all = append(all, string([]rune(strings.Repeat("ЖЩЮЭЫЪФ", 6))[:n+1]))
	}
	return all
}

// naming is what an application says that forgets that v is a secret.
func naming(v string) string {
	return fmt.Sprintf("login -p%s refused: %q, https://db/?t=%s and https://me:%s@db", v, v, url.QueryEscape(v), url.PathEscape(v))
}

// vault is an application with a secret, and all that can go wrong with it.
type vault struct {
	*dashtest.Driver
	t      *testing.T
	cols   int    // of the terminal, 70 by default
	value  string // what it has now
	poll   error
	copied string
	save   func(ctx context.Context, v string) (string, error)
	change func(c *keptCtx, v string) tea.Cmd
	work   func(context.Context) (string, error)
}

// openVault starts it, with addons beside the setting and the job.
func openVault(t *testing.T, v *vault, st dashygotui.Store, setting keptAddon, addons ...keptAddon) *vault {
	v.t = t
	cfg := keptConfig(&app{}, st, append([]keptAddon{setting, stdaddons.Job[kept]{ID: "login", Label: "Log In",
		Work: func(ctx context.Context, _ kept) (string, error) { return v.work(ctx) }}}, addons...)...)
	cfg.Poll = func(context.Context) (kept, error) { return kept{Name: v.value}, v.poll }
	cfg.Header = func(c *keptCtx) []panel.Segment {
		if c.Err() != nil {
			return []panel.Segment{{Text: "Trouble: " + c.Err().Error()}}
		}
		return []panel.Segment{{Text: "Fine"}}
	}
	cfg.Map.Hooks = []dashygotui.Hook[kept]{{Msg: func(_ *keptCtx, msg tea.Msg) tea.Cmd {
		if strings.Contains(fmt.Sprintf("%T", msg), "lipboard") {
			v.copied = fmt.Sprint(msg)
		}
		return nil
	}}}
	v.Driver = dashtest.New(t, cfg, cmp.Or(v.cols, 70), 18)
	return v
}

// password is the setting, kept by the application.
func (v *vault) password() keptAddon {
	return stdaddons.Text[kept]{Label: "Password", Secret: true, Get: func(s kept) string { return s.Name },
		Save:     func(ctx context.Context, _ kept, value string) (string, error) { return v.save(ctx, value) },
		OnChange: func(c *keptCtx, value string) tea.Cmd { return v.change(c, value) }}
}

// clean fails the test when a letter of a secret can be seen: on the screen, in the title of the
// terminal or in what was copied.
func (v *vault) clean(when, secret string) {
	v.t.Helper()
	title := v.Model().View().WindowTitle
	for where, s := range map[string]string{"screen": v.Screen(), "title": title, "clipboard": v.copied} {
		if i := strings.IndexFunc(s, func(r rune) bool { return r > 0x400 && strings.ContainsRune(secret, r) }); i >= 0 || strings.Contains(s, "%D0") || strings.Contains(s, "%E5") || strings.Contains(s, "%F0") {
			v.t.Fatalf("%s: the %s shows %q:\n%s", when, where, secret, s)
		}
	}
}

// everywhere looks at the page, and then at every message in the list and what is copied of it.
func (v *vault) everywhere(when, secret string) {
	v.t.Helper()
	v.clean(when, secret)
	v.Press("esc", "esc", "esc", "!")
	v.RequireContains("Messages", "***") // it is about something that is hidden
	v.Press("home", "y")
	for last := ""; last != v.copied; { // each is whole on the screen while it is the highlighted one
		last = v.copied
		v.clean(when+", in the list", secret)
		v.Press("down", "y")
	}
	v.Press("esc")
}

// typed opens the editor and types the secret into it.
func (v *vault) typed(secret string) {
	v.Press("home", "enter")
	v.Send(tea.PasteMsg{Content: secret})
	v.clean("typed", secret)
}

func TestASecretIsNeverSaid(t *testing.T) {
	nothing := func(*keptCtx, string) tea.Cmd { return nil }
	fails := func(_ context.Context, v string) (string, error) { return naming(v), errors.New(naming(v)) }
	saved := func(_ context.Context, v string) (string, error) { return "Now it is " + naming(v), nil }
	tests := map[string]func(v *vault, secret string){
		"saved": func(v *vault, secret string) {
			v.save, v.change = saved, nothing
			v.typed(secret)
			v.Press("enter")
		},
		"refused": func(v *vault, secret string) {
			v.save = fails
			v.typed(secret)
			v.Press("enter")
			v.RequireContains("***") // in the editor, which stays open
			v.clean("refused", secret)
			v.save = func(_ context.Context, s string) (string, error) {
				return "", &url.Error{Op: "Get", URL: "https://db/?t=" + url.QueryEscape(s), Err: errors.New(naming(s))}
			}
			v.Press("enter")
			v.clean("refused again", secret)
			v.save, v.change = saved, nothing
			v.Press("enter")
		},
		"stopped, but saved after all": func(v *vault, secret string) {
			v.change = nothing
			v.save = func(_ context.Context, s string) (string, error) {
				v.Press("esc")
				v.clean("stopping", secret)
				return "Too late: " + naming(s), nil
			}
			v.typed(secret)
			v.Press("enter")
		},
		"closed while saving": func(v *vault, secret string) {
			v.change = nothing
			v.save = func(_ context.Context, s string) (string, error) {
				v.Press("esc", "esc")
				v.clean("closed", secret)
				return naming(s), nil
			}
			v.typed(secret)
			v.Press("enter")
		},
		"it needs a command first": func(v *vault, secret string) {
			v.save = func(ctx context.Context, s string) (string, error) {
				return "", &dashygotui.RunFirst{Cmd: exec.CommandContext(ctx, "login", "-p"+s)}
			}
			v.typed(secret)
			v.Press("enter")
			v.FinishExec(errors.New(naming(secret)))
			v.clean("the command was refused", secret)
			v.save, v.change = saved, nothing
			v.Press("enter")
		},
		"OnChange says it": func(v *vault, secret string) {
			v.save = func(context.Context, string) (string, error) { return "", nil }
			v.change = func(c *keptCtx, s string) tea.Cmd {
				c.Flash(naming(s))
				c.FlashError(naming(s))
				c.FlashResult(naming(s), errors.New(naming(s)))
				return c.RunTask("then", "Trying "+naming(s), func(context.Context) (string, error) {
					v.Advance(3 * time.Second)
					v.clean("under way", secret)
					v.Press("q")
					v.RequireContains("Still Running", "Trying")
					v.clean("the question whether to leave", secret)
					v.Press("esc")
					return "", errors.New(naming(s))
				})
			}
			v.typed(secret)
			v.Press("enter")
		},
		"the user waits to leave": func(v *vault, secret string) {
			v.save = func(context.Context, string) (string, error) { return "", nil }
			v.change = func(c *keptCtx, s string) tea.Cmd {
				return c.RunTask("then", "Trying", func(context.Context) (string, error) {
					v.Advance(3 * time.Second)
					v.Press("q")
					v.Advance(3 * time.Second)
					v.Press("enter")
					return "", errors.New(naming(s))
				})
			}
			v.typed(secret)
			v.Press("enter")
			v.RequireContains("Not Finished", "***")
		},
		"a job fails with it": func(v *vault, secret string) {
			v.save = func(context.Context, string) (string, error) { return "", nil }
			v.change = func(c *keptCtx, _ string) tea.Cmd { return c.RunRow("login") }
			v.work = func(context.Context) (string, error) { return "", errors.New(naming(secret)) }
			v.typed(secret)
			v.Press("enter")
			v.RequireContains("It failed", "***")
			v.clean("the pop-up of the job", secret)
			v.Advance(2 * time.Second)
			v.Press("y")
		},
	}
	for name, do := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			for _, secret := range secrets() {
				v := &vault{value: "ЪЪЪЪ"}
				openVault(t, v, store.NewMemory(), v.password())
				do(v, secret)
				v.everywhere(name, secret+"Ъ")
			}
		})
	}
}

// A poll may name the secret that is saved. Nobody has opened its editor yet, or a new one has
// taken its place: both are hidden.
func TestASavedSecretInAPollError(t *testing.T) {
	t.Parallel()
	for _, secret := range append(secrets(), "Ж\nЩ\nЮ") {
		st := store.NewMemory()
		if err := st.Set("token", secret); err != nil {
			t.Fatal(err)
		}
		settings := map[string]keptAddon{"by the application": nil, "in the Store": stdaddons.Text[kept]{Key: "token", Label: "Token", Secret: true}}
		for name, setting := range settings {
			v := &vault{cols: 140, value: secret, poll: errors.New(naming(secret))}
			if setting == nil {
				setting = v.password()
				v.poll = nil // the state has it only once a poll has gone well
			}
			openVault(t, v, st, setting)
			v.poll = errors.New(naming(secret))
			v.Advance(time.Second)
			v.RequireContains("poll failed", "Trouble: ", "***")
			v.everywhere(name+", at the first poll", secret)

			v.save = func(_ context.Context, s string) (string, error) { v.value, v.poll = s, nil; return "", nil }
			v.change = func(*keptCtx, string) tea.Cmd { return nil }
			v.typed("ФФФФ")
			v.Press("enter")
			v.poll = nil
			v.Advance(time.Hour)
			v.poll = errors.New("not " + naming(secret) + " but " + naming("ФФФФ"))
			v.Advance(time.Second)
			v.RequireContains("poll failed: not")
			v.everywhere(name+", after a new one", secret+"Ф")
		}
	}
}

// An editor that has no setting behind it hides what it had, and what Submit does with the value.
func TestTheSecretOfAnEditor(t *testing.T) {
	t.Parallel()
	for _, secret := range secrets() {
		v := &vault{}
		openVault(t, v, store.NewMemory(), dashygotui.Option[kept]{Label: "PIN", Modal: func(*keptCtx) keptModal {
			return &modal.Edit[kept]{Title: "PIN", Secret: true, Current: "ЪЪЪЪ", Initial: "ЪЪЪ",
				Validate: func(s string) error {
					if s == secret {
						return nil
					}
					return errors.New(naming(s) + " is too short")
				},
				Submit: func(c *keptCtx, s string) tea.Cmd {
					c.FlashError(naming("ЪЪЪЪ") + naming(s))
					return c.RunTask("pin", "Trying "+naming(s), func(context.Context) (string, error) { return "", errors.New(naming(s)) })
				}}
		}})
		v.Press("home", "enter", "enter")
		v.RequireContains("too short")
		v.clean("refused", "Ъ")
		v.Press("ctrl+u")
		v.Send(tea.PasteMsg{Content: secret})
		v.Press("enter")
		v.everywhere("submitted", secret+"Ъ")
	}
}

// Before the first poll the state may be empty, and a Get is not asked. Without a Poll it is there
// from the start.
func TestTheStateIsNotAskedTooEarly(t *testing.T) {
	setting := stdaddons.Text[kept]{Label: "Password", Secret: true, Status: func(kept) dashygotui.Status { return dashygotui.Status{} },
		Get:  func(s kept) string { return s.app.name },
		Save: func(context.Context, kept, string) (string, error) { return "", nil }}
	cfg := keptConfig(&app{}, store.NewMemory(), setting)
	cfg.Initial, cfg.Poll = kept{}, func(context.Context) (kept, error) { return kept{}, errors.New("not yet") }
	dashtest.New(t, cfg, 100, 30).RequireContains("poll failed: not yet")

	cfg.Initial, cfg.Poll = kept{app: &app{name: "hunter2"}}, nil
	cfg.Map.Shortcuts = []dashygotui.Shortcut[kept]{{Key: "s", Do: func(c *keptCtx) { c.FlashError("not hunter2") }}}
	d := dashtest.New(t, cfg, 100, 30)
	d.Press("s")
	d.RequireContains("✗ not ***")
}

// An error with a secret in it reads "***", and is still the error that it was.
func TestAMaskedErrorIsStillTheSame(t *testing.T) {
	refused := errors.New("refused")
	setting := stdaddons.Text[kept]{Key: "token", Label: "Token", Secret: true, Default: "hunter2"}
	var got error
	cfg := keptConfig(&app{}, store.NewMemory(), setting)
	cfg.Map.Shortcuts = []dashygotui.Shortcut[kept]{{Key: "s", Run: func(c *keptCtx) tea.Cmd {
		return c.RunTask("login", "", func(context.Context) (string, error) { return "", fmt.Errorf("hunter2: %w", refused) },
			func(_ *keptCtx, r dashygotui.TaskResult) tea.Cmd { got = r.Err; return nil })
	}}}
	dashtest.New(t, cfg, 100, 30).Press("s")
	if got == nil || got.Error() != "***: refused" || !errors.Is(got, refused) {
		t.Errorf("the task ended with %v, want one that says ***: refused and is it", got)
	}
}
