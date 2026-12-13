package tui

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"uq-tempmon/internal/monitor"
)

const (
	graphMinHeight = 5
	graphMaxHeight = 18
	graphMinWindow = time.Minute
	graphMinSpan   = 10.0 // °C shown on the Y axis at least
	graphAxisWidth = 5    // "  60┤"
)

// brailleBits[y][x] is the dot bit for a 2×4 braille cell.
var brailleBits = [4][2]rune{{0x01, 0x08}, {0x02, 0x10}, {0x04, 0x20}, {0x40, 0x80}}

type dotCanvas struct {
	width, height int // in dots
	cells         [][]rune
}

func newDotCanvas(columns, rows int) *dotCanvas {
	cells := make([][]rune, rows)
	for i := range cells {
		cells[i] = make([]rune, columns)
	}
	return &dotCanvas{width: columns * 2, height: rows * 4, cells: cells}
}

func (c *dotCanvas) set(x, y int) {
	if x < 0 || y < 0 || x >= c.width || y >= c.height {
		return
	}
	c.cells[y/4][x/2] |= brailleBits[y%4][x%2]
}

func (c *dotCanvas) line(x0, y0, x1, y1 int) {
	steps := max(abs(x1-x0), abs(y1-y0))
	if steps == 0 {
		c.set(x0, y0)
		return
	}
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		c.set(x0+int(math.Round(float64(x1-x0)*t)), y0+int(math.Round(float64(y1-y0)*t)))
	}
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func graphStats(row monitor.Row, low, high float64, window time.Duration, hasData bool) []string {
	now := fmt.Sprintf("сейчас %.1f°", row.Temperature)
	if row.Status == monitor.Error {
		now = "сейчас ERR"
	}
	stats := []string{lipgloss.NewStyle().Foreground(rowColor(row)).Bold(true).Render(now)}
	if hasData {
		stats = append(stats, textStyle.Render(fmt.Sprintf("мин %.1f°", low)), textStyle.Render(fmt.Sprintf("макс %.1f°", high)))
	}
	stats = append(stats, lipgloss.NewStyle().Foreground(colorWarning).Render(fmt.Sprintf("warn %.0f°", row.WarningThreshold)))
	stats = append(stats, lipgloss.NewStyle().Foreground(colorCritical).Render(fmt.Sprintf("crit %.0f°", row.CriticalThreshold)))
	return append(stats, dimStyle.Render(fmt.Sprintf("%d мин", int(math.Ceil(window.Minutes())))))
}

// renderGraph draws the history of one sensor as a framed braille chart of
// exactly height lines and width cells. Read errors leave gaps in the curve.
func renderGraph(row monitor.Row, samples []monitor.Sample, now time.Time, width, height int) []string {
	blank := func() []string {
		lines := make([]string, height)
		for i := range lines {
			lines[i] = strings.Repeat(" ", max(width, 0))
		}
		return lines
	}
	plotWidth, plotRows := width-2-graphAxisWidth-1, height-2
	if plotRows < 1 || plotWidth < 4 {
		return blank()
	}

	low, high, hasData := 0.0, 0.0, false
	window := graphMinWindow
	for _, sample := range samples {
		if age := now.Sub(sample.At); age > window {
			window = age
		}
		if sample.Err != nil {
			continue
		}
		if !hasData || sample.Temperature < low {
			low = sample.Temperature
		}
		if !hasData || sample.Temperature > high {
			high = sample.Temperature
		}
		hasData = true
	}
	if window > monitor.HistoryWindow {
		window = monitor.HistoryWindow
	}

	border := lipgloss.NewStyle().Foreground(colorAccent)
	stats := graphStats(row, low, high, window, hasData)
	title := row.Adapter + " · " + row.Label
	top := ""
	for count := len(stats); count >= 0; count-- {
		top = frameTop(title, strings.Join(stats[:count], dimStyle.Render("  ")), width, border, textStyle.Bold(true))
		if count == 0 || strings.Contains(top, "сейчас") {
			break
		}
	}
	lines := []string{top}
	body := func(content string) string {
		return border.Render("│") + fitStyled(content, width-2) + border.Render("│")
	}
	if !hasData {
		for i := 0; i < plotRows; i++ {
			text := ""
			if i == plotRows/2 {
				text = strings.Repeat(" ", max((width-2-10)/2, 0)) + "нет данных"
			}
			lines = append(lines, body(dimStyle.Render(text)))
		}
		return append(lines, frameBottom(width, border))
	}

	bottom, topValue := low-2, high+2
	if span := topValue - bottom; span < graphMinSpan {
		bottom -= (graphMinSpan - span) / 2
		topValue += (graphMinSpan - span) / 2
	}
	span := topValue - bottom
	canvas := newDotCanvas(plotWidth, plotRows)
	dotX := func(at time.Time) int {
		return canvas.width - 1 - int(math.Round(float64(now.Sub(at))/float64(window)*float64(canvas.width-1)))
	}
	dotY := func(temperature float64) int {
		return int(math.Round((topValue - temperature) / span * float64(canvas.height-1)))
	}
	connected := false
	var lastX, lastY int
	for _, sample := range samples {
		if sample.Err != nil || now.Sub(sample.At) > window || sample.At.After(now) {
			connected = false
			continue
		}
		x, y := dotX(sample.At), dotY(sample.Temperature)
		if connected {
			canvas.line(lastX, lastY, x, y)
		} else {
			canvas.set(x, y)
		}
		connected, lastX, lastY = true, x, y
	}

	thresholdRow := func(value float64) int {
		if value <= bottom || value >= topValue {
			return -1
		}
		return dotY(value) / 4
	}
	warnRow, critRow := thresholdRow(row.WarningThreshold), thresholdRow(row.CriticalThreshold)
	for r := 0; r < plotRows; r++ {
		rowValue := topValue - (float64(r)+0.5)/float64(plotRows)*span
		label := "    │"
		if r == 0 || r == plotRows-1 || (plotRows >= 7 && r == plotRows/2) {
			label = fmt.Sprintf("%4.0f┤", rowValue)
		}
		curve := lipgloss.NewStyle().Foreground(heatColor(heatFraction(rowValue, row.CriticalThreshold)))
		guide, guideStyle := "", trackStyle
		switch r {
		case critRow:
			guide, guideStyle = "┄", lipgloss.NewStyle().Foreground(colorCritical).Faint(true)
		case warnRow:
			guide, guideStyle = "┄", lipgloss.NewStyle().Foreground(colorWarning).Faint(true)
		}
		var plot, run strings.Builder
		flush := func(style lipgloss.Style) {
			if run.Len() > 0 {
				plot.WriteString(style.Render(run.String()))
				run.Reset()
			}
		}
		dots := false
		for _, cell := range canvas.cells[r] {
			if (cell != 0) != dots {
				if dots {
					flush(curve)
				} else {
					flush(guideStyle)
				}
				dots = cell != 0
			}
			switch {
			case cell != 0:
				run.WriteRune(0x2800 + cell)
			case guide != "":
				run.WriteString(guide)
			default:
				run.WriteRune(' ')
			}
		}
		if dots {
			flush(curve)
		} else {
			flush(guideStyle)
		}
		lines = append(lines, body(dimStyle.Render(label)+plot.String()))
	}
	return append(lines, frameBottom(width, border))
}
