package tui

import (
	"errors"
	"strings"
	"testing"
	"time"

	"uq-tempmon/internal/monitor"
)

func TestViewShowsSummaryRowsAndGraph(t *testing.T) {
	at := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	model := NewModel(stubReader{}, 85)
	model.width, model.height = 120, 24
	model = updateModel(t, model, pollResultMsg{snapshot: monitor.Snapshot{At: at, Readings: []monitor.Reading{
		{ID: "cpu", Adapter: "k10temp", Label: "Tctl", Temperature: 95, Max: floatPtrForView(80), Crit: floatPtrForView(90)},
		{ID: "bad", Adapter: "nvme", Label: "Composite", Err: errors.New("read failed")},
	}}})
	view := model.View()
	for _, text := range []string{"k10temp", "Tctl", "95.0°C", "critical", "ERR", "12:00:00", "history", "current 95.0°C", "sort: temperature"} {
		if !strings.Contains(view, text) {
			t.Errorf("view missing %q:\n%s", text, view)
		}
	}
}

func TestViewNarrowAndGlobalError(t *testing.T) {
	model := NewModel(stubReader{}, 85)
	model.width, model.height = 55, 10
	model.rows = []monitor.Row{{ID: "cpu", Adapter: "k10temp", Label: "Tctl", Temperature: 50, Status: monitor.Normal}}
	model.refresh()
	view := model.View()
	tableHeader := strings.Split(view, "\n")[2]
	if strings.Contains(tableHeader, "warn") || strings.Contains(tableHeader, "crit") || strings.Contains(tableHeader, "state") {
		t.Fatalf("narrow view retained hidden columns:\n%s", view)
	}
	model = updateModel(t, model, pollResultMsg{err: errors.New("root unavailable")})
	if view = model.View(); !strings.Contains(view, "root unavailable") || strings.Contains(view, "Tctl") {
		t.Fatalf("error view =\n%s", view)
	}
}

func floatPtrForView(v float64) *float64 { return &v }
