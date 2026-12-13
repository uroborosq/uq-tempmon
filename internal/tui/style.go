package tui

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/charmbracelet/lipgloss"
	"uq-tempmon/internal/monitor"
)

const barScaleMin = 20.0 // °C at the left edge of every bar

var (
	colorCool     = lipgloss.Color("#56B6C2")
	colorWarning  = lipgloss.Color("#E5C07B")
	colorCritical = lipgloss.Color("#E06C75")
	colorError    = lipgloss.Color("#7F848E")
	colorAccent   = lipgloss.Color("#61AFEF")
	colorText     = lipgloss.AdaptiveColor{Light: "#383A42", Dark: "#D7DAE0"}
	colorDim      = lipgloss.AdaptiveColor{Light: "#A0A1A7", Dark: "#5C6370"}
	colorTrack    = lipgloss.AdaptiveColor{Light: "#D4D4D6", Dark: "#3B4048"}
	colorSelected = lipgloss.AdaptiveColor{Light: "#E5E5E6", Dark: "#2C313A"}

	textStyle   = lipgloss.NewStyle().Foreground(colorText)
	dimStyle    = lipgloss.NewStyle().Foreground(colorDim)
	trackStyle  = lipgloss.NewStyle().Foreground(colorTrack)
	accentStyle = lipgloss.NewStyle().Foreground(colorAccent).Bold(true)
	brandStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("#1E2127")).Background(colorAccent).Bold(true)
)

var heatStops = []struct {
	at      float64
	r, g, b float64
}{
	{0, 0x56, 0xB6, 0xC2},
	{0.5, 0x98, 0xC3, 0x79},
	{0.8, 0xE5, 0xC0, 0x7B},
	{1, 0xE0, 0x6C, 0x75},
}

// heatColor maps 0 (cold) .. 1 (at the critical threshold) to teal → green → yellow → red.
func heatColor(frac float64) lipgloss.Color {
	if !(frac > 0) {
		frac = 0
	}
	if frac > 1 {
		frac = 1
	}
	for i := 1; i < len(heatStops); i++ {
		lo, hi := heatStops[i-1], heatStops[i]
		if frac <= hi.at {
			t := (frac - lo.at) / (hi.at - lo.at)
			mix := func(a, b float64) int { return int(a + (b-a)*t + 0.5) }
			return lipgloss.Color(fmt.Sprintf("#%02X%02X%02X", mix(lo.r, hi.r), mix(lo.g, hi.g), mix(lo.b, hi.b)))
		}
	}
	return colorCritical
}

// heatFraction places a temperature on the bar scale of a sensor.
func heatFraction(temperature, critical float64) float64 {
	span := critical - barScaleMin
	if !(span > 0) {
		if temperature >= critical {
			return 1
		}
		return 0
	}
	frac := (temperature - barScaleMin) / span
	if !(frac > 0) {
		return 0
	}
	if frac > 1 {
		return 1
	}
	return frac
}

func statusColor(status monitor.Status) lipgloss.TerminalColor {
	switch status {
	case monitor.Warning:
		return colorWarning
	case monitor.Critical:
		return colorCritical
	case monitor.Error:
		return colorError
	default:
		return colorCool
	}
}

func rowColor(row monitor.Row) lipgloss.TerminalColor {
	if row.Status != monitor.Normal {
		return statusColor(row.Status)
	}
	return heatColor(heatFraction(row.Temperature, row.CriticalThreshold))
}

// fit pads or truncates plain text to exactly width cells.
func fit(text string, width int) string {
	if width <= 0 {
		return ""
	}
	count := utf8.RuneCountInString(text)
	if count <= width {
		return text + strings.Repeat(" ", width-count)
	}
	if width == 1 {
		return "…"
	}
	return string([]rune(text)[:width-1]) + "…"
}

// fitStyled pads or truncates already styled text to exactly width cells.
func fitStyled(text string, width int) string {
	if width <= 0 {
		return ""
	}
	if got := lipgloss.Width(text); got > width {
		text = lipgloss.NewStyle().MaxWidth(width).Render(text)
	}
	if got := lipgloss.Width(text); got < width {
		text += strings.Repeat(" ", width-got)
	}
	return text
}
