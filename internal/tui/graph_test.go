package tui

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/lipgloss"
	"uq-tempmon/internal/monitor"
)

func brailleColumns(line string) []int {
	var columns []int
	for i, r := range []rune(line) {
		if r > 0x2800 && r <= 0x28FF {
			columns = append(columns, i)
		}
	}
	return columns
}

func rampSamples(now time.Time, count int) []monitor.Sample {
	samples := make([]monitor.Sample, count)
	for i := range samples {
		samples[i] = monitor.Sample{
			At:          now.Add(-time.Duration(count-1-i) * time.Second),
			Temperature: 40 + 20*float64(i)/float64(count-1),
		}
	}
	return samples
}

func TestGraphSizeAndTitle(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	row := monitor.Row{ID: "cpu", Adapter: "k10temp", Label: "Tctl", Temperature: 60, WarningThreshold: 85, CriticalThreshold: 95}
	for _, size := range [][2]int{{100, 12}, {126, 14}, {40, 5}, {12, 5}, {3, 3}} {
		lines := renderGraph(row, rampSamples(now, 120), now, size[0], size[1])
		if len(lines) != size[1] {
			t.Fatalf("%v: %d lines", size, len(lines))
		}
		for i, line := range lines {
			if got := lipgloss.Width(line); got != size[0] {
				t.Errorf("%v line %d: width %d\n%s", size, i, got, line)
			}
		}
	}
	top := renderGraph(row, rampSamples(now, 120), now, 100, 12)[0]
	for _, want := range []string{"k10temp · Tctl", "сейчас 60.0°", "мин 40.0°", "макс 60.0°"} {
		if !strings.Contains(top, want) {
			t.Errorf("graph title missing %q: %s", want, top)
		}
	}
}

func TestGraphRisingSeries(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	row := monitor.Row{Adapter: "k10temp", Label: "Tctl", Temperature: 60, WarningThreshold: 85, CriticalThreshold: 95}
	lines := renderGraph(row, rampSamples(now, 300), now, 100, 12)
	var first, last []int
	for _, line := range lines[1 : len(lines)-1] {
		if columns := brailleColumns(line); len(columns) > 0 {
			if first == nil {
				first = columns
			}
			last = columns
		}
	}
	if first == nil {
		t.Fatalf("no braille dots:\n%s", strings.Join(lines, "\n"))
	}
	if first[len(first)-1] <= last[0] {
		t.Fatalf("rising series must end top-right: top %v bottom %v\n%s", first, last, strings.Join(lines, "\n"))
	}
}

func TestGraphGapsAndEmpty(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	row := monitor.Row{Adapter: "nvme", Label: "Composite", Temperature: 50, WarningThreshold: 85, CriticalThreshold: 95}
	bad := errors.New("read failed")
	for name, samples := range map[string][]monitor.Sample{
		"empty":  nil,
		"errors": {{At: now.Add(-time.Second), Err: bad}, {At: now, Err: bad}},
	} {
		if text := strings.Join(renderGraph(row, samples, now, 80, 8), "\n"); !strings.Contains(text, "нет данных") {
			t.Errorf("%s history must show placeholder:\n%s", name, text)
		}
	}
	single := strings.Join(renderGraph(row, []monitor.Sample{{At: now, Temperature: 50}}, now, 80, 8), "\n")
	if len(brailleColumns(single)) == 0 {
		t.Errorf("single sample must draw a dot:\n%s", single)
	}
	// A flat series with an error in the middle must leave a hole in the line.
	var samples []monitor.Sample
	for i := 0; i < 60; i++ {
		sample := monitor.Sample{At: now.Add(-time.Duration(59-i) * time.Second), Temperature: 50}
		if i >= 20 && i < 40 {
			sample = monitor.Sample{At: sample.At, Err: bad}
		}
		samples = append(samples, sample)
	}
	for _, line := range renderGraph(row, samples, now, 80, 8) {
		columns := brailleColumns(line)
		if len(columns) == 0 {
			continue
		}
		if columns[len(columns)-1]-columns[0]+1 == len(columns) {
			t.Fatalf("error samples must break the line: %v\n%s", columns, line)
		}
	}
}
