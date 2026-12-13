package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"uq-tempmon/internal/monitor"
)

// screen is the vertical budget of one frame.
type screen struct {
	lay           layout
	width, height int
	spacer        bool // blank line under the header
	window        int  // lines given to the panel grid
	graphHeight   int  // 0 when the graph does not fit
}

func (m Model) screen() screen {
	s := screen{width: m.width, height: m.height}
	if s.width <= 0 {
		s.width = defaultWidth
	}
	if s.height <= 0 {
		s.height = defaultHeight
	}
	s.lay = newLayout(m.visible, s.width)
	available := s.height - 2 // header and footer
	if m.pollErr != nil {
		available--
	}
	gridHeight := s.lay.height()
	if available-1 >= max(gridHeight, 1) {
		s.spacer = true
		available--
	}
	s.window = max(available, 0)
	if spare := available - gridHeight; gridHeight > 0 && spare >= graphMinHeight {
		s.graphHeight = min(spare, graphMaxHeight)
		s.window = gridHeight
	}
	return s
}

func sortModeName(mode monitor.SortMode) string {
	switch mode {
	case monitor.SortTemperature:
		return "температура"
	case monitor.SortSeverity:
		return "критичность"
	default:
		return "адаптер"
	}
}

func (m Model) headerLine(width int) string {
	summary := monitor.Summarize(m.rows)
	last := "--:--:--"
	if !m.lastSuccess.IsZero() {
		last = m.lastSuccess.Format("15:04:05")
	}
	counter := func(count int, label string, status monitor.Status, always bool) string {
		if count == 0 && !always {
			return ""
		}
		style := lipgloss.NewStyle().Foreground(statusColor(status))
		text := textStyle
		if count == 0 {
			style, text = dimStyle, dimStyle
		}
		return "  " + style.Render("●") + " " + text.Render(fmt.Sprintf("%d %s", count, label))
	}
	left := brandStyle.Render(" uq-tempmon ") + "  " + dimStyle.Render(last) + " " +
		counter(summary.Normal, "ок", monitor.Normal, true) +
		counter(summary.Warning, "warn", monitor.Warning, true) +
		counter(summary.Critical, "crit", monitor.Critical, true) +
		counter(summary.Errors, "err", monitor.Error, false)
	if !summary.HasHottest {
		return fitStyled(left, width)
	}
	heat := lipgloss.NewStyle().Foreground(colorWarning).Bold(true)
	for _, row := range m.rows {
		if row.ID == summary.HottestID {
			heat = heat.Foreground(rowColor(row))
		}
	}
	right := dimStyle.Render("самый горячий: ") + textStyle.Render(summary.HottestName) + " " + heat.Render(fmt.Sprintf("%.1f°", summary.HottestTemperature)) + " "
	gap := width - lipgloss.Width(left) - lipgloss.Width(right)
	if gap < 2 {
		return fitStyled(left, width)
	}
	return left + strings.Repeat(" ", gap) + right
}

func (m Model) footerLine(width int) string {
	if m.searching {
		return fitStyled(" "+m.search.View(), width)
	}
	hint := func(key, text string) string { return accentStyle.Render(key) + " " + dimStyle.Render(text) }
	parts := []string{hint("/", "поиск")}
	if filter := m.search.Value(); filter != "" {
		parts = append(parts, textStyle.Render("фильтр: "+filter), hint("esc", "сброс"))
	}
	parts = append(parts, hint("s", "сортировка: "+sortModeName(m.sortMode)), hint("↑↓", "выбор"), hint("q", "выход"))
	return fitStyled(" "+strings.Join(parts, "   "), width)
}

func (m Model) gridLines(s screen) []string {
	columns := make([][]string, len(s.lay.columns))
	for i, column := range s.lay.columns {
		for _, group := range column {
			columns[i] = append(columns[i], renderPanel(group, m.selected, s.lay.columnWidth(i))...)
		}
	}
	lines := make([]string, 0, s.window)
	for line := m.offset; line < m.offset+s.window; line++ {
		var row strings.Builder
		for i, column := range columns {
			if i > 0 {
				row.WriteString(strings.Repeat(" ", panelGap))
			}
			if line >= 0 && line < len(column) {
				row.WriteString(column[line])
			} else {
				row.WriteString(strings.Repeat(" ", s.lay.columnWidth(i)))
			}
		}
		lines = append(lines, fitStyled(row.String(), s.width))
	}
	if len(columns) == 0 && len(lines) > 0 && m.pollErr == nil {
		text := " датчики не найдены"
		if m.lastSuccess.IsZero() {
			text = " опрос датчиков…"
		}
		lines[0] = fitStyled(dimStyle.Render(text), s.width)
	}
	return lines
}

func (m Model) View() string {
	s := m.screen()
	lines := []string{m.headerLine(s.width)}
	if m.pollErr != nil {
		lines = append(lines, fitStyled(lipgloss.NewStyle().Foreground(colorCritical).Render(" ошибка опроса: "+m.pollErr.Error()), s.width))
	}
	if s.spacer {
		lines = append(lines, strings.Repeat(" ", s.width))
	}
	lines = append(lines, m.gridLines(s)...)
	if s.graphHeight > 0 {
		for _, row := range m.visible {
			if row.ID == m.selected {
				lines = append(lines, renderGraph(row, m.history.Samples(row.ID, m.lastSuccess), m.lastSuccess, s.width, s.graphHeight)...)
			}
		}
	}
	for len(lines) < s.height-1 {
		lines = append(lines, strings.Repeat(" ", s.width))
	}
	if len(lines) > s.height-1 {
		lines = lines[:max(s.height-1, 0)]
	}
	lines = append(lines, m.footerLine(s.width))
	if len(lines) > s.height {
		lines = lines[:s.height] // one-line terminal: the header wins
	}
	return strings.Join(lines, "\n")
}
