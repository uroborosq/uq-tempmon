package tui

import (
	"errors"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"uq-tempmon/internal/monitor"
)

type stubReader struct {
	snapshot monitor.Snapshot
	err      error
}

func (s stubReader) Read() (monitor.Snapshot, error) { return s.snapshot, s.err }

func testSnapshot(at time.Time, temperature float64) monitor.Snapshot {
	return monitor.Snapshot{At: at, Readings: []monitor.Reading{
		{ID: "cpu", Adapter: "k10temp", Label: "Tctl", Temperature: temperature},
		{ID: "disk", Adapter: "nvme", Label: "Composite", Temperature: 40},
	}}
}

func updateModel(t *testing.T, model Model, msg tea.Msg) Model {
	t.Helper()
	updated, _ := model.Update(msg)
	return updated.(Model)
}

func TestPollingUpdatesHistoryAndErrorsClearRows(t *testing.T) {
	at := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	model := NewModel(stubReader{}, 85)
	model = updateModel(t, model, pollResultMsg{snapshot: testSnapshot(at, 95)})
	if model.pollErr != nil || len(model.rows) != 2 || model.rows[0].Status != monitor.Critical || len(model.history.Samples("cpu", at)) != 1 {
		t.Fatalf("successful poll = %+v", model)
	}
	model = updateModel(t, model, pollResultMsg{err: errors.New("root unavailable")})
	if model.pollErr == nil || len(model.rows) != 0 || len(model.visible) != 0 {
		t.Fatalf("failed poll = %+v", model)
	}
}

func TestSelectionFilterAndSortKeys(t *testing.T) {
	at := time.Now()
	model := NewModel(stubReader{}, 85)
	model = updateModel(t, model, pollResultMsg{snapshot: testSnapshot(at, 95)})
	if model.sortMode != monitor.SortAdapter {
		t.Fatalf("default sort mode = %v, want adapter", model.sortMode)
	}
	model = updateModel(t, model, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'s'}})
	if model.sortMode != monitor.SortTemperature {
		t.Fatalf("first manual sort mode = %v", model.sortMode)
	}
	model = updateModel(t, model, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'s'}})
	if model.sortMode != monitor.SortSeverity {
		t.Fatalf("second manual sort mode = %v", model.sortMode)
	}
	model.selected = "disk"
	model = updateModel(t, model, pollResultMsg{snapshot: testSnapshot(at.Add(time.Second), 50)})
	if model.selected != "disk" {
		t.Fatalf("selection changed to %q", model.selected)
	}
	model = updateModel(t, model, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})
	model = updateModel(t, model, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'n'}, Alt: false})
	model = updateModel(t, model, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'v'}})
	model = updateModel(t, model, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'m'}})
	model = updateModel(t, model, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'e'}})
	if !model.searching || model.search.Value() != "nvme" || len(model.visible) != 1 || model.selected != "disk" {
		t.Fatalf("search = %q visible=%v selected=%q", model.search.Value(), model.visible, model.selected)
	}
	model = updateModel(t, model, tea.KeyMsg{Type: tea.KeyEnter})
	model = updateModel(t, model, tea.KeyMsg{Type: tea.KeyEsc})
	if model.searching || model.search.Value() != "" || len(model.visible) != 2 {
		t.Fatalf("clear search = %+v", model)
	}
}

func TestInitAndTickReturnCommands(t *testing.T) {
	model := NewModel(stubReader{snapshot: testSnapshot(time.Now(), 50)}, 85)
	if model.Init() == nil {
		t.Fatal("Init must start the first poll")
	}
	updated, cmd := model.Update(tickMsg{})
	if cmd == nil || updated.(Model).pollErr != nil {
		t.Fatal("tick must schedule a poll")
	}
}
