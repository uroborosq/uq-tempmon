package tui

import (
	"sort"

	"uq-tempmon/internal/monitor"
)

const (
	minPanelWidth = 40
	panelGap      = 2
	defaultWidth  = 80
	defaultHeight = 24
)

type sensorGroup struct {
	adapter string
	driver  string // raw driver name, shown next to a readable title
	rows    []monitor.Row
}

func (g sensorGroup) height() int { return len(g.rows) + 2 }

func sensorGroups(rows []monitor.Row) []sensorGroup {
	var groups []sensorGroup
	for start := 0; start < len(rows); {
		end := start + 1
		for end < len(rows) && rows[end].Adapter == rows[start].Adapter {
			end++
		}
		groups = append(groups, sensorGroup{adapter: rows[start].Adapter, driver: rows[start].Driver, rows: rows[start:end]})
		start = end
	}
	return groups
}

// layout packs adapter panels into columns of equal width.
type layout struct {
	columns    [][]sensorGroup
	panelWidth int // narrowest column
	wider      int // leading columns that are one cell wider, so the grid spans the full width
}

func (l layout) columnWidth(column int) int {
	if column < l.wider {
		return l.panelWidth + 1
	}
	return l.panelWidth
}

// newLayout places the tallest panels first, each into the currently shortest
// column, so columns end up close to the same height.
func newLayout(rows []monitor.Row, width int) layout {
	if width <= 0 {
		width = defaultWidth
	}
	groups := sensorGroups(rows)
	count := width / minPanelWidth
	if count > len(groups) {
		count = len(groups)
	}
	if count < 1 {
		count = 1
	}
	panelWidth := (width - (count-1)*panelGap) / count
	if panelWidth < 1 {
		panelWidth = 1
	}
	lay := layout{panelWidth: panelWidth}
	if spare := width - (count-1)*panelGap - panelWidth*count; spare > 0 && spare < count {
		lay.wider = spare
	}
	if len(groups) == 0 {
		return lay
	}
	sort.SliceStable(groups, func(i, j int) bool { return groups[i].height() > groups[j].height() })
	lay.columns = make([][]sensorGroup, count)
	heights := make([]int, count)
	for _, group := range groups {
		shortest := 0
		for i := range heights {
			if heights[i] < heights[shortest] {
				shortest = i
			}
		}
		lay.columns[shortest] = append(lay.columns[shortest], group)
		heights[shortest] += group.height()
	}
	return lay
}

func (l layout) height() int {
	tallest := 0
	for _, column := range l.columns {
		height := 0
		for _, group := range column {
			height += group.height()
		}
		if height > tallest {
			tallest = height
		}
	}
	return tallest
}

// order lists sensor IDs the way the eye reads them: column by column, top down.
func (l layout) order() []string {
	var ids []string
	for _, column := range l.columns {
		for _, group := range column {
			for _, row := range group.rows {
				ids = append(ids, row.ID)
			}
		}
	}
	return ids
}

// lineOf returns the grid line that shows the sensor, or 0 when it is absent.
func (l layout) lineOf(id string) int {
	for _, column := range l.columns {
		line := 0
		for _, group := range column {
			for i, row := range group.rows {
				if row.ID == id {
					return line + 1 + i
				}
			}
			line += group.height()
		}
	}
	return 0
}
