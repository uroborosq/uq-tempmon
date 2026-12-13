package tui

import (
	"errors"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"uq-tempmon/internal/monitor"
)

func workSnapshot(at time.Time) monitor.Snapshot {
	snapshot := monitor.Snapshot{At: at}
	for _, row := range workRows() {
		snapshot.Readings = append(snapshot.Readings, monitor.Reading{ID: row.ID, Adapter: row.Adapter, Label: row.Label, Temperature: row.Temperature})
	}
	return snapshot
}

func assertFrame(t *testing.T, view string, width, height int) []string {
	t.Helper()
	lines := strings.Split(view, "\n")
	if len(lines) > height {
		t.Errorf("frame has %d lines, terminal has %d:\n%s", len(lines), height, view)
	}
	for i, line := range lines {
		if got := lipgloss.Width(line); got != width {
			t.Errorf("line %d has width %d, want %d: %q", i, got, width, line)
		}
	}
	return lines
}

func TestFitsWorkTerminal(t *testing.T) {
	at := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	model := NewModel(stubReader{}, 85)
	model = updateModel(t, model, tea.WindowSizeMsg{Width: 126, Height: 31})
	model = updateModel(t, model, pollResultMsg{snapshot: workSnapshot(at)})
	model = updateModel(t, model, pollResultMsg{snapshot: workSnapshot(at.Add(time.Second))})
	view := model.View()
	lines := assertFrame(t, view, 126, 31)
	if len(lines) != 31 {
		t.Errorf("frame must fill the terminal, got %d lines", len(lines))
	}
	for _, row := range workRows() {
		if !strings.Contains(view, row.Label) {
			t.Errorf("sensor %q is not visible", row.Label)
		}
	}
	if len(brailleColumns(view)) == 0 {
		t.Errorf("graph is missing:\n%s", view)
	}
	for _, want := range []string{"uq-tempmon", "12:00:01", "20 ок", "самый горячий", "сортировка: адаптер", "q выход"} {
		if !strings.Contains(view, want) {
			t.Errorf("view missing %q:\n%s", want, view)
		}
	}
}

func TestGraphHiddenWhenShort(t *testing.T) {
	model := NewModel(stubReader{}, 85)
	model = updateModel(t, model, tea.WindowSizeMsg{Width: 126, Height: 18})
	model = updateModel(t, model, pollResultMsg{snapshot: workSnapshot(time.Now())})
	if view := model.View(); len(brailleColumns(view)) != 0 || strings.Contains(view, "сейчас") {
		t.Fatalf("graph must be hidden:\n%s", view)
	}
	model = updateModel(t, model, tea.WindowSizeMsg{Width: 126, Height: 8})
	order := newLayout(model.visible, 126).order()
	for range order {
		model = updateModel(t, model, tea.KeyMsg{Type: tea.KeyDown})
		view := model.View()
		assertFrame(t, view, 126, 8)
		if !strings.Contains(view, "▌") {
			t.Fatalf("selected sensor %q scrolled out of view:\n%s", model.selected, view)
		}
	}
	if model.selected != order[len(order)-1] {
		t.Fatalf("selected = %q, want last %q", model.selected, order[len(order)-1])
	}
}

func TestNavigationFollowsColumns(t *testing.T) {
	model := NewModel(stubReader{}, 85)
	model = updateModel(t, model, tea.WindowSizeMsg{Width: 126, Height: 31})
	model = updateModel(t, model, pollResultMsg{snapshot: workSnapshot(time.Now())})
	order := newLayout(model.visible, 126).order()
	if model.selected != order[0] {
		t.Fatalf("initial selection = %q, want %q", model.selected, order[0])
	}
	for i := 1; i < 9; i++ {
		model = updateModel(t, model, tea.KeyMsg{Type: tea.KeyDown})
		if model.selected != order[i] {
			t.Fatalf("after %d downs selected %q, want %q", i, model.selected, order[i])
		}
	}
	model = updateModel(t, model, tea.KeyMsg{Type: tea.KeyUp})
	if model.selected != order[7] {
		t.Fatalf("up selected %q, want %q", model.selected, order[7])
	}
}

func TestViewStatesAndErrors(t *testing.T) {
	at := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	model := NewModel(stubReader{}, 85)
	model = updateModel(t, model, tea.WindowSizeMsg{Width: 120, Height: 24})
	max, crit := 80.0, 90.0
	model = updateModel(t, model, pollResultMsg{snapshot: monitor.Snapshot{At: at, Readings: []monitor.Reading{
		{ID: "cpu", Adapter: "k10temp", Label: "Tctl", Temperature: 95, Max: &max, Crit: &crit},
		{ID: "bad", Adapter: "nvme", Label: "Composite", Err: errors.New("read failed")},
	}}})
	view := model.View()
	assertFrame(t, view, 120, 24)
	for _, want := range []string{"╭─ k10temp", "╭─ nvme", "Tctl", " 95.0°", "ERR", "1 crit", "1 err", "warn 80°", "crit 90°"} {
		if !strings.Contains(view, want) {
			t.Errorf("view missing %q:\n%s", want, view)
		}
	}
	model = updateModel(t, model, pollResultMsg{err: errors.New("root unavailable")})
	view = model.View()
	assertFrame(t, view, 120, 24)
	if !strings.Contains(view, "root unavailable") || strings.Contains(view, "Tctl") {
		t.Fatalf("error view =\n%s", view)
	}
}

func TestViewSearchFooter(t *testing.T) {
	model := NewModel(stubReader{}, 85)
	model = updateModel(t, model, tea.WindowSizeMsg{Width: 126, Height: 31})
	model = updateModel(t, model, pollResultMsg{snapshot: workSnapshot(time.Now())})
	model = updateModel(t, model, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})
	for _, r := range "nvme" {
		model = updateModel(t, model, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	}
	lines := assertFrame(t, model.View(), 126, 31)
	if footer := lines[len(lines)-1]; !strings.Contains(footer, "/nvme") {
		t.Errorf("search footer = %q", footer)
	}
	model = updateModel(t, model, tea.KeyMsg{Type: tea.KeyEnter})
	view := model.View()
	if !strings.Contains(view, "фильтр: nvme") || strings.Contains(view, "k10temp") {
		t.Errorf("filtered view =\n%s", view)
	}
	model = updateModel(t, model, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'x'}})
	model = updateModel(t, model, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})
	model = updateModel(t, model, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'z'}})
	if view = model.View(); !strings.Contains(view, "датчики не найдены") {
		t.Errorf("empty filter view =\n%s", view)
	}
	assertFrame(t, view, 126, 31)
}

func TestTinyAndUnsizedTerminals(t *testing.T) {
	model := NewModel(stubReader{}, 85)
	if view := model.View(); !strings.Contains(view, "опрос датчиков") {
		t.Fatalf("view before the first poll =\n%s", view)
	}
	model = updateModel(t, model, pollResultMsg{snapshot: workSnapshot(time.Now())})
	assertFrame(t, model.View(), 80, 24)
	for _, size := range [][2]int{{11, 6}, {5, 3}, {1, 1}, {200, 60}, {58, 31}} {
		model = updateModel(t, model, tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		assertFrame(t, model.View(), size[0], size[1])
	}
}
