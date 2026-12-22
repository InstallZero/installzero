package tui

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"time"

	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/InstallZero/installzero/internal/ui"
)

// tailLines is how much of the running block's output stays on screen.
const tailLines = 4

// Options configure a Session.
type Options struct {
	Name    string // the project, for the window title
	Total   int    // steps in the plan
	IDWidth int    // widest step id, to align the finished lines
	Cancel  func() // called on ctrl+c
	In      *os.File
	Out     *os.File
}

// Session is the running display. Its methods may be called from any
// goroutine; lines printed through it stay above the live area in order.
type Session struct {
	p       *tea.Program
	done    chan struct{}
	o       Options
	mu      sync.Mutex
	partial []byte
	tail    *tailWriter
	theme   Theme
	width   int
	started map[string]time.Time
}

// Start shows the display until Stop.
func Start(o Options) *Session {
	s := &Session{done: make(chan struct{}), o: o, width: 80, started: map[string]time.Time{}}
	s.tail = &tailWriter{s: s}
	m := newModel(o, s)
	s.theme = m.theme
	s.p = tea.NewProgram(m, tea.WithInput(o.In), tea.WithOutput(o.Out), tea.WithoutSignalHandler())
	go func() {
		defer close(s.done)
		s.p.Run()
	}()
	return s
}

// Ending is how the install ended, for the notification sent as the display
// stops.
type Ending struct {
	Outcome     Outcome
	Title, Body string
}

// Stop ends the display, notifying the user of e (when the terminal shows
// notifications, and with the bell), and returns the theme it settled on (the
// terminal's background, once it answered).
func (s *Session) Stop(e Ending) Theme {
	s.flushPartial()
	s.p.Send(stopMsg{e})
	<-s.done
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.theme
}

type (
	stepMsg struct {
		id, title string
		number    int
		at        time.Time
	}
	blockMsg struct{ kind string }
	subMsg   struct {
		pct   float64
		label string
	}
	tailMsg   struct{ line string }
	noteMsg   struct{ text string }
	resultMsg struct{ id, status string }
	askMsg    struct {
		q     string
		def   bool
		reply chan bool
	}
	stopMsg struct{ e Ending }
)

// Step starts a step.
func (s *Session) Step(number int, id, title string) {
	now := time.Now()
	s.mu.Lock()
	s.started[id] = now
	s.mu.Unlock()
	s.p.Send(stepMsg{id: id, title: title, number: number, at: now})
}

// Block shows which block of the running step runs.
func (s *Session) Block(kind string) { s.p.Send(blockMsg{kind}) }

// SetSub shows the running block's own progress (0-100), or clears it (-1).
func (s *Session) SetSub(pct float64, label string) { s.p.Send(subMsg{pct, label}) }

// Paint leaves s as it is: the display styles the output tail itself.
func (s *Session) Paint(str string, _ ...string) string { return str }

// Tail is where the running block's output goes: its last lines are shown
// under the step.
func (s *Session) Tail() io.Writer { return s.tail }

// Note shows a line (a download's progress) above the overall bar; "" clears it.
func (s *Session) Note(text string) { s.p.Send(noteMsg{text}) }

// Fix prints what a fixer did for the running step.
func (s *Session) Fix(text string) {
	s.flushPartial()
	s.mu.Lock()
	t := s.theme
	s.mu.Unlock()
	s.p.Println("    " + lipgloss.NewStyle().Foreground(t.Warn).Render(t.Glyph.Fix+" fix: ") + text)
}

// Result prints a finished step's line and clears the live area.
func (s *Session) Result(id, title, status, reason string) {
	s.mu.Lock()
	at, ok := s.started[id]
	s.mu.Unlock()
	var d time.Duration
	if ok {
		d = time.Since(at)
	}
	s.flushPartial()
	s.p.Println(s.resultLine(id, title, status, reason, d))
	s.p.Send(resultMsg{id, status})
}

// Write prints p above the live area, a line at a time.
func (s *Session) Write(p []byte) (int, error) {
	s.mu.Lock()
	s.partial = append(s.partial, p...)
	var lines []string
	for {
		i := bytes.IndexByte(s.partial, '\n')
		if i < 0 {
			break
		}
		lines = append(lines, strings.TrimRight(string(s.partial[:i]), "\r"))
		s.partial = s.partial[i+1:]
	}
	s.mu.Unlock()
	for _, l := range lines {
		if l == "" {
			l = " " // Println drops an empty line
		}
		s.p.Println(l)
	}
	return len(p), nil
}

func (s *Session) flushPartial() {
	s.mu.Lock()
	rest := string(s.partial)
	s.partial = nil
	s.mu.Unlock()
	if strings.TrimSpace(rest) != "" {
		s.p.Println(rest)
	}
}

