package tui

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func TestWrapKeepsPathsWhole(t *testing.T) {
	got := wrap(`Progress is in C:\Users\me\iz-demo\.installzero\lock.json.`, 30)
	want := "Progress is in\n" + `C:\Users\me\iz-demo\.installze` + "\n" + `ro\lock.json.`
	if got != want {
		t.Fatalf("wrap:\n%s\nwant:\n%s", got, want)
	}
	if got := wrap("a b c", 10); got != "a b c" {
		t.Fatalf("short text wrapped: %q", got)
	}
}

func TestRender(t *testing.T) {
	th := NewTheme(true)
	th.Glyph = asciiGlyphs
	s := Summary{
		Outcome: Waiting, Headline: "demo needs your approval", Elapsed: 75 * time.Second,
		Steps: []Step{
			{ID: "tools", Status: "done"},
			{ID: "config", Status: "already-done"},
			{ID: "runtime", Title: "Shared runtime", Status: "not-approved", Reason: "has machine-wide commands"},
		},
		Stats: []string{"6 blocks run", "1 question asked"},
		Next:  []string{"Run installzero install again."},
	}
	out := ansi.Strip(th.Render(s, 80))
	for _, want := range []string{
		"~ demo needs your approval", "1m15s",
		"1 installed · 1 already done · 1 not approved",
		"! runtime Shared runtime: not approved", "has machine-wide commands",
		"6 blocks run · 1 question asked", "Run installzero install again.",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("card lacks %q:\n%s", want, out)
		}
	}
	for _, l := range strings.Split(out, "\n") {
		if w := ansi.StringWidth(l); w > 80 {
			t.Errorf("line %d wide: %q", w, l)
		}
	}
}

func TestAskKeys(t *testing.T) {
	for _, c := range []struct {
		key  string
		def  bool
		want bool
	}{
		{"y", false, true}, {"Y", false, true}, {"n", true, false}, {"esc", true, false},
		{"enter", false, false}, {"enter", true, true}, {"ctrl+c", true, false},
	} {
		m := newModel(Options{}, &Session{})
		reply := make(chan bool, 1)
		m.ask = &askMsg{q: "Run it?", def: c.def, reply: reply}
		m.key(c.key)
		select {
		case got := <-reply:
			if got != c.want {
				t.Errorf("%s (default %v) = %v, want %v", c.key, c.def, got, c.want)
			}
		default:
			t.Errorf("%s left the question unanswered", c.key)
		}
		if m.ask != nil {
			t.Errorf("%s left the question on screen", c.key)
		}
	}
	m := newModel(Options{}, &Session{})
	reply := make(chan bool, 1)
	m.ask = &askMsg{reply: reply}
	m.key("x")
	if m.ask == nil || len(reply) != 0 {
		t.Error("another key answered the question")
	}
}

func TestTaskbar(t *testing.T) {
	m := newModel(Options{Name: "demo", Total: 4}, &Session{})
	check := func(what, title string, state tea.ProgressBarState, value int) {
		t.Helper()
		gotTitle, bar := m.taskbar()
		if gotTitle != title || bar.State != state || (state != tea.ProgressBarIndeterminate && bar.Value != value) {
			t.Errorf("%s: %q %v %d, want %q %v %d", what, gotTitle, bar.State, bar.Value, title, state, value)
		}
	}
	check("start", "InstallZero · demo", tea.ProgressBarIndeterminate, 0)
	m.Update(stepMsg{id: "tools", at: time.Now()})
	m.Update(resultMsg{id: "tools", status: "done"})
	m.Update(stepMsg{id: "assets", at: time.Now()})
	check("running", "InstallZero · demo · 1/4 · assets", tea.ProgressBarDefault, 25)
	m.Update(askMsg{q: "Run it? [y/N]", reply: make(chan bool, 1)})
	check("asking", "InstallZero · demo · waiting for you", tea.ProgressBarWarning, 25)
	m.answer(false)
	m.Update(resultMsg{id: "assets", status: "failed"})
	check("failed", "InstallZero · demo · 2/4 · failed", tea.ProgressBarError, 50)
}

func TestAttentionOnlyWhenAway(t *testing.T) {
	m := newModel(Options{}, &Session{})
	if len(m.attention("t", "b")) != 2 {
		t.Error("no attention before the terminal reported focus")
	}
	m.Update(tea.FocusMsg{})
	if m.attention("t", "b") != nil {
		t.Error("attention while the window is in front")
	}
	m.Update(tea.BlurMsg{})
	if len(m.attention("t", "b")) != 2 {
		t.Error("no attention with the window behind others")
	}
}

func TestStatusWords(t *testing.T) {
	th := NewTheme(true)
	for status, words := range map[string]string{
		"done": "installed", "failed": "failed", "restart-needed": "restart Windows to continue", "odd": "odd",
	} {
		if _, _, got := th.Status(status); got != words {
			t.Errorf("%s: %q, want %q", status, got, words)
		}
	}
}
