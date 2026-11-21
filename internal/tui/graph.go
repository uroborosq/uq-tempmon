package tui

import (
	"math"

	"uq-tempmon/internal/monitor"
)

var graphLevels = []rune("▁▂▃▄▅▆▇█")

func graphBounds(samples []monitor.Sample) (float64, float64, bool) {
	min, max := 0.0, 0.0
	ok := false
	for _, sample := range samples {
		if sample.Err != nil {
			continue
		}
		if !ok || sample.Temperature < min {
			min = sample.Temperature
		}
		if !ok || sample.Temperature > max {
			max = sample.Temperature
		}
		ok = true
	}
	return min, max, ok
}

func renderGraph(samples []monitor.Sample, width int) string {
	if width <= 0 {
		return ""
	}
	min, max, ok := graphBounds(samples)
	if !ok {
		return "no temperature history"
	}
	if len(samples) > width {
		samples = samples[len(samples)-width:]
	}
	graph := make([]rune, len(samples))
	for i, sample := range samples {
		if sample.Err != nil {
			graph[i] = ' '
			continue
		}
		if max == min {
			graph[i] = '▄'
			continue
		}
		level := int(math.Round((sample.Temperature - min) / (max - min) * float64(len(graphLevels)-1)))
		graph[i] = graphLevels[level]
	}
	return string(graph)
}