// Ask shows q (ending in [y/N] or [Y/n]) and waits for y, n or Enter.
func (s *Session) Ask(q string) bool {
	s.flushPartial()
	reply := make(chan bool, 1)
	s.p.Send(askMsg{q: strings.TrimSpace(q), def: strings.Contains(q, "[Y/n]"), reply: reply})
	select {
	case a := <-reply:
		return a
	case <-s.done:
		return false
	}
}

type tailWriter struct {
	s       *Session
	partial []byte
}

func (w *tailWriter) Write(p []byte) (int, error) {
	w.partial = append(w.partial, p...)
	for {
		i := bytes.IndexByte(w.partial, '\n')
		if i < 0 {
			break
		}
		w.s.p.Send(tailMsg{strings.TrimRight(string(w.partial[:i]), "\r")})
		w.partial = w.partial[i+1:]
	}
	return len(p), nil
}

type model struct {
	o        Options
	s        *Session
	theme    Theme
	spin     spinner.Model
	width    int
	done     int
	step     *stepMsg
	block    string
	sub      float64
	subLabel string
	tail     []string
	note     string
	ask      *askMsg
	began    time.Time
	stopping bool
	failed   bool // a step failed: the taskbar shows red
	focused  bool // the terminal window has focus, once it has said so
	focusSet bool
}

func newModel(o Options, s *Session) *model {
	t := NewTheme(DarkGuess())
	m := &model{o: o, s: s, theme: t, width: 80, sub: -1, began: time.Now()}
	m.spin = spinner.New(spinner.WithSpinner(t.Glyph.Spinner), spinner.WithStyle(lipgloss.NewStyle().Foreground(t.Accent)))
	return m
}

func (m *model) Init() tea.Cmd {
	return tea.Batch(m.spin.Tick, tea.RequestBackgroundColor)
}

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.s.mu.Lock()
		m.s.width = msg.Width
		m.s.mu.Unlock()
	case tea.BackgroundColorMsg:
		m.theme = NewTheme(msg.IsDark())
		m.spin.Style = lipgloss.NewStyle().Foreground(m.theme.Accent)
		m.s.mu.Lock()
		m.s.theme = m.theme
		m.s.mu.Unlock()
	case tea.KeyPressMsg:
		return m, m.key(msg.String())
	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spin, cmd = m.spin.Update(msg)
		return m, cmd
	case stepMsg:
		m.step, m.block, m.sub, m.subLabel, m.tail = &msg, "", -1, "", nil
	case blockMsg:
		m.block, m.sub, m.subLabel = msg.kind, -1, ""
	case subMsg:
		m.sub, m.subLabel = msg.pct, msg.label
	case tailMsg:
		if l := strings.TrimSpace(msg.line); l != "" {
			m.tail = append(m.tail, l)
			if len(m.tail) > tailLines {
				m.tail = m.tail[len(m.tail)-tailLines:]
			}
		}
	case noteMsg:
		m.note = msg.text
	case tea.FocusMsg:
		m.focused, m.focusSet = true, true
	case tea.BlurMsg:
		m.focused, m.focusSet = false, true
	case resultMsg:
		m.done++
		m.failed = m.failed || msg.status == "failed" || msg.status == "refused"
		if m.step != nil && m.step.id == msg.id {
			m.step, m.tail, m.sub = nil, nil, -1
		}
	case askMsg:
		m.ask = &msg
		return m, tea.Batch(m.attention("InstallZero needs you", msg.q)...)
	case stopMsg:
		m.stopping = true
		return m, tea.Sequence(append(m.attention(msg.e.Title, msg.e.Body), tea.Quit)...)
	}
	return m, nil
}

// attention asks for the user: a desktop notification where the terminal
// shows them (Windows Terminal 1.26+ with allowOSC777), and the bell, which
// flashes the taskbar button, unless the window is in front.
func (m *model) attention(title, body string) []tea.Cmd {
	if m.focusSet && m.focused {
		return nil
	}
	return []tea.Cmd{
		tea.SendNotification(tea.Notification{Title: title, Body: body, OnlyWhenUnfocused: true}),
		tea.Raw("\a"),
	}
}

func (m *model) key(k string) tea.Cmd {
	if k == "ctrl+c" {
		if m.ask != nil {
			m.answer(false)
		}
		if m.o.Cancel != nil {
			m.o.Cancel()
		}
		return tea.Println(lipgloss.NewStyle().Foreground(m.theme.Warn).Render("  Stopping: the running command is being ended ..."))
	}
	if m.ask == nil {
		return nil
	}
	switch strings.ToLower(k) {
	case "y":
		m.answer(true)
	case "n", "esc":
		m.answer(false)
	case "enter":
		m.answer(m.ask.def)
	default:
		return nil
	}
	return nil
}

