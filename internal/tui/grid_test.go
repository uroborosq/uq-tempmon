package tui

import (
	"fmt"
	"testing"

	"uq-tempmon/internal/monitor"
)

// workRows mirrors the user's machine: 9 adapters, 20 sensors.
func workRows() []monitor.Row {
	sizes := []struct {
		adapter string
		count   int
	}{
		{"acpitz", 1}, {"amdgpu", 4}, {"gigabyte_wmi", 6}, {"k10temp", 3}, {"mt7921_phy0", 1},
		{"nvme", 1}, {"prom21_xhci", 1}, {"r8169_0_e00:00", 1}, {"spd5118", 2},
	}
	var rows []monitor.Row
	for _, size := range sizes {
		for i := 1; i <= size.count; i++ {
			rows = append(rows, monitor.Row{
				ID: fmt.Sprintf("%s/%d", size.adapter, i), Adapter: size.adapter, Label: fmt.Sprintf("%s-t%d", size.adapter[:3], i),
				Temperature: 40 + float64(i), WarningThreshold: 85, CriticalThreshold: 95,
			})
		}
	}
	return rows
}

func TestLayoutWorkTerminal(t *testing.T) {
	lay := newLayout(workRows(), 126)
	if len(lay.columns) != 3 || lay.panelWidth != 40 {
		t.Fatalf("columns=%d panelWidth=%d, want 3 and 40", len(lay.columns), lay.panelWidth)
	}
	if total := lay.columnWidth(0) + lay.columnWidth(1) + lay.columnWidth(2) + 2*panelGap; total != 126 {
		t.Fatalf("grid spans %d cells, want 126", total)
	}
	if lay.height() > 14 {
		t.Fatalf("height = %d, want <= 14", lay.height())
	}
}

func TestLayoutColumnCount(t *testing.T) {
	if got := len(newLayout(workRows(), 80).columns); got != 2 {
		t.Errorf("width 80: %d columns, want 2", got)
	}
	if got := len(newLayout(workRows(), 0).columns); got != 2 {
		t.Errorf("width 0 must behave like 80, got %d columns", got)
	}
	if got := len(newLayout(workRows(), 10).columns); got != 1 {
		t.Errorf("width 10: %d columns, want 1", got)
	}
	if got := len(newLayout(workRows()[:1], 200).columns); got != 1 {
		t.Errorf("one group: %d columns, want 1", got)
	}
	if lay := newLayout(nil, 126); lay.height() != 0 || len(lay.order()) != 0 {
		t.Errorf("empty layout = %+v", lay)
	}
}

func TestLayoutOrderAndLines(t *testing.T) {
	rows := workRows()
	lay := newLayout(rows, 126)
	order := lay.order()
	if len(order) != len(rows) {
		t.Fatalf("order has %d ids, want %d", len(order), len(rows))
	}
	seen := map[string]bool{}
	for _, id := range order {
		if seen[id] {
			t.Fatalf("duplicate id %q", id)
		}
		seen[id] = true
	}
	first := lay.columns[0][0]
	if order[0] != first.rows[0].ID || lay.lineOf(first.rows[0].ID) != 1 {
		t.Fatalf("first id %q at line %d", order[0], lay.lineOf(first.rows[0].ID))
	}
	if len(first.rows) > 1 && lay.lineOf(first.rows[1].ID) != 2 {
		t.Fatalf("second row line = %d, want 2", lay.lineOf(first.rows[1].ID))
	}
	second := lay.columns[0][1]
	if want := len(first.rows) + 3; lay.lineOf(second.rows[0].ID) != want {
		t.Fatalf("second panel first row line = %d, want %d", lay.lineOf(second.rows[0].ID), want)
	}
	if lay.lineOf("missing") != 0 {
		t.Fatal("missing id must map to line 0")
	}
}
