package tui

import (
	"errors"
	"testing"

	"uq-tempmon/internal/monitor"
)

func TestRenderGraphScaleGapsAndWidth(t *testing.T) {
	samples := []monitor.Sample{
		{Temperature: 50}, {Temperature: 100}, {Err: errors.New("gap")}, {Temperature: 75},
	}
	if got := renderGraph(samples, 4); got != "▁█ ▅" {
		t.Fatalf("graph = %q", got)
	}
	if got := renderGraph(samples, 2); got != " ▅" {
		t.Fatalf("truncated graph = %q", got)
	}
	min, max, ok := graphBounds(samples)
	if !ok || min != 50 || max != 100 {
		t.Fatalf("bounds = %v/%v/%v", min, max, ok)
	}
}

func TestRenderGraphFlatAndEmpty(t *testing.T) {
	flat := []monitor.Sample{{Temperature: 60}, {Temperature: 60}}
	if got := renderGraph(flat, 2); got != "▄▄" {
		t.Fatalf("flat graph = %q", got)
	}
	if got := renderGraph([]monitor.Sample{{Err: errors.New("missing")}}, 4); got != "no temperature history" {
		t.Fatalf("empty graph = %q", got)
	}
	if got := renderGraph(flat, 0); got != "" {
		t.Fatalf("zero-width graph = %q", got)
	}
}