func (m *model) answer(a bool) {
	q := m.ask
	m.ask = nil
	q.reply <- a
}

// resultLine is a finished step's line, with the reason under it when the
// step did not get done.
func (s *Session) resultLine(id, title, status, reason string, d time.Duration) string {
	s.mu.Lock()
	t, width := s.theme, s.width
	s.mu.Unlock()
	muted := lipgloss.NewStyle().Foreground(t.Muted)
	glyph, c, words := t.Status(status)
	mark := lipgloss.NewStyle().Foreground(c).Bold(true).Render(glyph)
	name := lipgloss.NewStyle().Bold(true).Width(s.o.IDWidth + 2).Render(id)
	when := ""
	if d >= time.Second {
		when = "  " + muted.Render(ui.Elapsed(d))
	}
	line := fmt.Sprintf("  %s %s%s  %s%s", mark, name, title, lipgloss.NewStyle().Foreground(c).Render(words), when)
	switch status {
	case "failed", "refused", "not-approved", "restart-needed", "sign-out-needed":
		if reason != "" {
			line += "\n" + muted.Render("      "+ansi.Truncate(reason, max(20, width-8), "…"))
		}
	}
	return line
}

func (m *model) View() tea.View {
	if m.stopping {
		return tea.NewView("")
	}
	t := m.theme
	muted := lipgloss.NewStyle().Foreground(t.Muted)
	var b strings.Builder
	if m.step != nil {
		head := lipgloss.NewStyle().Bold(true).Foreground(t.Text).Render(m.step.id) + "  " + m.step.title
		meta := []string{}
		if m.block != "" {
			meta = append(meta, m.block)
		}
		meta = append(meta, ui.Elapsed(time.Since(m.step.at)))
		line := fmt.Sprintf("  %s %s  %s", m.spin.View(), head, muted.Render(strings.Join(meta, " · ")))
		if m.sub >= 0 {
			label := m.subLabel
			if label != "" {
				label += " "
			}
			line += "  " + muted.Render(label) + t.Bar(m.sub/100, 12) + muted.Render(fmt.Sprintf(" %3.0f%%", m.sub))
		}
		b.WriteString(ansi.Truncate(line, m.width-1, "…") + "\n")
		for _, l := range m.tail {
			b.WriteString(muted.Render(ansi.Truncate("    "+t.Glyph.Pipe+" "+l, m.width-1, "…")) + "\n")
		}
	}
	if m.note != "" {
		b.WriteString(ansi.Truncate("  "+m.note, m.width-1, "…") + "\n")
	}
	if m.ask != nil {
		hint := "y yes · n no · enter "
		if m.ask.def {
			hint += "yes"
		} else {
			hint += "no"
		}
		box := lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(t.Warn).Padding(0, 1).MarginLeft(2).
			Width(min(m.width-4, 76)).
			Render(lipgloss.NewStyle().Bold(true).Foreground(t.Warn).Render(m.ask.q) + "\n" + muted.Render(hint))
		b.WriteString(box + "\n")
	}
	frac := 0.0
	if m.o.Total > 0 {
		frac = float64(m.done) / float64(m.o.Total)
	}
	b.WriteString(fmt.Sprintf("  %s %s", t.Bar(frac, min(30, max(10, m.width-30))), muted.Render(fmt.Sprintf("%d/%d steps · %s", m.done, m.o.Total, ui.Elapsed(time.Since(m.began))))))
	v := tea.NewView(b.String())
	v.ReportFocus = true
	v.WindowTitle, v.ProgressBar = m.taskbar()
	return v
}

// taskbar is the window title and the taskbar button's progress (Windows
// Terminal): yellow while a question waits, red once a step failed, a pulse
// before the first step is done.
func (m *model) taskbar() (string, *tea.ProgressBar) {
	title := "InstallZero"
	if m.o.Name != "" {
		title += " · " + m.o.Name
	}
	pct := 0
	if m.o.Total > 0 {
		pct = 100 * m.done / m.o.Total
	}
	switch {
	case m.ask != nil:
		return title + " · waiting for you", tea.NewProgressBar(tea.ProgressBarWarning, max(pct, 1))
	case m.failed:
		return fmt.Sprintf("%s · %d/%d · failed", title, m.done, m.o.Total), tea.NewProgressBar(tea.ProgressBarError, max(pct, 1))
	}
	if m.step != nil {
		title += fmt.Sprintf(" · %d/%d · %s", m.done, m.o.Total, m.step.id)
	}
	if m.done == 0 {
		return title, tea.NewProgressBar(tea.ProgressBarIndeterminate, 0)
	}
	return title, tea.NewProgressBar(tea.ProgressBarDefault, pct)
}
