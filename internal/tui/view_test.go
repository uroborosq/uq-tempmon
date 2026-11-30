package tui

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/lipgloss"
	"uq-tempmon/internal/monitor"
)

func TestViewShowsSummaryAndRows(t *testing.T) {
	at := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	model := NewModel(stubReader{}, 85)
	model.width, model.height = 120, 24
	model = updateModel(t, model, pollResultMsg{snapshot: monitor.Snapshot{At: at, Readings: []monitor.Reading{
		{ID: "cpu", Adapter: "k10temp", Label: "Tctl", Temperature: 95, Max: floatPtrForView(80), Crit: floatPtrForView(90)},
		{ID: "bad", Adapter: "nvme", Label: "Composite", Err: errors.New("read failed")},
	}}})
	view := model.View()
	for _, text := range []string{"┌ k10temp", "┌ nvme", "└", "Tctl", "95.0°C", "warn", "80.0°C", "crit", "90.0°C", "critical", "ERR", "12:00:00", "sort: adapter"} {
		if !strings.Contains(view, text) {
			t.Errorf("view missing %q:\n%s", text, view)
		}
	}
}

func TestViewOmitsHistoryGraph(t *testing.T) {
	model := NewModel(stubReader{}, 85)
	model.width, model.height = 120, 24
	model = updateModel(t, model, pollResultMsg{snapshot: testSnapshot(time.Now(), 50)})

	view := model.View()
	for _, text := range []string{"history (5m)", "current 50.0°C"} {
		if strings.Contains(view, text) {
			t.Errorf("view contains removed history graph %q:\n%s", text, view)
		}
	}
}

func TestViewNarrowAndGlobalError(t *testing.T) {
	model := NewModel(stubReader{}, 85)
	model.width, model.height = 55, 10
	model.rows = []monitor.Row{{ID: "cpu", Adapter: "k10temp", Label: "Tctl", Temperature: 50, Status: monitor.Normal}}
	model.refresh()
	view := model.View()
	tableHeader := strings.Split(view, "\n")[3]
	if strings.Contains(tableHeader, "warn") || strings.Contains(tableHeader, "crit") || strings.Contains(tableHeader, "state") {
		t.Fatalf("narrow view retained hidden columns:\n%s", view)
	}
	model = updateModel(t, model, pollResultMsg{err: errors.New("root unavailable")})
	if view = model.View(); !strings.Contains(view, "root unavailable") || strings.Contains(view, "Tctl") {
		t.Fatalf("error view =\n%s", view)
	}
}

func TestPanelsDistributeAcrossWidth(t *testing.T) {
	rows := []monitor.Row{
		{ID: "a1", Adapter: "alpha", Label: "one", Temperature: 50, Status: monitor.Normal},
		{ID: "b1", Adapter: "beta", Label: "two", Temperature: 49, Status: monitor.Normal},
		{ID: "g1", Adapter: "gamma", Label: "three", Temperature: 48, Status: monitor.Normal},
	}
	panels := renderTable(rows, "a1", 0, 140, 20)
	firstLine := strings.Split(panels, "\n")[0]
	if !strings.Contains(firstLine, "┌ alpha") || !strings.Contains(firstLine, "┌ beta") || strings.Contains(firstLine, "gamma") {
		t.Fatalf("panels are not arranged in two columns:\n%s", panels)
	}
}

func TestPanelGridMetrics(t *testing.T) {
	rows := []monitor.Row{
		{ID: "a1", Adapter: "alpha"}, {ID: "a2", Adapter: "alpha"},
		{ID: "b1", Adapter: "beta"},
		{ID: "g1", Adapter: "gamma"},
	}
	if got := panelGridLineCount(rows, 120); got != 9 {
		t.Fatalf("grid line count = %d, want 9", got)
	}
	if got := selectedPanelGridLine(rows, 120, "g1"); got != 7 {
		t.Fatalf("selected grid line = %d, want 7", got)
	}
}

func TestViewUsesAvailableHeightForPanels(t *testing.T) {
	model := NewModel(stubReader{}, 85)
	model.width, model.height = 120, 20
	for i, adapter := range []string{"a", "b", "c", "d", "e", "f", "g", "h"} {
		model.rows = append(model.rows, monitor.Row{
			ID: adapter, Adapter: adapter, Label: "sensor", Temperature: float64(40 + i), Status: monitor.Normal,
		})
	}
	model.refresh()

	view := model.View()
	if got := len(strings.Split(view, "\n")); got != model.height-2 {
		t.Fatalf("view height = %d, want %d:\n%s", got, model.height-2, view)
	}
	if !strings.Contains(view, "┌ h") || !strings.Contains(view, "> sensor") {
		t.Fatalf("view clipped panels despite available height:\n%s", view)
	}
}

func TestPanelsScrollByRenderedLines(t *testing.T) {
	model := NewModel(stubReader{}, 85)
	model.width, model.height = 80, 8
	model.rows = []monitor.Row{
		{ID: "a1", Adapter: "alpha", Label: "one", Temperature: 50, Status: monitor.Normal},
		{ID: "a2", Adapter: "alpha", Label: "two", Temperature: 49, Status: monitor.Normal},
		{ID: "b1", Adapter: "beta", Label: "three", Temperature: 48, Status: monitor.Normal},
	}
	model.refresh()
	model.move(2)
	if model.selected != "b1" || model.offset != 2 {
		t.Fatalf("panel scroll: selected=%q offset=%d", model.selected, model.offset)
	}
	panel := renderTable(model.visible, model.selected, model.offset, model.width, model.tableHeight())
	if !strings.Contains(panel, "┌ beta") || !strings.Contains(panel, "> three") {
		t.Fatalf("scrolled panel =\n%s", panel)
	}
}

func TestPanelColorPriority(t *testing.T) {
	critical := sensorGroup{rows: []monitor.Row{{Status: monitor.Normal}, {Status: monitor.Critical}, {Status: monitor.Warning}}}
	if got := panelColor(critical); got != lipgloss.Color("1") {
		t.Fatalf("critical panel color = %v", got)
	}
	if got := panelColor(sensorGroup{rows: []monitor.Row{{Status: monitor.Warning}}}); got != lipgloss.Color("3") {
		t.Fatalf("warning panel color = %v", got)
	}
	if got := panelColor(sensorGroup{rows: []monitor.Row{{Status: monitor.Error}}}); got != lipgloss.Color("8") {
		t.Fatalf("error panel color = %v", got)
	}
	normal := sensorGroup{adapter: "alpha", rows: []monitor.Row{{Status: monitor.Normal}}}
	if got := panelColor(normal); got != panelColor(normal) {
		t.Fatalf("normal panel color is not deterministic: %v and %v", got, panelColor(normal))
	}
}

func floatPtrForView(v float64) *float64 { return &v }
