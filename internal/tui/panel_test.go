package tui

import (
	"errors"
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"uq-tempmon/internal/monitor"
)

func TestBarCells(t *testing.T) {
	row := monitor.Row{Temperature: 52.5, WarningThreshold: 85, CriticalThreshold: 85}
	if filled, warnAt := barCells(row, 20); filled != 10 || warnAt != -1 {
		t.Errorf("mid bar = %d,%d want 10,-1", filled, warnAt)
	}
	row = monitor.Row{Temperature: 30, WarningThreshold: 55, CriticalThreshold: 85}
	if _, warnAt := barCells(row, 20); warnAt < 9 || warnAt > 11 {
		t.Errorf("warnAt = %d, want about 10", warnAt)
	}
	row = monitor.Row{Temperature: 120, WarningThreshold: 85, CriticalThreshold: 95}
	if filled, _ := barCells(row, 20); filled != 20 {
		t.Errorf("overheated filled = %d, want 20", filled)
	}
	row = monitor.Row{Temperature: 5, WarningThreshold: 10, CriticalThreshold: 10}
	if filled, warnAt := barCells(row, 20); filled < 0 || filled > 20 || warnAt != -1 {
		t.Errorf("low crit = %d,%d", filled, warnAt)
	}
	row = monitor.Row{Status: monitor.Error, Temperature: 99, CriticalThreshold: 100}
	if filled, _ := barCells(row, 20); filled != 0 {
		t.Errorf("error row filled = %d, want 0", filled)
	}
}

func TestHeatColorClamps(t *testing.T) {
	if heatColor(-3) != heatColor(0) || heatColor(7) != heatColor(1) {
		t.Fatal("heatColor must clamp to [0,1]")
	}
	if heatColor(0) == heatColor(1) {
		t.Fatal("heatColor must vary")
	}
}

func TestRenderPanel(t *testing.T) {
	group := sensorGroup{adapter: "k10temp", rows: []monitor.Row{
		{ID: "a", Label: "Tctl", Temperature: 53.2, WarningThreshold: 70, CriticalThreshold: 95},
		{ID: "b", Label: "a-very-long-sensor-label-that-overflows", Temperature: 44, WarningThreshold: 85, CriticalThreshold: 95},
		{ID: "c", Label: "Tbad", Status: monitor.Error, Err: errors.New("x")},
	}}
	for _, width := range []int{60, 40, 30, 29, 20, 5, 2, 1} {
		lines := renderPanel(group, "a", width)
		if len(lines) != 5 {
			t.Fatalf("width %d: %d lines, want 5", width, len(lines))
		}
		for i, line := range lines {
			if got := lipgloss.Width(line); got != width {
				t.Errorf("width %d line %d: visible width %d\n%s", width, i, got, line)
			}
		}
	}
	text := strings.Join(renderPanel(group, "a", 40), "\n")
	for _, want := range []string{"╭─ k10temp ", "╮", "╰", "╯", "▌Tctl", " 53.2°", "━", "┃", "ERR", "…"} {
		if !strings.Contains(text, want) {
			t.Errorf("panel missing %q:\n%s", want, text)
		}
	}
	if narrow := strings.Join(renderPanel(group, "", 29), "\n"); strings.Contains(narrow, "━") || strings.Contains(narrow, "▌") {
		t.Errorf("narrow panel must hide bars and selection:\n%s", narrow)
	}
	long := sensorGroup{adapter: strings.Repeat("adapter", 10), rows: group.rows[:1]}
	if top := renderPanel(long, "", 30)[0]; !strings.Contains(top, "…") || lipgloss.Width(top) != 30 {
		t.Errorf("long adapter title = %q", top)
	}
}
