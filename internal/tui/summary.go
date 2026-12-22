package tui

import (
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"

	"github.com/InstallZero/installzero/internal/ui"
)

// Outcome is how an install ended.
type Outcome int

const (
	Installed Outcome = iota
	Waiting           // on a restart, a sign-out or the user
	Stopped
)

// Step is one step in the summary.
type Step struct {
	ID, Title, Status, Reason string
}

// Summary is the card an install ends with.
type Summary struct {
	Outcome  Outcome
	Headline string
	Detail   string
	Elapsed  time.Duration
	Steps    []Step
	Stats    []string // "38 blocks", "1 approval", ...
	Next     []string // what to do now
}

// countOrder is the order statuses are counted in on the card.
var countOrder = []string{"done", "already-done", "skipped", "not-applicable", "not-approved", "refused", "failed", "restart-needed", "sign-out-needed", "not-run"}

// Render draws s as a card at most width columns wide.
func (t Theme) Render(s Summary, width int) string {
	inner := max(40, min(width, 100)-4)
	color, glyph := t.OK, t.Glyph.OK
	switch s.Outcome {
	case Waiting:
		color, glyph = t.Warn, t.Glyph.Restart
	case Stopped:
		color, glyph = t.Fail, t.Glyph.Fail
	}
	muted := lipgloss.NewStyle().Foreground(t.Muted)
	head := lipgloss.NewStyle().Foreground(color).Bold(true).Render(glyph + " " + s.Headline)
	took := muted.Render(ui.Elapsed(s.Elapsed))
	if gap := inner - lipgloss.Width(head) - lipgloss.Width(took); gap > 1 {
		head += strings.Repeat(" ", gap) + took
	} else {
		head += "  " + took
	}
	lines := []string{head}
	if s.Detail != "" {
		lines = append(lines, wrap(s.Detail, inner))
	}

	counts := map[string]int{}
	for _, st := range s.Steps {
		counts[st.Status]++
	}
	var parts []string
	for _, k := range countOrder {
		if n := counts[k]; n > 0 {
			_, c, words := t.Status(k)
			parts = append(parts, lipgloss.NewStyle().Foreground(c).Render(fmt.Sprintf("%d %s", n, words)))
		}
	}
	if len(parts) > 0 {
		lines = append(lines, "", strings.Join(parts, muted.Render(" · ")))
	}
	for _, st := range s.Steps {
		switch st.Status {
		case "failed", "refused", "not-approved", "restart-needed", "sign-out-needed":
			g, c, words := t.Status(st.Status)
			l := lipgloss.NewStyle().Foreground(c).Render(g+" "+st.ID) + " " + st.Title + muted.Render(": "+words)
			if st.Reason != "" {
				l += "\n" + muted.Render("  "+ansi.Truncate(st.Reason, inner-2, "…"))
			}
			lines = append(lines, l)
		}
	}
	if len(s.Stats) > 0 {
		lines = append(lines, muted.Render(wrap(strings.Join(s.Stats, " · "), inner)))
	}
	if len(s.Next) > 0 {
		lines = append(lines, "")
		for _, n := range s.Next {
			lines = append(lines, wrap(n, inner))
		}
	}
	return lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(color).Padding(0, 1).
		Render(strings.Join(lines, "\n"))
}

// wrap breaks s at spaces only, so a path stays whole unless it is wider
// than the card.
func wrap(s string, width int) string {
	var lines []string
	line := ""
	for _, w := range strings.Fields(s) {
		switch {
		case line == "":
			line = w
		case ansi.StringWidth(line)+1+ansi.StringWidth(w) <= width:
			line += " " + w
		default:
			lines = append(lines, line)
			line = w
		}
		for ansi.StringWidth(line) > width {
			lines = append(lines, ansi.Truncate(line, width, ""))
			line = ansi.TruncateLeft(line, width, "")
		}
	}
	return strings.Join(append(lines, line), "\n")
}

// Print writes the card to w, in the colors f supports (none when f is not
// a terminal or NO_COLOR is set).
func (t Theme) Print(w io.Writer, f *os.File, s Summary, width int) {
	out := &colorprofile.Writer{Forward: w, Profile: colorprofile.Detect(f, os.Environ())}
	fmt.Fprintln(out, t.Render(s, width))
}
