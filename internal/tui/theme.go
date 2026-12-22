// Package tui is installzero install's interactive display: a Bubble Tea
// program that shows the running step with a spinner, its latest output and
// the overall progress, collapses each finished step into one line above it,
// asks questions in place, and ends in a Lip Gloss summary card.
package tui

import (
	"image/color"
	"os"
	"runtime"
	"strconv"
	"strings"

	"charm.land/bubbles/v2/spinner"
	"charm.land/lipgloss/v2"
)

// Theme is the palette and glyphs, for a dark or light terminal.
type Theme struct {
	Accent, OK, Warn, Fail, Muted, Text color.Color
	Glyph                               Glyphs
}

// Glyphs are the marks drawn for each outcome; Windows' classic console
// font has no braille or check marks, so it gets ASCII ones.
type Glyphs struct {
	OK, Fail, Skip, Attention, Restart, Pending, Fix, Pipe, Full, Empty string
	Spinner                                                             spinner.Spinner
}

var unicodeGlyphs = Glyphs{
	OK: "✓", Fail: "✗", Skip: "–", Attention: "!", Restart: "↻", Pending: "·", Fix: "↳", Pipe: "│",
	Full: "█", Empty: "░", Spinner: spinner.Dot,
}

var asciiGlyphs = Glyphs{
	OK: "+", Fail: "x", Skip: "-", Attention: "!", Restart: "~", Pending: ".", Fix: ">", Pipe: "|",
	Full: "█", Empty: "░", Spinner: spinner.Line,
}

// NewTheme is the palette for a dark (or light) background.
func NewTheme(dark bool) Theme {
	pick := lipgloss.LightDark(dark)
	t := Theme{
		Accent: pick(lipgloss.Color("#0F766E"), lipgloss.Color("#2DD4BF")),
		OK:     pick(lipgloss.Color("#15803D"), lipgloss.Color("#4ADE80")),
		Warn:   pick(lipgloss.Color("#B45309"), lipgloss.Color("#FBBF24")),
		Fail:   pick(lipgloss.Color("#B91C1C"), lipgloss.Color("#F87171")),
		Muted:  pick(lipgloss.Color("#6B7280"), lipgloss.Color("#8B8FA3")),
		Text:   pick(lipgloss.Color("#1F2937"), lipgloss.Color("#E5E7EB")),
		Glyph:  unicodeGlyphs,
	}
	if !unicodeConsole() {
		t.Glyph = asciiGlyphs
	}
	return t
}

// unicodeConsole reports whether the terminal's font is likely to draw
// braille and check marks: anywhere but Windows' classic console host.
func unicodeConsole() bool {
	if runtime.GOOS != "windows" {
		return true
	}
	return os.Getenv("WT_SESSION") != "" || os.Getenv("TERM_PROGRAM") != "" || os.Getenv("ConEmuPID") != ""
}

// DarkGuess is whether the background is dark, from COLORFGBG when the
// terminal sets it; most terminals are dark.
func DarkGuess() bool {
	if v := os.Getenv("COLORFGBG"); v != "" {
		parts := strings.Split(v, ";")
		if bg, err := strconv.Atoi(parts[len(parts)-1]); err == nil {
			return bg < 7 || bg == 8
		}
	}
	return true
}

func (t Theme) fg(c color.Color) lipgloss.Style { return lipgloss.NewStyle().Foreground(c) }

// Status is how a step's outcome is drawn: its mark, color and words.
func (t Theme) Status(status string) (glyph string, c color.Color, words string) {
	g := t.Glyph
	switch status {
	case "done":
		return g.OK, t.OK, "installed"
	case "already-done":
		return g.OK, t.OK, "already done"
	case "not-applicable":
		return g.Skip, t.Muted, "not for this machine"
	case "skipped":
		return g.Skip, t.Muted, "skipped"
	case "not-approved":
		return g.Attention, t.Warn, "not approved"
	case "refused":
		return g.Fail, t.Fail, "refused"
	case "failed":
		return g.Fail, t.Fail, "failed"
	case "restart-needed":
		return g.Restart, t.Warn, "restart Windows to continue"
	case "sign-out-needed":
		return g.Restart, t.Warn, "sign out and in to continue"
	case "not-run":
		return g.Pending, t.Muted, "not run"
	}
	return g.Pending, t.Muted, status
}

// Bar is a progress bar of width cells for frac (0-1).
func (t Theme) Bar(frac float64, width int) string {
	frac = max(0, min(frac, 1))
	n := int(frac*float64(width) + 0.5)
	return t.fg(t.Accent).Render(strings.Repeat(t.Glyph.Full, n)) + t.fg(t.Muted).Render(strings.Repeat(t.Glyph.Empty, width-n))
}
