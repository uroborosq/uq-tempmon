package tui

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/charmbracelet/lipgloss"
	"uq-tempmon/internal/monitor"
)

const (
	barMinPanelWidth = 30
	temperatureWidth = 6 // " 53.2°"
)

// barCells returns how many cells of a bar are filled and where the warning
// tick sits (-1 when warning and critical coincide or the tick is off-scale).
func barCells(row monitor.Row, width int) (filled, warnAt int) {
	warnAt = -1
	if width <= 0 {
		return 0, warnAt
	}
	if row.Status != monitor.Error {
		filled = int(heatFraction(row.Temperature, row.CriticalThreshold)*float64(width) + 0.5)
	}
	if row.WarningThreshold < row.CriticalThreshold && row.WarningThreshold > barScaleMin {
		warnAt = int(heatFraction(row.WarningThreshold, row.CriticalThreshold) * float64(width))
		if warnAt >= width {
			warnAt = -1
		}
	}
	return filled, warnAt
}

func renderBar(row monitor.Row, width int, base lipgloss.Style) string {
	filled, warnAt := barCells(row, width)
	var bar strings.Builder
	for i := 0; i < width; i++ {
		switch {
		case i == warnAt:
			bar.WriteString(base.Foreground(colorWarning).Render("┃"))
		case i < filled:
			bar.WriteString(base.Foreground(heatColor(float64(i+1) / float64(width))).Render("━"))
		default:
			bar.WriteString(base.Foreground(colorTrack).Render("─"))
		}
	}
	return bar.String()
}

func panelBorderColor(group sensorGroup, selected string) lipgloss.TerminalColor {
	worst, focused := monitor.Normal, false
	for _, row := range group.rows {
		focused = focused || (selected != "" && row.ID == selected)
		switch row.Status {
		case monitor.Critical:
			worst = monitor.Critical
		case monitor.Warning:
			if worst == monitor.Normal {
				worst = monitor.Warning
			}
		}
	}
	switch {
	case worst != monitor.Normal:
		return statusColor(worst)
	case focused:
		return colorAccent
	default:
		return colorDim
	}
}

// frameTop draws "╭─ left ───── right ─╮"; right is dropped when it does not fit.
func frameTop(left, right string, width int, border, title lipgloss.Style) string {
	if width < 2 {
		return border.Render(fit("╭", width))
	}
	inner := width - 2
	if inner < 6 {
		return border.Render("╭" + strings.Repeat("─", inner) + "╮")
	}
	if utf8.RuneCountInString(left) > inner-4 {
		left = fit(left, inner-4)
	}
	used := utf8.RuneCountInString(left) + 3
	tail := ""
	if right != "" && used+lipgloss.Width(right)+3 < inner {
		used += lipgloss.Width(right) + 3
		tail = " " + right + " " + border.Render("─")
	}
	return border.Render("╭─") + " " + title.Render(left) + " " + border.Render(strings.Repeat("─", inner-used)) + tail + border.Render("╮")
}

func frameBottom(width int, border lipgloss.Style) string {
	if width < 2 {
		return border.Render(fit("╰", width))
	}
	return border.Render("╰" + strings.Repeat("─", width-2) + "╯")
}

func sensorLine(row monitor.Row, selected bool, inner int) string {
	base := lipgloss.NewStyle()
	marker := " "
	name := base.Foreground(colorText)
	if selected {
		base = base.Background(colorSelected)
		marker = "▌"
		name = base.Foreground(colorText).Bold(true)
	}
	value := base.Foreground(rowColor(row))
	if row.Status == monitor.Critical {
		value = value.Bold(true)
	}
	temperature := fmt.Sprintf("%5.1f°", row.Temperature)
	if row.Status == monitor.Error {
		temperature = "   ERR"
		name = name.Foreground(colorError)
	}
	// marker + name + " " + temperature + [" " + bar] + " "
	rest := inner - 1 - 1 - temperatureWidth - 1
	if rest < 3 {
		return base.Foreground(colorAccent).Render(marker) + name.Render(fit(row.Label, inner-1))
	}
	barWidth := 0
	if inner+2 >= barMinPanelWidth {
		barWidth = (rest - 1) * 4 / 7
		rest -= barWidth + 1
	}
	line := base.Foreground(colorAccent).Render(marker) + name.Render(fit(row.Label, rest)) + base.Render(" ") + value.Render(fit(temperature, temperatureWidth))
	if barWidth > 0 {
		line += base.Render(" ") + renderBar(row, barWidth, base)
	}
	return line + base.Render(" ")
}

// renderPanel draws one adapter: a rounded frame and one line per sensor.
func renderPanel(group sensorGroup, selected string, width int) []string {
	border := lipgloss.NewStyle().Foreground(panelBorderColor(group, selected))
	title := textStyle.Bold(true)
	lines := make([]string, 0, group.height())
	driver := ""
	if group.driver != "" && group.driver != group.adapter {
		driver = dimStyle.Render(group.driver)
	}
	lines = append(lines, frameTop(group.adapter, driver, width, border, title))
	for _, row := range group.rows {
		if width < 2 {
			lines = append(lines, border.Render(fit("│", width)))
			continue
		}
		isSelected := selected != "" && row.ID == selected && width >= barMinPanelWidth
		lines = append(lines, border.Render("│")+fitStyled(sensorLine(row, isSelected, width-2), width-2)+border.Render("│"))
	}
	return append(lines, frameBottom(width, border))
}
