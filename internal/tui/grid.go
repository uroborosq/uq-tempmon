package tui

import "uq-tempmon/internal/monitor"

const (
	minPanelWidth = 60
	panelGap      = 2
)

type sensorGroup struct {
	adapter string
	rows    []monitor.Row
}

func sensorGroups(rows []monitor.Row) []sensorGroup {
	var groups []sensorGroup
	for start := 0; start < len(rows); {
		end := start + 1
		for end < len(rows) && rows[end].Adapter == rows[start].Adapter {
			end++
		}
		groups = append(groups, sensorGroup{adapter: rows[start].Adapter, rows: rows[start:end]})
		start = end
	}
	return groups
}

func panelGridLayout(width, groupCount int) (int, int) {
	if width <= 0 {
		width = 80
	}
	columns := width / minPanelWidth
	if columns < 1 {
		columns = 1
	}
	if groupCount > 0 && columns > groupCount {
		columns = groupCount
	}
	panelWidth := (width - (columns-1)*panelGap) / columns
	if panelWidth < 1 {
		panelWidth = 1
	}
	return columns, panelWidth
}

func panelGridLineCount(rows []monitor.Row, width int) int {
	groups := sensorGroups(rows)
	columns, _ := panelGridLayout(width, len(groups))
	lines := 0
	for start := 0; start < len(groups); start += columns {
		end := start + columns
		if end > len(groups) {
			end = len(groups)
		}
		height := 0
		for _, group := range groups[start:end] {
			if groupHeight := len(group.rows) + 3; groupHeight > height {
				height = groupHeight
			}
		}
		lines += height
	}
	return lines
}

func selectedPanelGridLine(rows []monitor.Row, width int, selected string) int {
	groups := sensorGroups(rows)
	columns, _ := panelGridLayout(width, len(groups))
	line := 0
	for start := 0; start < len(groups); start += columns {
		end := start + columns
		if end > len(groups) {
			end = len(groups)
		}
		height := 0
		for _, group := range groups[start:end] {
			groupHeight := len(group.rows) + 3
			if groupHeight > height {
				height = groupHeight
			}
			for i, row := range group.rows {
				if row.ID == selected {
					return line + i + 2
				}
			}
		}
		line += height
	}
	return 0
}
